// Package workspace mengelola domain, layanan, dan tampilan Workspace beserta
// Workspace Switcher dan badge task overdue/hari ini.
package workspace

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"roci.dev/fracdex"
)

const (
	// MaxNameLength adalah batas panjang nama workspace.
	MaxNameLength = 60
	// DefaultColor adalah warna aksen default workspace.
	DefaultColor = "#2563EB"
	// DefaultIcon adalah label ikon teks default workspace.
	DefaultIcon = "W"

	maxRankLen = 32
)

var (
	// ErrEmptyName dikembalikan saat nama workspace kosong setelah di-trim.
	ErrEmptyName = errors.New("Nama workspace tidak boleh kosong.")
	// ErrNameTooLong dikembalikan saat nama workspace melebihi batas karakter.
	ErrNameTooLong = errors.New("Nama workspace maksimal 60 karakter.")
	// ErrLastWorkspace dikembalikan saat pengguna mencoba menghapus/mengarsipkan satu-satunya workspace aktif.
	ErrLastWorkspace = errors.New("Minimal harus ada 1 workspace aktif.")
	// ErrNotFound dikembalikan saat workspace tidak ditemukan.
	ErrNotFound = errors.New("Workspace tidak ditemukan.")
)

// PresetColors adalah pilihan warna aksen workspace untuk UI.
var PresetColors = []string{
	"#2563EB", // Biru
	"#7C3AED", // Ungu
	"#059669", // Hijau
	"#D97706", // Oranye
	"#DC2626", // Merah
	"#0891B2", // Teal
}

// Workspace merepresentasikan ruang kerja terisolasi milik pengguna.
type Workspace struct {
	ID         string
	Name       string
	Icon       string
	Color      string
	IsDefault  bool
	Rank       string
	ArchivedAt *string
	CreatedAt  string
	UpdatedAt  string
}

// InboxSeed membawa data List Inbox default yang dibuat atomik bersama Workspace baru.
type InboxSeed struct {
	ID        string
	Name      string
	Rank      string
	CreatedAt string
	UpdatedAt string
}

// ImpactStats menyimpan jumlah List dan Task aktif di dalam suatu workspace untuk konfirmasi hapus.
type ImpactStats struct {
	ListCount int
	TaskCount int
}

// CreateInput adalah payload pembuatan workspace baru.
type CreateInput struct {
	Name  string
	Icon  string
	Color string
}

// UpdateInput adalah payload pembaruan workspace.
type UpdateInput struct {
	Name  string
	Icon  string
	Color string
}

// Repository adalah interface consumer-side untuk persistensi Workspace (`NFR-1.1`).
type Repository interface {
	ListActive(ctx context.Context) ([]Workspace, error)
	GetByID(ctx context.Context, id string) (Workspace, error)
	CreateWithInbox(ctx context.Context, w Workspace, inbox InboxSeed) error
	Update(ctx context.Context, w Workspace) error
	UpdateRank(ctx context.Context, id, rank, updatedAt string) error
	ArchiveOrDelete(ctx context.Context, id string, hardDelete bool, archivedAt string) error
	CountDueByWorkspace(ctx context.Context, todayISO string) (map[string]int, error)
	CountImpact(ctx context.Context, id string) (ImpactStats, error)
}

// Service menyediakan operasi bisnis Workspace yang aman dan tervalidasi.
type Service struct {
	repo Repository
	now  func() time.Time
}

// NewService membuat Service workspace baru.
func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
		now:  time.Now,
	}
}

