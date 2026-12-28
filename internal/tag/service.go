// Package tag mengelola Tag terisolasi per workspace (unik case-insensitive),
// ekstraksi hashtag inline (#tag), dan komponen Sidebar Tags & Filter Bar AND/OR.
package tag

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"roci.dev/fracdex"
)

const (
	// MaxNameLength adalah batas panjang nama tag.
	MaxNameLength = 32
	// DefaultColor adalah warna default tag baru.
	DefaultColor = "#2563EB"
)

// FilterMode menentukan logika kombinasi multi-tag di Tag View.
type FilterMode string

const (
	FilterAND FilterMode = "and"
	FilterOR  FilterMode = "or"
)

var (
	// ErrEmptyName dikembalikan saat nama tag kosong.
	ErrEmptyName = errors.New("Nama tag tidak boleh kosong.")
	// ErrNameTooLong dikembalikan saat nama tag melebihi batas karakter.
	ErrNameTooLong = errors.New("Nama tag maksimal 32 karakter.")
	// ErrInvalidName dikembalikan saat nama tag mengandung spasi atau karakter pemisah '#'.
	ErrInvalidName = errors.New("Nama tag tidak boleh mengandung spasi atau simbol '#'.")
	// ErrDuplicateTag dikembalikan saat normalized_name sudah ada di workspace yang sama.
	ErrDuplicateTag = errors.New("Tag dengan nama tersebut sudah ada di workspace ini.")
	// ErrMissingWorkspace dikembalikan saat workspace_id kosong.
	ErrMissingWorkspace = errors.New("Workspace wajib dipilih.")
	// ErrNotFound dikembalikan saat tag tidak ditemukan di workspace terkait.
	ErrNotFound = errors.New("Tag tidak ditemukan.")
)

// PresetColors adalah pilihan warna untuk Tag.
var PresetColors = []string{
	"#2563EB",
	"#7C3AED",
	"#059669",
	"#D97706",
	"#DC2626",
	"#0891B2",
}

// Tag merepresentasikan label yang terisolasi dalam satu workspace.
type Tag struct {
	ID             string
	WorkspaceID    string
	Name           string
	NormalizedName string
	Color          string
	Rank           string
	CreatedAt      string
	UpdatedAt      string
}

// TagWithCount memuat Tag beserta jumlah task aktif yang memakai tag tersebut.
type TagWithCount struct {
	Tag
	ActiveTaskCount int
}

// Repository adalah interface consumer-side untuk persistensi Tag (`NFR-1.1`).
type Repository interface {
	ListByWorkspace(ctx context.Context, workspaceID string) ([]TagWithCount, error)
	GetByID(ctx context.Context, workspaceID, tagID string) (Tag, error)
	GetByNormalizedName(ctx context.Context, workspaceID, normalizedName string) (Tag, bool, error)
	Create(ctx context.Context, t Tag) error
	Update(ctx context.Context, t Tag) error
	Delete(ctx context.Context, workspaceID, tagID string) error
}

// Service menyediakan operasi bisnis Tag terisolasi per workspace.
type Service struct {
	repo Repository
	now  func() time.Time
}

// NewService membuat Service tag baru.
func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
		now:  time.Now,
	}
}

// NormalizeName menormalisasi nama tag menjadi lowercase, tanpa spasi tepi dan tanpa prefix '#'.
func NormalizeName(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	return strings.ToLower(strings.TrimSpace(s))
}

// ListByWorkspace mengembalikan seluruh tag milik workspaceID beserta counter task aktif.
func (s *Service) ListByWorkspace(ctx context.Context, workspaceID string) ([]TagWithCount, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return nil, ErrMissingWorkspace
	}
	return s.repo.ListByWorkspace(ctx, workspaceID)
}

