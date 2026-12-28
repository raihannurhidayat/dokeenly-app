// Package list mengelola domain, layanan, dan tampilan List, Smart Lists
// (Inbox, Hari Ini, Selesai, Hari Ini global), serta pratinjau Tag workspace.
package list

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
	// MaxNameLength adalah batas panjang nama List.
	MaxNameLength = 60
	// DefaultColor adalah warna titik default List.
	DefaultColor = "#2563EB"
	// DefaultIcon adalah label ikon default List.
	DefaultIcon = "L"

	maxRankLen = 32
)

// ViewMode menentukan tampilan default suatu List.
type ViewMode string

const (
	ViewList   ViewMode = "list"
	ViewKanban ViewMode = "kanban"
)

// SmartListKind menandai jenis Smart List atau Global Today.
type SmartListKind string

const (
	SmartNone        SmartListKind = ""
	SmartInbox       SmartListKind = "inbox"
	SmartToday       SmartListKind = "today"
	SmartCompleted   SmartListKind = "completed"
	SmartGlobalToday SmartListKind = "global_today"
)

var (
	// ErrEmptyName dikembalikan saat nama List kosong.
	ErrEmptyName = errors.New("Nama list tidak boleh kosong.")
	// ErrNameTooLong dikembalikan saat nama List melebihi 60 karakter.
	ErrNameTooLong = errors.New("Nama list maksimal 60 karakter.")
	// ErrInvalidView dikembalikan saat default_view bukan list/kanban.
	ErrInvalidView = errors.New("Default view harus 'list' atau 'kanban'.")
	// ErrInboxProtected dikembalikan saat pengguna mencoba menghapus List Inbox.
	ErrInboxProtected = errors.New("List Inbox tidak dapat dihapus.")
	// ErrMissingWorkspace dikembalikan saat workspace_id kosong.
	ErrMissingWorkspace = errors.New("Workspace wajib dipilih.")
	// ErrNotFound dikembalikan saat List tidak ditemukan pada workspace terkait.
	ErrNotFound = errors.New("List tidak ditemukan.")
)

// List merepresentasikan daftar tugas dalam sebuah Workspace.
type List struct {
	ID          string
	WorkspaceID string
	Name        string
	Icon        string
	Color       string
	IsInbox     bool
	DefaultView ViewMode
	Rank        string
	ArchivedAt  *string
	CreatedAt   string
	UpdatedAt   string
}

// ListWithCount memuat data List beserta jumlah task aktif di dalamnya.
type ListWithCount struct {
	List
	ActiveTaskCount int
}

// SmartCounts menyimpan jumlah task untuk Smart Lists per workspace dan Global Today.
type SmartCounts struct {
	Inbox       int
	Today       int
	Completed   int
	GlobalToday int
}

// TaskViewFilter menentukan query pratinjau task pada area utama Fase 2.
type TaskViewFilter struct {
	WorkspaceID string
	ListID      string
	Smart       SmartListKind
	TodayISO    string
}

// TaskSummary adalah proyeksi read-only ringkas sebuah task untuk tampilan Fase 2.
type TaskSummary struct {
	ID             string
	WorkspaceID    string
	WorkspaceName  string
	WorkspaceColor string
	ListID         string
	ListName       string
	Title          string
	Priority       string
	DueDate        *string
	IsCompleted    bool
}

// TagSummary adalah proyeksi read-only tag milik workspace aktif untuk Sidebar Fase 2.
type TagSummary struct {
	ID    string
	Name  string
	Color string
}

// CreateInput adalah payload pembuatan List baru.
type CreateInput struct {
	WorkspaceID string
	Name        string
	Icon        string
	Color       string
	DefaultView ViewMode
}

// UpdateInput adalah payload pembaruan List.
type UpdateInput struct {
	Name        string
	Icon        string
	Color       string
	DefaultView ViewMode
}

// Repository adalah interface consumer-side untuk persistensi List & Smart Lists (`NFR-1.1`).
type Repository interface {
	ListActiveByWorkspace(ctx context.Context, workspaceID string) ([]ListWithCount, error)
	GetByID(ctx context.Context, workspaceID, listID string) (List, error)
	Create(ctx context.Context, l List) error
	Update(ctx context.Context, l List) error
	UpdateRank(ctx context.Context, workspaceID, listID, rank, updatedAt string) error
	Delete(ctx context.Context, workspaceID, listID string) error
	CountActiveTasksInList(ctx context.Context, workspaceID, listID string) (int, error)
	GetSmartCounts(ctx context.Context, workspaceID, todayISO string) (SmartCounts, error)
	ListTasksForView(ctx context.Context, filter TaskViewFilter) ([]TaskSummary, error)
	ListTagsByWorkspace(ctx context.Context, workspaceID string) ([]TagSummary, error)
}

// Service menyediakan operasi bisnis List & Smart Lists terisolasi per workspace.
type Service struct {
	repo Repository
	now  func() time.Time
}

// NewService membuat Service list baru.
func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
		now:  time.Now,
	}
}

// ListByWorkspace mengembalikan seluruh List aktif milik workspaceID.
func (s *Service) ListByWorkspace(ctx context.Context, workspaceID string) ([]ListWithCount, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return nil, ErrMissingWorkspace
	}
	return s.repo.ListActiveByWorkspace(ctx, workspaceID)
}

