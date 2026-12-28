// Package task mengelola Task, Subtask 1 level, Soft Delete/Trash, Undo,
// pencarian kata kunci aman, serta Detail Pane responsif dengan Markdown GPU native.
package task

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"roci.dev/fracdex"
)

const (
	// MaxTitleLength adalah batas panjang judul task dan subtask.
	MaxTitleLength = 200
	// MaxDescriptionLength adalah batas panjang catatan Markdown.
	MaxDescriptionLength = 50000
	maxRankLen           = 32
)

// Priority menentukan tingkat prioritas task.
type Priority string

const (
	PriorityNone   Priority = "none"
	PriorityLow    Priority = "low"
	PriorityMedium Priority = "medium"
	PriorityHigh   Priority = "high"
)

// FilterMode menentukan logika filter multi-tag.
type FilterMode string

const (
	FilterAND FilterMode = "and"
	FilterOR  FilterMode = "or"
)

// SmartView menandai Smart List yang sedang dilihat.
type SmartView string

const (
	SmartNone        SmartView = ""
	SmartInbox       SmartView = "inbox"
	SmartToday       SmartView = "today"
	SmartCompleted   SmartView = "completed"
	SmartGlobalToday SmartView = "global_today"
)

var (
	// ErrEmptyTitle dikembalikan saat judul task/subtask kosong.
	ErrEmptyTitle = errors.New("Judul tidak boleh kosong.")
	// ErrTitleTooLong dikembalikan saat judul melebihi 200 karakter.
	ErrTitleTooLong = errors.New("Judul maksimal 200 karakter.")
	// ErrDescriptionTooLong dikembalikan saat deskripsi Markdown melebihi 50.000 karakter.
	ErrDescriptionTooLong = errors.New("Catatan maksimal 50.000 karakter.")
	// ErrInvalidPriority dikembalikan saat prioritas di luar none/low/medium/high.
	ErrInvalidPriority = errors.New("Prioritas tidak valid.")
	// ErrInvalidDueDate dikembalikan saat due_date bukan YYYY-MM-DD.
	ErrInvalidDueDate = errors.New("Format tanggal harus YYYY-MM-DD.")
	// ErrInvalidDueTime dikembalikan saat due_time bukan HH:mm.
	ErrInvalidDueTime = errors.New("Format waktu harus HH:mm.")
	// ErrMissingWorkspace dikembalikan saat workspace_id kosong.
	ErrMissingWorkspace = errors.New("Workspace wajib dipilih.")
	// ErrMissingList dikembalikan saat list_id kosong.
	ErrMissingList = errors.New("List wajib dipilih.")
	// ErrNotFound dikembalikan saat task/subtask tidak ditemukan.
	ErrNotFound = errors.New("Task tidak ditemukan.")

	dueTimePattern = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
)

// TagRef adalah referensi ringkas Tag yang terpasang pada Task.
type TagRef struct {
	ID    string
	Name  string
	Color string
}

// Task merepresentasikan entitas tugas lengkap.
type Task struct {
	ID            string
	WorkspaceID   string
	ListID        string
	SectionID     *string
	Title         string
	DescriptionMD string
	Priority      Priority
	DueDate       *string
	DueTime       *string
	IsCompleted   bool
	CompletedAt   *string
	Rank          string
	DeletedAt     *string
	CreatedAt     string
	UpdatedAt     string
}

// TaskItem adalah proyeksi kaya untuk tampilan daftar & Trash.
type TaskItem struct {
	Task
	ListName       string
	WorkspaceName  string
	WorkspaceColor string
	Tags           []TagRef
	SubtaskDone    int
	SubtaskTotal   int
}

// Subtask merepresentasikan checklist 1 level di dalam sebuah task.
type Subtask struct {
	ID          string
	TaskID      string
	Title       string
	IsCompleted bool
	Rank        string
	CreatedAt   string
	UpdatedAt   string
}