// Create membuat tag baru setelah memvalidasi format & keunikan case-insensitive per workspace.
func (s *Service) Create(ctx context.Context, workspaceID, rawName, color string) (Tag, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return Tag{}, ErrMissingWorkspace
	}
	name, norm, err := validateTagName(rawName)
	if err != nil {
		return Tag{}, err
	}
	if _, exists, err := s.repo.GetByNormalizedName(ctx, workspaceID, norm); err != nil {
		return Tag{}, err
	} else if exists {
		return Tag{}, ErrDuplicateTag
	}

	existing, err := s.repo.ListByWorkspace(ctx, workspaceID)
	if err != nil {
		return Tag{}, err
	}
	lastRank := ""
	if len(existing) > 0 {
		lastRank = existing[len(existing)-1].Rank
	}
	rank, err := fracdex.KeyBetween(lastRank, "")
	if err != nil {
		return Tag{}, fmt.Errorf("tag: gagal hitung rank: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Tag{}, fmt.Errorf("tag: gagal generate UUIDv7: %w", err)
	}
	now := s.now().UTC().Format(time.RFC3339)

	t := Tag{
		ID:             id.String(),
		WorkspaceID:    workspaceID,
		Name:           name,
		NormalizedName: norm,
		Color:          normalizeColor(color),
		Rank:           rank,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.repo.Create(ctx, t); err != nil {
		return Tag{}, err
	}
	return t, nil
}

// Update memperbarui nama dan warna tag sambil menjaga keunikan per workspace.
func (s *Service) Update(ctx context.Context, workspaceID, tagID, rawName, color string) (Tag, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return Tag{}, ErrMissingWorkspace
	}
	name, norm, err := validateTagName(rawName)
	if err != nil {
		return Tag{}, err
	}
	t, err := s.repo.GetByID(ctx, workspaceID, tagID)
	if err != nil {
		return Tag{}, err
	}
	if other, exists, err := s.repo.GetByNormalizedName(ctx, workspaceID, norm); err != nil {
		return Tag{}, err
	} else if exists && other.ID != t.ID {
		return Tag{}, ErrDuplicateTag
	}

	t.Name = name
	t.NormalizedName = norm
	t.Color = normalizeColor(color)
	t.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	if err := s.repo.Update(ctx, t); err != nil {
		return Tag{}, err
	}
	return t, nil
}

// Delete menghapus tag dan relasinya di task_tags tanpa menghapus task terkait (Invarian #5).
func (s *Service) Delete(ctx context.Context, workspaceID, tagID string) error {
	if strings.TrimSpace(workspaceID) == "" {
		return ErrMissingWorkspace
	}
	return s.repo.Delete(ctx, workspaceID, tagID)
}

// EnsureTagsByName mencari tag eksisting (case-insensitive) atau membuat tag baru di workspace aktif.
func (s *Service) EnsureTagsByName(ctx context.Context, workspaceID string, names []string) ([]Tag, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return nil, ErrMissingWorkspace
	}
	out := make([]Tag, 0, len(names))
	seen := make(map[string]bool, len(names))

	for _, raw := range names {
		name, norm, err := validateTagName(raw)
		if err != nil || seen[norm] {
			continue
		}
		seen[norm] = true
		existing, found, err := s.repo.GetByNormalizedName(ctx, workspaceID, norm)
		if err != nil {
			return nil, err
		}
		if found {
			out = append(out, existing)
			continue
		}
		created, err := s.Create(ctx, workspaceID, name, DefaultColor)
		if err != nil {
			return nil, err
		}
		out = append(out, created)
	}
	return out, nil
}

// ParseInlineHashtags mengekstrak token #nama_tag dari judul task sambil mengabaikan
// fragment URL seperti https://kampus.id#bab1.
func ParseInlineHashtags(rawTitle string) (cleanTitle string, tags []string) {
	runes := []rune(rawTitle)
	var kept []rune
	seen := make(map[string]bool)

	for i := 0; i < len(runes); {
		if runes[i] == '#' && (i == 0 || unicode.IsSpace(runes[i-1])) {
			j := i + 1
			for j < len(runes) && isTagChar(runes[j]) {
				j++
			}
			if j > i+1 {
				candidate := string(runes[i+1 : j])
				norm := strings.ToLower(candidate)
				if !seen[norm] {
					seen[norm] = true
					tags = append(tags, candidate)
				}
				i = j
				continue
			}
		}
		kept = append(kept, runes[i])
		i++
	}

	// Rapikan spasi ganda sisa ekstraksi tag.
	cleanTitle = strings.Join(strings.Fields(string(kept)), " ")
	return cleanTitle, tags
}

func validateTagName(raw string) (display string, normalized string, err error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", ErrEmptyName
	}
	if utf8.RuneCountInString(s) > MaxNameLength {
		return "", "", ErrNameTooLong
	}
	for _, r := range s {
		if unicode.IsSpace(r) || r == '#' {
			return "", "", ErrInvalidName
		}
	}
	return s, strings.ToLower(s), nil
}

func normalizeColor(raw string) string {
	c := strings.TrimSpace(raw)
	if c == "" {
		return DefaultColor
	}
	return c
}

func isTagChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-'
}
