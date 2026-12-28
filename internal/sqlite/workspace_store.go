package sqlite

import (
	"context"
	"fmt"

	"dokeenly-app/internal/workspace"
)

// WorkspaceStore adalah implementasi SQLite konkret untuk internal/workspace.Repository.
type WorkspaceStore struct {
	db *DB
}

// NewWorkspaceStore membuat WorkspaceStore baru.
func NewWorkspaceStore(db *DB) *WorkspaceStore {
	return &WorkspaceStore{db: db}
}

// ListActive mengembalikan semua workspace non-arsip terurut deterministik.
func (s *WorkspaceStore) ListActive(ctx context.Context) ([]workspace.Workspace, error) {
	const q = `SELECT id, name, icon, color, is_default, rank, archived_at, created_at, updated_at
		FROM workspaces
		WHERE archived_at IS NULL
		ORDER BY rank ASC, created_at ASC`
	rows, err := s.db.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("sqlite: gagal list workspaces: %w", err)
	}
	out := make([]workspace.Workspace, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, scanWorkspaceRow(r))
	}
	return out, nil
}

// GetByID mengembalikan 1 workspace berdasarkan ID.
func (s *WorkspaceStore) GetByID(ctx context.Context, id string) (workspace.Workspace, error) {
	const q = `SELECT id, name, icon, color, is_default, rank, archived_at, created_at, updated_at
		FROM workspaces
		WHERE id = ? AND archived_at IS NULL
		LIMIT 1`
	rows, err := s.db.Query(ctx, q, id)
	if err != nil {
		return workspace.Workspace{}, fmt.Errorf("sqlite: gagal ambil workspace %q: %w", id, err)
	}
	if len(rows.Values) == 0 {
		return workspace.Workspace{}, workspace.ErrNotFound
	}
	return scanWorkspaceRow(rows.Values[0]), nil
}