// CompletionSnapshot menyimpan status sebelumnya untuk toast Undo 5 detik.
type CompletionSnapshot struct {
	TaskID      string
	WasComplete bool
	CompletedAt *string
}

// CreateInput adalah payload pembuatan task baru.
type CreateInput struct {
	WorkspaceID   string
	ListID        string
	SectionID     *string
	Title         string
	DescriptionMD string
	Priority      Priority
	DueDate       *string
	DueTime       *string
	TagIDs        []string
}

// UpdatePatch adalah payload pembaruan penuh atribut task dari Detail Pane.
type UpdatePatch struct {
	ListID        string
	SectionID     *string
	Title         string
	DescriptionMD string
	Priority      Priority
	DueDate       *string
	DueTime       *string
	TagIDs        []string
}

// ListQuery adalah parameter filter terpadu untuk area utama.
type ListQuery struct {
	WorkspaceID         string
	ListID              string
	Smart               SmartView
	TagIDs              []string
	TagFilterMode       FilterMode
	SearchQuery         string
	SearchAllWorkspaces bool
	TodayISO            string
}

// Repository adalah interface consumer-side untuk persistensi Task & Subtask (`NFR-1.1`).
type Repository interface {
	GetByID(ctx context.Context, workspaceID, taskID string) (TaskItem, error)
	ListItems(ctx context.Context, q ListQuery) ([]TaskItem, error)
	ListTrash(ctx context.Context, workspaceID string) ([]TaskItem, error)
	CountTrash(ctx context.Context, workspaceID string) (int, error)
	LastRankInList(ctx context.Context, workspaceID, listID string) (string, error)
	CreateWithTags(ctx context.Context, t Task, tagIDs []string) error
	UpdateWithTags(ctx context.Context, t Task, tagIDs []string) error
	SetCompleted(ctx context.Context, workspaceID, taskID string, completed bool, completedAt *string, updatedAt string) error
	SoftDelete(ctx context.Context, workspaceID, taskID, deletedAt, updatedAt string) error
	Restore(ctx context.Context, workspaceID, taskID, updatedAt string) error
	DeletePermanent(ctx context.Context, workspaceID, taskID string) error
	EmptyTrash(ctx context.Context, workspaceID string) error

	ListSubtasks(ctx context.Context, taskID string) ([]Subtask, error)
	CreateSubtask(ctx context.Context, st Subtask) error
	UpdateSubtask(ctx context.Context, st Subtask) error
	DeleteSubtask(ctx context.Context, taskID, subtaskID string) error
	UpdateSubtaskRank(ctx context.Context, taskID, subtaskID, rank, updatedAt string) error
}

// Service menyediakan operasi bisnis Task, Subtask, Trash, Undo, dan Search.
type Service struct {
	repo Repository
	now  func() time.Time
}

// NewService membuat Service task baru.
func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
		now:  time.Now,
	}
}

// GetByID mengambil detail lengkap 1 task beserta tags dan jumlah subtask.
func (s *Service) GetByID(ctx context.Context, workspaceID, taskID string) (TaskItem, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return TaskItem{}, ErrMissingWorkspace
	}
	return s.repo.GetByID(ctx, workspaceID, taskID)
}

// ListItems menjalankan query terpadu untuk Smart Lists, List, Tag View, dan Search.
func (s *Service) ListItems(ctx context.Context, q ListQuery) ([]TaskItem, error) {
	if q.Smart != SmartGlobalToday && !q.SearchAllWorkspaces && strings.TrimSpace(q.WorkspaceID) == "" {
		return nil, ErrMissingWorkspace
	}
	if q.TagFilterMode != FilterOR {
		q.TagFilterMode = FilterAND
	}
	if q.TodayISO == "" {
		q.TodayISO = s.now().Format("2006-01-02")
	}
	q.SearchQuery = strings.TrimSpace(q.SearchQuery)
	return s.repo.ListItems(ctx, q)
}