// Create membuat List kustom baru (`is_inbox = false`) di dalam workspaceID.
func (s *Service) Create(ctx context.Context, in CreateInput) (List, error) {
	if strings.TrimSpace(in.WorkspaceID) == "" {
		return List{}, ErrMissingWorkspace
	}
	name, err := validateName(in.Name)
	if err != nil {
		return List{}, err
	}
	viewMode, err := normalizeViewMode(in.DefaultView)
	if err != nil {
		return List{}, err
	}

	existing, err := s.repo.ListActiveByWorkspace(ctx, in.WorkspaceID)
	if err != nil {
		return List{}, err
	}
	lastRank := ""
	if len(existing) > 0 {
		lastRank = existing[len(existing)-1].Rank
	}
	rank, err := fracdex.KeyBetween(lastRank, "")
	if err != nil {
		return List{}, fmt.Errorf("list: gagal hitung rank: %w", err)
	}

	id, err := newUUIDv7()
	if err != nil {
		return List{}, err
	}
	now := s.now().UTC().Format(time.RFC3339)

	l := List{
		ID:          id,
		WorkspaceID: in.WorkspaceID,
		Name:        name,
		Icon:        normalizeIcon(in.Icon, name),
		Color:       normalizeColor(in.Color),
		IsInbox:     false,
		DefaultView: viewMode,
		Rank:        rank,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.repo.Create(ctx, l); err != nil {
		return List{}, err
	}
	return l, nil
}

// Update memperbarui atribut List sambil memvalidasi kepemilikan workspace.
func (s *Service) Update(ctx context.Context, workspaceID, listID string, in UpdateInput) (List, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return List{}, ErrMissingWorkspace
	}
	name, err := validateName(in.Name)
	if err != nil {
		return List{}, err
	}
	viewMode, err := normalizeViewMode(in.DefaultView)
	if err != nil {
		return List{}, err
	}

	l, err := s.repo.GetByID(ctx, workspaceID, listID)
	if err != nil {
		return List{}, err
	}
	l.Name = name
	l.Icon = normalizeIcon(in.Icon, name)
	l.Color = normalizeColor(in.Color)
	l.DefaultView = viewMode
	l.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	if err := s.repo.Update(ctx, l); err != nil {
		return List{}, err
	}
	return l, nil
}

// Reorder mengubah posisi urutan List dalam workspace (1-row write fracdex).
func (s *Service) Reorder(ctx context.Context, workspaceID, listID, prevRank, nextRank string) (string, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return "", ErrMissingWorkspace
	}
	newRank, err := fracdex.KeyBetween(prevRank, nextRank)
	if err != nil {
		return "", fmt.Errorf("list: gagal hitung rank baru: %w", err)
	}
	now := s.now().UTC().Format(time.RFC3339)
	if len(newRank) <= maxRankLen {
		if err := s.repo.UpdateRank(ctx, workspaceID, listID, newRank, now); err != nil {
			return "", err
		}
		return newRank, nil
	}

	all, err := s.repo.ListActiveByWorkspace(ctx, workspaceID)
	if err != nil {
		return "", err
	}
	ranks, err := fracdex.NKeysBetween("", "", uint(len(all)))
	if err != nil {
		return "", err
	}
	for i, item := range all {
		if err := s.repo.UpdateRank(ctx, workspaceID, item.ID, ranks[i], now); err != nil {
			return "", err
		}
		if item.ID == listID {
			newRank = ranks[i]
		}
	}
	return newRank, nil
}

// Delete menghapus List kustom setelah memastikan List tersebut bukan Inbox.
func (s *Service) Delete(ctx context.Context, workspaceID, listID string) error {
	if strings.TrimSpace(workspaceID) == "" {
		return ErrMissingWorkspace
	}
	l, err := s.repo.GetByID(ctx, workspaceID, listID)
	if err != nil {
		return err
	}
	if l.IsInbox {
		return ErrInboxProtected
	}
	return s.repo.Delete(ctx, workspaceID, listID)
}

// CountActiveTasksInList mengembalikan jumlah task aktif pada List untuk dialog konfirmasi hapus.
func (s *Service) CountActiveTasksInList(ctx context.Context, workspaceID, listID string) (int, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return 0, ErrMissingWorkspace
	}
	return s.repo.CountActiveTasksInList(ctx, workspaceID, listID)
}

// GetSmartCounts mengembalikan counter Smart Lists milik workspaceID dan Global Today.
func (s *Service) GetSmartCounts(ctx context.Context, workspaceID, todayISO string) (SmartCounts, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return SmartCounts{}, ErrMissingWorkspace
	}
	if todayISO == "" {
		todayISO = s.now().Format("2006-01-02")
	}
	return s.repo.GetSmartCounts(ctx, workspaceID, todayISO)
}

// ListTasksForView mengembalikan daftar task read-only terisolasi per workspace (kecuali SmartGlobalToday).
func (s *Service) ListTasksForView(ctx context.Context, filter TaskViewFilter) ([]TaskSummary, error) {
	if filter.Smart != SmartGlobalToday && strings.TrimSpace(filter.WorkspaceID) == "" {
		return nil, ErrMissingWorkspace
	}
	if filter.TodayISO == "" {
		filter.TodayISO = s.now().Format("2006-01-02")
	}
	return s.repo.ListTasksForView(ctx, filter)
}

// ListTagSummariesByWorkspace mengembalikan daftar tag read-only milik workspace aktif.
func (s *Service) ListTagSummariesByWorkspace(ctx context.Context, workspaceID string) ([]TagSummary, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return nil, ErrMissingWorkspace
	}
	return s.repo.ListTagsByWorkspace(ctx, workspaceID)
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

func normalizeViewMode(mode ViewMode) (ViewMode, error) {
	if mode == "" {
		return ViewList, nil
	}
	if mode != ViewList && mode != ViewKanban {
		return "", ErrInvalidView
	}
	return mode, nil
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
		return "", fmt.Errorf("list: gagal generate UUIDv7: %w", err)
	}
	return id.String(), nil
}