// CreateWithInbox membuat workspace beserta List Inbox default secara atomik dalam 1 transaksi.
func (s *WorkspaceStore) CreateWithInbox(ctx context.Context, w workspace.Workspace, inbox workspace.InboxSeed) error {
	isDef := int64(0)
	if w.IsDefault {
		isDef = 1
	}
	stmts := []Statement{
		{
			SQL: `INSERT INTO workspaces (id, name, icon, color, is_default, rank, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			Args: []any{w.ID, w.Name, w.Icon, w.Color, isDef, w.Rank, w.CreatedAt, w.UpdatedAt},
		},
		{
			SQL: `INSERT INTO lists (id, workspace_id, name, icon, color, is_inbox, default_view, rank, created_at, updated_at)
				VALUES (?, ?, ?, 'I', ?, 1, 'list', ?, ?, ?)`,
			Args: []any{inbox.ID, w.ID, inbox.Name, w.Color, inbox.Rank, inbox.CreatedAt, inbox.UpdatedAt},
		},
	}
	if _, err := s.db.Transaction(ctx, stmts); err != nil {
		return fmt.Errorf("sqlite: gagal buat workspace beserta inbox: %w", err)
	}
	return nil
}

// Update memperbarui atribut workspace.
func (s *WorkspaceStore) Update(ctx context.Context, w workspace.Workspace) error {
	const q = `UPDATE workspaces SET name = ?, icon = ?, color = ?, updated_at = ? WHERE id = ? AND archived_at IS NULL`
	res, err := s.db.Execute(ctx, q, w.Name, w.Icon, w.Color, w.UpdatedAt, w.ID)
	if err != nil {
		return fmt.Errorf("sqlite: gagal update workspace %q: %w", w.ID, err)
	}
	if res.Changes == 0 {
		return workspace.ErrNotFound
	}
	return nil
}

// UpdateRank memperbarui tepat 1 baris rank workspace.
func (s *WorkspaceStore) UpdateRank(ctx context.Context, id, rank, updatedAt string) error {
	const q = `UPDATE workspaces SET rank = ?, updated_at = ? WHERE id = ? AND archived_at IS NULL`
	res, err := s.db.Execute(ctx, q, rank, updatedAt, id)
	if err != nil {
		return fmt.Errorf("sqlite: gagal update rank workspace %q: %w", id, err)
	}
	if res.Changes == 0 {
		return workspace.ErrNotFound
	}
	return nil
}

// ArchiveOrDelete mengarsipkan atau menghapus permanen workspace.
func (s *WorkspaceStore) ArchiveOrDelete(ctx context.Context, id string, hardDelete bool, archivedAt string) error {
	if hardDelete {
		res, err := s.db.Execute(ctx, "DELETE FROM workspaces WHERE id = ?", id)
		if err != nil {
			return fmt.Errorf("sqlite: gagal hapus workspace %q: %w", id, err)
		}
		if res.Changes == 0 {
			return workspace.ErrNotFound
		}
		return nil
	}
	res, err := s.db.Execute(ctx, "UPDATE workspaces SET archived_at = ?, updated_at = ? WHERE id = ? AND archived_at IS NULL", archivedAt, archivedAt, id)
	if err != nil {
		return fmt.Errorf("sqlite: gagal arsipkan workspace %q: %w", id, err)
	}
	if res.Changes == 0 {
		return workspace.ErrNotFound
	}
	return nil
}

// CountDueByWorkspace menghitung jumlah task aktif yang overdue/jatuh tempo <= todayISO per workspace.
func (s *WorkspaceStore) CountDueByWorkspace(ctx context.Context, todayISO string) (map[string]int, error) {
	const q = `SELECT t.workspace_id, COUNT(*)
		FROM tasks t
		INNER JOIN workspaces w ON w.id = t.workspace_id AND w.archived_at IS NULL
		WHERE t.deleted_at IS NULL AND t.is_completed = 0 AND t.due_date IS NOT NULL AND t.due_date <= ?
		GROUP BY t.workspace_id`
	rows, err := s.db.Query(ctx, q, todayISO)
	if err != nil {
		return nil, fmt.Errorf("sqlite: gagal hitung badge due workspace: %w", err)
	}
	out := make(map[string]int, len(rows.Values))
	for _, r := range rows.Values {
		wsID, _ := r[0].(string)
		cnt, _ := r[1].(int64)
		out[wsID] = int(cnt)
	}
	return out, nil
}

// CountImpact menghitung jumlah List dan Task aktif pada suatu workspace.
func (s *WorkspaceStore) CountImpact(ctx context.Context, id string) (workspace.ImpactStats, error) {
	listRows, err := s.db.Query(ctx, "SELECT COUNT(*) FROM lists WHERE workspace_id = ? AND archived_at IS NULL", id)
	if err != nil {
		return workspace.ImpactStats{}, fmt.Errorf("sqlite: gagal hitung impact list: %w", err)
	}
	taskRows, err := s.db.Query(ctx, "SELECT COUNT(*) FROM tasks WHERE workspace_id = ? AND deleted_at IS NULL AND is_completed = 0", id)
	if err != nil {
		return workspace.ImpactStats{}, fmt.Errorf("sqlite: gagal hitung impact task: %w", err)
	}
	var stats workspace.ImpactStats
	if len(listRows.Values) > 0 {
		if n, ok := listRows.Values[0][0].(int64); ok {
			stats.ListCount = int(n)
		}
	}
	if len(taskRows.Values) > 0 {
		if n, ok := taskRows.Values[0][0].(int64); ok {
			stats.TaskCount = int(n)
		}
	}
	return stats, nil
}

func scanWorkspaceRow(r []any) workspace.Workspace {
	var archived *string
	if r[6] != nil {
		s, _ := r[6].(string)
		archived = &s
	}
	isDef, _ := r[4].(int64)
	return workspace.Workspace{
		ID:         asString(r[0]),
		Name:       asString(r[1]),
		Icon:       asString(r[2]),
		Color:      asString(r[3]),
		IsDefault:  isDef == 1,
		Rank:       asString(r[5]),
		ArchivedAt: archived,
		CreatedAt:  asString(r[7]),
		UpdatedAt:  asString(r[8]),
	}
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}