// Create memvalidasi dan membuat task baru beserta tautan tags dalam satu transaksi atomik.
func (s *Service) Create(ctx context.Context, in CreateInput) (Task, error) {
	if strings.TrimSpace(in.WorkspaceID) == "" {
		return Task{}, ErrMissingWorkspace
	}
	if strings.TrimSpace(in.ListID) == "" {
		return Task{}, ErrMissingList
	}
	title, err := validateTitle(in.Title)
	if err != nil {
		return Task{}, err
	}
	if err := validateDescription(in.DescriptionMD); err != nil {
		return Task{}, err
	}
	prio, err := normalizePriority(in.Priority)
	if err != nil {
		return Task{}, err
	}
	dueDate, err := validateDueDate(in.DueDate)
	if err != nil {
		return Task{}, err
	}
	dueTime, err := validateDueTime(in.DueTime)
	if err != nil {
		return Task{}, err
	}

	lastRank, err := s.repo.LastRankInList(ctx, in.WorkspaceID, in.ListID)
	if err != nil {
		return Task{}, err
	}
	rank, err := fracdex.KeyBetween(lastRank, "")
	if err != nil {
		return Task{}, fmt.Errorf("task: gagal hitung rank: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Task{}, fmt.Errorf("task: gagal generate UUIDv7: %w", err)
	}
	now := s.now().UTC().Format(time.RFC3339)

	t := Task{
		ID:            id.String(),
		WorkspaceID:   in.WorkspaceID,
		ListID:        in.ListID,
		SectionID:     in.SectionID,
		Title:         title,
		DescriptionMD: in.DescriptionMD,
		Priority:      prio,
		DueDate:       dueDate,
		DueTime:       dueTime,
		Rank:          rank,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.repo.CreateWithTags(ctx, t, dedupeStrings(in.TagIDs)); err != nil {
		return Task{}, err
	}
	return t, nil
}

// Update memperbarui atribut task dan sinkronisasi multi-tag.
func (s *Service) Update(ctx context.Context, workspaceID, taskID string, patch UpdatePatch) (Task, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return Task{}, ErrMissingWorkspace
	}
	current, err := s.repo.GetByID(ctx, workspaceID, taskID)
	if err != nil {
		return Task{}, err
	}
	title, err := validateTitle(patch.Title)
	if err != nil {
		return Task{}, err
	}
	if err := validateDescription(patch.DescriptionMD); err != nil {
		return Task{}, err
	}
	prio, err := normalizePriority(patch.Priority)
	if err != nil {
		return Task{}, err
	}
	dueDate, err := validateDueDate(patch.DueDate)
	if err != nil {
		return Task{}, err
	}
	dueTime, err := validateDueTime(patch.DueTime)
	if err != nil {
		return Task{}, err
	}
	listID := strings.TrimSpace(patch.ListID)
	if listID == "" {
		listID = current.ListID
	}

	updated := current.Task
	updated.ListID = listID
	updated.SectionID = patch.SectionID
	updated.Title = title
	updated.DescriptionMD = patch.DescriptionMD
	updated.Priority = prio
	updated.DueDate = dueDate
	updated.DueTime = dueTime
	updated.UpdatedAt = s.now().UTC().Format(time.RFC3339)

	// Jika task berpindah List, section lama tidak lagi valid di List baru.
	if listID != current.ListID {
		updated.SectionID = nil
	}

	if err := s.repo.UpdateWithTags(ctx, updated, dedupeStrings(patch.TagIDs)); err != nil {
		return Task{}, err
	}
	return updated, nil
}

// SetCompleted mengubah status selesai task manual dan mengembalikan snapshot untuk Undo.
func (s *Service) SetCompleted(ctx context.Context, workspaceID, taskID string, completed bool) (CompletionSnapshot, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return CompletionSnapshot{}, ErrMissingWorkspace
	}
	cur, err := s.repo.GetByID(ctx, workspaceID, taskID)
	if err != nil {
		return CompletionSnapshot{}, err
	}
	snap := CompletionSnapshot{
		TaskID:      cur.ID,
		WasComplete: cur.IsCompleted,
		CompletedAt: cur.CompletedAt,
	}

	now := s.now().UTC().Format(time.RFC3339)
	var completedAt *string
	if completed {
		completedAt = &now
	}
	if err := s.repo.SetCompleted(ctx, workspaceID, taskID, completed, completedAt, now); err != nil {
		return CompletionSnapshot{}, err
	}
	return snap, nil
}