// EnsureDefaultWorkspace memastikan minimal 1 workspace aktif tersedia ("Pribadi" + "Inbox").
func (s *Service) EnsureDefaultWorkspace(ctx context.Context) (Workspace, error) {
	list, err := s.repo.ListActive(ctx)
	if err != nil {
		return Workspace{}, err
	}
	if len(list) > 0 {
		return list[0], nil
	}

	now := s.now().UTC().Format(time.RFC3339)
	wsID, err := newUUIDv7()
	if err != nil {
		return Workspace{}, err
	}
	inboxID, err := newUUIDv7()
	if err != nil {
		return Workspace{}, err
	}
	rank, err := fracdex.KeyBetween("", "")
	if err != nil {
		return Workspace{}, fmt.Errorf("workspace: gagal hitung rank awal: %w", err)
	}

	ws := Workspace{
		ID:        wsID,
		Name:      "Pribadi",
		Icon:      "P",
		Color:     DefaultColor,
		IsDefault: true,
		Rank:      rank,
		CreatedAt: now,
		UpdatedAt: now,
	}
	inbox := InboxSeed{
		ID:        inboxID,
		Name:      "Inbox",
		Rank:      rank,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.repo.CreateWithInbox(ctx, ws, inbox); err != nil {
		return Workspace{}, err
	}
	return ws, nil
}

// ListActive mengembalikan daftar workspace aktif terurut deterministik.
func (s *Service) ListActive(ctx context.Context) ([]Workspace, error) {
	return s.repo.ListActive(ctx)
}

// Create membuat workspace baru sekaligus List Inbox default secara atomik.
func (s *Service) Create(ctx context.Context, in CreateInput) (Workspace, error) {
	name, err := validateName(in.Name)
	if err != nil {
		return Workspace{}, err
	}
	existing, err := s.repo.ListActive(ctx)
	if err != nil {
		return Workspace{}, err
	}
	lastRank := ""
	if len(existing) > 0 {
		lastRank = existing[len(existing)-1].Rank
	}
	rank, err := fracdex.KeyBetween(lastRank, "")
	if err != nil {
		return Workspace{}, fmt.Errorf("workspace: gagal hitung rank: %w", err)
	}
	inboxRank, err := fracdex.KeyBetween("", "")
	if err != nil {
		return Workspace{}, fmt.Errorf("workspace: gagal hitung rank inbox: %w", err)
	}

	now := s.now().UTC().Format(time.RFC3339)
	wsID, err := newUUIDv7()
	if err != nil {
		return Workspace{}, err
	}
	inboxID, err := newUUIDv7()
	if err != nil {
		return Workspace{}, err
	}

	ws := Workspace{
		ID:        wsID,
		Name:      name,
		Icon:      normalizeIcon(in.Icon, name),
		Color:     normalizeColor(in.Color),
		IsDefault: len(existing) == 0,
		Rank:      rank,
		CreatedAt: now,
		UpdatedAt: now,
	}
	inbox := InboxSeed{
		ID:        inboxID,
		Name:      "Inbox",
		Rank:      inboxRank,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.repo.CreateWithInbox(ctx, ws, inbox); err != nil {
		return Workspace{}, err
	}
	return ws, nil
}

// Update memperbarui nama, ikon, dan warna workspace.
func (s *Service) Update(ctx context.Context, id string, in UpdateInput) (Workspace, error) {
	name, err := validateName(in.Name)
	if err != nil {
		return Workspace{}, err
	}
	ws, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return Workspace{}, err
	}
	ws.Name = name
	ws.Icon = normalizeIcon(in.Icon, name)
	ws.Color = normalizeColor(in.Color)
	ws.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	if err := s.repo.Update(ctx, ws); err != nil {
		return Workspace{}, err
	}
	return ws, nil
}

// Reorder memindahkan satu workspace di antara beforeRank dan afterRank (1-row write),
// atau melakukan rebalance bila panjang rank melebihi batas.
func (s *Service) Reorder(ctx context.Context, movedID, beforeRank, afterRank string) (string, error) {
	newRank, err := fracdex.KeyBetween(beforeRank, afterRank)
	if err != nil {
		return "", fmt.Errorf("workspace: gagal hitung rank baru: %w", err)
	}
	now := s.now().UTC().Format(time.RFC3339)
	if len(newRank) <= maxRankLen {
		if err := s.repo.UpdateRank(ctx, movedID, newRank, now); err != nil {
			return "", err
		}
		return newRank, nil
	}

	// Fallback rebalance jika string rank memanjang.
	all, err := s.repo.ListActive(ctx)
	if err != nil {
		return "", err
	}
	ranks, err := fracdex.NKeysBetween("", "", uint(len(all)))
	if err != nil {
		return "", err
	}
	for i, w := range all {
		if err := s.repo.UpdateRank(ctx, w.ID, ranks[i], now); err != nil {
			return "", err
		}
		if w.ID == movedID {
			newRank = ranks[i]
		}
	}
	return newRank, nil
}

// ArchiveOrDelete mengarsipkan atau menghapus workspace, menolak jika tinggal 1 workspace aktif,
// dan mengembalikan fallbackWorkspaceID untuk perpindahan konteks otomatis.
func (s *Service) ArchiveOrDelete(ctx context.Context, id string, hardDelete bool) (fallbackWorkspaceID string, err error) {
	active, err := s.repo.ListActive(ctx)
	if err != nil {
		return "", err
	}
	if len(active) <= 1 {
		return "", ErrLastWorkspace
	}
	found := false
	for _, w := range active {
		if w.ID == id {
			found = true
			continue
		}
		if fallbackWorkspaceID == "" {
			fallbackWorkspaceID = w.ID
		}
	}
	if !found {
		return "", ErrNotFound
	}
	now := s.now().UTC().Format(time.RFC3339)
	if err := s.repo.ArchiveOrDelete(ctx, id, hardDelete, now); err != nil {
		return "", err
	}
	return fallbackWorkspaceID, nil
}

// CountDueBadges mengembalikan peta workspace_id -> jumlah task overdue/jatuh tempo hari ini.
func (s *Service) CountDueBadges(ctx context.Context, todayISO string) (map[string]int, error) {
	if todayISO == "" {
		todayISO = s.now().Format("2006-01-02")
	}
	return s.repo.CountDueByWorkspace(ctx, todayISO)
}

// CountImpact mengembalikan jumlah List dan Task aktif pada suatu workspace.
func (s *Service) CountImpact(ctx context.Context, id string) (ImpactStats, error) {
	return s.repo.CountImpact(ctx, id)
}

func validateName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", ErrEmptyName
	}
	if utf8.RuneCountInString(name) > MaxNameLength {
		return "", ErrNameTooLong
	}
	return name, nil
}

func normalizeIcon(raw, fallbackName string) string {
	icon := strings.TrimSpace(raw)
	if icon != "" {
		return icon
	}
	for _, r := range fallbackName {
		return strings.ToUpper(string(r))
	}
	return DefaultIcon
}

func normalizeColor(raw string) string {
	c := strings.TrimSpace(raw)
	if c == "" {
		return DefaultColor
	}
	return c
}

func newUUIDv7() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("workspace: gagal generate UUIDv7: %w", err)
	}
	return id.String(), nil
}