// RestoreCompletion mengembalikan status selesai dari snapshot Undo.
func (s *Service) RestoreCompletion(ctx context.Context, workspaceID string, snap CompletionSnapshot) error {
	now := s.now().UTC().Format(time.RFC3339)
	return s.repo.SetCompleted(ctx, workspaceID, snap.TaskID, snap.WasComplete, snap.CompletedAt, now)
}

// SoftDelete memindahkan task ke Sampah tanpa menghapus relasi section, subtask, maupun tags.
func (s *Service) SoftDelete(ctx context.Context, workspaceID, taskID string) error {
	if strings.TrimSpace(workspaceID) == "" {
		return ErrMissingWorkspace
	}
	now := s.now().UTC().Format(time.RFC3339)
	return s.repo.SoftDelete(ctx, workspaceID, taskID, now, now)
}

// Restore memulihkan task dari Sampah kembali ke List & section_id asalnya.
func (s *Service) Restore(ctx context.Context, workspaceID, taskID string) error {
	if strings.TrimSpace(workspaceID) == "" {
		return ErrMissingWorkspace
	}
	now := s.now().UTC().Format(time.RFC3339)
	return s.repo.Restore(ctx, workspaceID, taskID, now)
}

// DeletePermanent menghapus task secara permanen dari basis data.
func (s *Service) DeletePermanent(ctx context.Context, workspaceID, taskID string) error {
	if strings.TrimSpace(workspaceID) == "" {
		return ErrMissingWorkspace
	}
	return s.repo.DeletePermanent(ctx, workspaceID, taskID)
}

// EmptyTrash menghapus permanen seluruh task yang berada di Sampah workspace aktif.
func (s *Service) EmptyTrash(ctx context.Context, workspaceID string) error {
	if strings.TrimSpace(workspaceID) == "" {
		return ErrMissingWorkspace
	}
	return s.repo.EmptyTrash(ctx, workspaceID)
}

// ListTrash mengembalikan seluruh task terhapus (soft delete) di workspace aktif.
func (s *Service) ListTrash(ctx context.Context, workspaceID string) ([]TaskItem, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return nil, ErrMissingWorkspace
	}
	return s.repo.ListTrash(ctx, workspaceID)
}

// CountTrash mengembalikan jumlah task di Sampah workspace aktif.
func (s *Service) CountTrash(ctx context.Context, workspaceID string) (int, error) {
	if strings.TrimSpace(workspaceID) == "" {
		return 0, ErrMissingWorkspace
	}
	return s.repo.CountTrash(ctx, workspaceID)
}

// ListSubtasks mengembalikan checklist 1 level untuk suatu task.
func (s *Service) ListSubtasks(ctx context.Context, taskID string) ([]Subtask, error) {
	return s.repo.ListSubtasks(ctx, taskID)
}

// AddSubtask menambahkan item checklist 1 level baru pada taskID.
func (s *Service) AddSubtask(ctx context.Context, taskID, rawTitle string) (Subtask, error) {
	title, err := validateTitle(rawTitle)
	if err != nil {
		return Subtask{}, err
	}
	existing, err := s.repo.ListSubtasks(ctx, taskID)
	if err != nil {
		return Subtask{}, err
	}
	lastRank := ""
	if len(existing) > 0 {
		lastRank = existing[len(existing)-1].Rank
	}
	rank, err := fracdex.KeyBetween(lastRank, "")
	if err != nil {
		return Subtask{}, fmt.Errorf("task: gagal hitung rank subtask: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Subtask{}, fmt.Errorf("task: gagal generate UUIDv7 subtask: %w", err)
	}
	now := s.now().UTC().Format(time.RFC3339)

	st := Subtask{
		ID:        id.String(),
		TaskID:    taskID,
		Title:     title,
		Rank:      rank,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := s.repo.CreateSubtask(ctx, st); err != nil {
		return Subtask{}, err
	}
	return st, nil
}

// ToggleSubtask mengubah status selesai subtask.
func (s *Service) ToggleSubtask(ctx context.Context, st Subtask, completed bool) (Subtask, error) {
	st.IsCompleted = completed
	st.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	if err := s.repo.UpdateSubtask(ctx, st); err != nil {
		return Subtask{}, err
	}
	return st, nil
}

// RenameSubtask mengubah judul subtask.
func (s *Service) RenameSubtask(ctx context.Context, st Subtask, rawTitle string) (Subtask, error) {
	title, err := validateTitle(rawTitle)
	if err != nil {
		return Subtask{}, err
	}
	st.Title = title
	st.UpdatedAt = s.now().UTC().Format(time.RFC3339)
	if err := s.repo.UpdateSubtask(ctx, st); err != nil {
		return Subtask{}, err
	}
	return st, nil
}

// ReorderSubtask mengubah urutan subtask dengan 1-row fractional indexing.
func (s *Service) ReorderSubtask(ctx context.Context, taskID, subtaskID, prevRank, nextRank string) (string, error) {
	newRank, err := fracdex.KeyBetween(prevRank, nextRank)
	if err != nil {
		return "", fmt.Errorf("task: gagal hitung rank subtask: %w", err)
	}
	now := s.now().UTC().Format(time.RFC3339)
	if len(newRank) <= maxRankLen {
		if err := s.repo.UpdateSubtaskRank(ctx, taskID, subtaskID, newRank, now); err != nil {
			return "", err
		}
		return newRank, nil
	}

	all, err := s.repo.ListSubtasks(ctx, taskID)
	if err != nil {
		return "", err
	}
	ranks, err := fracdex.NKeysBetween("", "", uint(len(all)))
	if err != nil {
		return "", err
	}
	for i, item := range all {
		if err := s.repo.UpdateSubtaskRank(ctx, taskID, item.ID, ranks[i], now); err != nil {
			return "", err
		}
		if item.ID == subtaskID {
			newRank = ranks[i]
		}
	}
	return newRank, nil
}

// DeleteSubtask menghapus item subtask.
func (s *Service) DeleteSubtask(ctx context.Context, taskID, subtaskID string) error {
	return s.repo.DeleteSubtask(ctx, taskID, subtaskID)
}

// EscapeLikePattern mengamankan karakter wildcard SQLite LIKE ('\', '%', '_').
func EscapeLikePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

func validateTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if title == "" {
		return "", ErrEmptyTitle
	}
	if utf8.RuneCountInString(title) > MaxTitleLength {
		return "", ErrTitleTooLong
	}
	return title, nil
}

func validateDescription(desc string) error {
	if utf8.RuneCountInString(desc) > MaxDescriptionLength {
		return ErrDescriptionTooLong
	}
	return nil
}

func normalizePriority(p Priority) (Priority, error) {
	if p == "" {
		return PriorityNone, nil
	}
	switch p {
	case PriorityNone, PriorityLow, PriorityMedium, PriorityHigh:
		return p, nil
	default:
		return "", ErrInvalidPriority
	}
}

func validateDueDate(d *string) (*string, error) {
	if d == nil || strings.TrimSpace(*d) == "" {
		return nil, nil
	}
	val := strings.TrimSpace(*d)
	if _, err := time.Parse("2006-01-02", val); err != nil {
		return nil, ErrInvalidDueDate
	}
	return &val, nil
}

func validateDueTime(tm *string) (*string, error) {
	if tm == nil || strings.TrimSpace(*tm) == "" {
		return nil, nil
	}
	val := strings.TrimSpace(*tm)
	if !dueTimePattern.MatchString(val) {
		return nil, ErrInvalidDueTime
	}
	return &val, nil
}

func dedupeStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
