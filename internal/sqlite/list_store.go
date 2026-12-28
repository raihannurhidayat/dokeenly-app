package sqlite

import (
	"context"
	"fmt"

	"dokeenly-app/internal/list"
)

// ListStore adalah implementasi SQLite konkret untuk internal/list.Repository.
type ListStore struct {
	db *DB
}

// NewListStore membuat ListStore baru.
func NewListStore(db *DB) *ListStore {
	return &ListStore{db: db}
}

// ListActiveByWorkspace mengembalikan seluruh List aktif milik workspaceID beserta counter task aktif.
func (s *ListStore) ListActiveByWorkspace(ctx context.Context, workspaceID string) ([]list.ListWithCount, error) {
	const q = `SELECT l.id, l.workspace_id, l.name, l.icon, l.color, l.is_inbox, l.default_view, l.rank, l.archived_at, l.created_at, l.updated_at,
		       COALESCE((
		           SELECT COUNT(*)
		           FROM tasks t
		           WHERE t.workspace_id = l.workspace_id
		             AND t.list_id = l.id
		             AND t.deleted_at IS NULL
		             AND t.is_completed = 0
		       ), 0) AS active_count
		FROM lists l
		WHERE l.workspace_id = ? AND l.archived_at IS NULL
		ORDER BY l.rank ASC, l.created_at ASC`
	rows, err := s.db.Query(ctx, q, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: gagal list lists workspace %q: %w", workspaceID, err)
	}
	out := make([]list.ListWithCount, 0, len(rows.Values))
	for _, r := range rows.Values {
		l := scanListRow(r)
		cnt, _ := r[11].(int64)
		out = append(out, list.ListWithCount{
			List:            l,
			ActiveTaskCount: int(cnt),
		})
	}
	return out, nil
}

// GetByID mengambil 1 List yang terisolasi pada workspaceID.
func (s *ListStore) GetByID(ctx context.Context, workspaceID, listID string) (list.List, error) {
	const q = `SELECT id, workspace_id, name, icon, color, is_inbox, default_view, rank, archived_at, created_at, updated_at
		FROM lists
		WHERE id = ? AND workspace_id = ? AND archived_at IS NULL
		LIMIT 1`
	rows, err := s.db.Query(ctx, q, listID, workspaceID)
	if err != nil {
		return list.List{}, fmt.Errorf("sqlite: gagal ambil list %q: %w", listID, err)
	}
	if len(rows.Values) == 0 {
		return list.List{}, list.ErrNotFound
	}
	return scanListRow(rows.Values[0]), nil
}

// Create menyimpan List baru.
func (s *ListStore) Create(ctx context.Context, l list.List) error {
	isInbox := int64(0)
	if l.IsInbox {
		isInbox = 1
	}
	const q = `INSERT INTO lists (id, workspace_id, name, icon, color, is_inbox, default_view, rank, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	if _, err := s.db.Execute(ctx, q,
		l.ID, l.WorkspaceID, l.Name, l.Icon, l.Color, isInbox, string(l.DefaultView), l.Rank, l.CreatedAt, l.UpdatedAt,
	); err != nil {
		return fmt.Errorf("sqlite: gagal buat list: %w", err)
	}
	return nil
}

// Update memperbarui atribut List pada workspace terkait.
func (s *ListStore) Update(ctx context.Context, l list.List) error {
	const q = `UPDATE lists
		SET name = ?, icon = ?, color = ?, default_view = ?, updated_at = ?
		WHERE id = ? AND workspace_id = ? AND archived_at IS NULL`
	res, err := s.db.Execute(ctx, q, l.Name, l.Icon, l.Color, string(l.DefaultView), l.UpdatedAt, l.ID, l.WorkspaceID)
	if err != nil {
		return fmt.Errorf("sqlite: gagal update list %q: %w", l.ID, err)
	}
	if res.Changes == 0 {
		return list.ErrNotFound
	}
	return nil
}

// UpdateRank memperbarui tepat 1 baris rank List.
func (s *ListStore) UpdateRank(ctx context.Context, workspaceID, listID, rank, updatedAt string) error {
	const q = `UPDATE lists SET rank = ?, updated_at = ? WHERE id = ? AND workspace_id = ? AND archived_at IS NULL`
	res, err := s.db.Execute(ctx, q, rank, updatedAt, listID, workspaceID)
	if err != nil {
		return fmt.Errorf("sqlite: gagal update rank list %q: %w", listID, err)
	}
	if res.Changes == 0 {
		return list.ErrNotFound
	}
	return nil
}

// Delete menghapus List (hanya non-Inbox) pada workspace terkait.
func (s *ListStore) Delete(ctx context.Context, workspaceID, listID string) error {
	const q = `DELETE FROM lists WHERE id = ? AND workspace_id = ? AND is_inbox = 0`
	res, err := s.db.Execute(ctx, q, listID, workspaceID)
	if err != nil {
		return fmt.Errorf("sqlite: gagal hapus list %q: %w", listID, err)
	}
	if res.Changes == 0 {
		return list.ErrNotFound
	}
	return nil
}

// CountActiveTasksInList menghitung task aktif di dalam suatu List.
func (s *ListStore) CountActiveTasksInList(ctx context.Context, workspaceID, listID string) (int, error) {
	const q = `SELECT COUNT(*) FROM tasks WHERE workspace_id = ? AND list_id = ? AND deleted_at IS NULL AND is_completed = 0`
	rows, err := s.db.Query(ctx, q, workspaceID, listID)
	if err != nil {
		return 0, fmt.Errorf("sqlite: gagal hitung task list %q: %w", listID, err)
	}
	if len(rows.Values) == 0 {
		return 0, nil
	}
	cnt, _ := rows.Values[0][0].(int64)
	return int(cnt), nil
}

// GetSmartCounts menghitung jumlah task untuk Smart Lists per workspace serta Global Today.
func (s *ListStore) GetSmartCounts(ctx context.Context, workspaceID, todayISO string) (list.SmartCounts, error) {
	var counts list.SmartCounts

	inboxRows, err := s.db.Query(ctx, `SELECT COUNT(*)
		FROM tasks t
		INNER JOIN lists l ON l.id = t.list_id
		WHERE t.workspace_id = ? AND l.workspace_id = ? AND l.is_inbox = 1 AND t.deleted_at IS NULL AND t.is_completed = 0`,
		workspaceID, workspaceID)
	if err != nil {
		return counts, fmt.Errorf("sqlite: gagal hitung smart inbox: %w", err)
	}
	if len(inboxRows.Values) > 0 {
		counts.Inbox = asInt(inboxRows.Values[0][0])
	}

	todayRows, err := s.db.Query(ctx, `SELECT COUNT(*)
		FROM tasks
		WHERE workspace_id = ? AND deleted_at IS NULL AND is_completed = 0 AND due_date IS NOT NULL AND due_date <= ?`,
		workspaceID, todayISO)
	if err != nil {
		return counts, fmt.Errorf("sqlite: gagal hitung smart today: %w", err)
	}
	if len(todayRows.Values) > 0 {
		counts.Today = asInt(todayRows.Values[0][0])
	}

	compRows, err := s.db.Query(ctx, `SELECT COUNT(*)
		FROM tasks
		WHERE workspace_id = ? AND deleted_at IS NULL AND is_completed = 1`,
		workspaceID)
	if err != nil {
		return counts, fmt.Errorf("sqlite: gagal hitung smart completed: %w", err)
	}
	if len(compRows.Values) > 0 {
		counts.Completed = asInt(compRows.Values[0][0])
	}

	globalRows, err := s.db.Query(ctx, `SELECT COUNT(*)
		FROM tasks t
		INNER JOIN workspaces w ON w.id = t.workspace_id AND w.archived_at IS NULL
		WHERE t.deleted_at IS NULL AND t.is_completed = 0 AND t.due_date IS NOT NULL AND t.due_date <= ?`,
		todayISO)
	if err != nil {
		return counts, fmt.Errorf("sqlite: gagal hitung global today: %w", err)
	}
	if len(globalRows.Values) > 0 {
		counts.GlobalToday = asInt(globalRows.Values[0][0])
	}

	return counts, nil
}

// ListTasksForView mengembalikan proyeksi task read-only sesuai filter Smart List atau List.
func (s *ListStore) ListTasksForView(ctx context.Context, filter list.TaskViewFilter) ([]list.TaskSummary, error) {
	var (
		q    string
		args []any
	)

	switch filter.Smart {
	case list.SmartGlobalToday:
		q = `SELECT t.id, t.workspace_id, w.name, w.color, t.list_id, l.name, t.title, t.priority, t.due_date, t.is_completed
			FROM tasks t
			INNER JOIN workspaces w ON w.id = t.workspace_id AND w.archived_at IS NULL
			INNER JOIN lists l ON l.id = t.list_id AND l.archived_at IS NULL
			WHERE t.deleted_at IS NULL AND t.is_completed = 0 AND t.due_date IS NOT NULL AND t.due_date <= ?
			ORDER BY t.due_date ASC, t.rank ASC, t.created_at ASC`
		args = []any{filter.TodayISO}

	case list.SmartInbox:
		q = `SELECT t.id, t.workspace_id, w.name, w.color, t.list_id, l.name, t.title, t.priority, t.due_date, t.is_completed
			FROM tasks t
			INNER JOIN workspaces w ON w.id = t.workspace_id
			INNER JOIN lists l ON l.id = t.list_id
			WHERE t.workspace_id = ? AND l.workspace_id = ? AND l.is_inbox = 1 AND t.deleted_at IS NULL AND t.is_completed = 0
			ORDER BY t.rank ASC, t.created_at ASC`
		args = []any{filter.WorkspaceID, filter.WorkspaceID}

	case list.SmartToday:
		q = `SELECT t.id, t.workspace_id, w.name, w.color, t.list_id, l.name, t.title, t.priority, t.due_date, t.is_completed
			FROM tasks t
			INNER JOIN workspaces w ON w.id = t.workspace_id
			INNER JOIN lists l ON l.id = t.list_id
			WHERE t.workspace_id = ? AND t.deleted_at IS NULL AND t.is_completed = 0 AND t.due_date IS NOT NULL AND t.due_date <= ?
			ORDER BY t.due_date ASC, t.rank ASC, t.created_at ASC`
		args = []any{filter.WorkspaceID, filter.TodayISO}

	case list.SmartCompleted:
		q = `SELECT t.id, t.workspace_id, w.name, w.color, t.list_id, l.name, t.title, t.priority, t.due_date, t.is_completed
			FROM tasks t
			INNER JOIN workspaces w ON w.id = t.workspace_id
			INNER JOIN lists l ON l.id = t.list_id
			WHERE t.workspace_id = ? AND t.deleted_at IS NULL AND t.is_completed = 1
			ORDER BY t.completed_at DESC, t.updated_at DESC`
		args = []any{filter.WorkspaceID}

	default:
		q = `SELECT t.id, t.workspace_id, w.name, w.color, t.list_id, l.name, t.title, t.priority, t.due_date, t.is_completed
			FROM tasks t
			INNER JOIN workspaces w ON w.id = t.workspace_id
			INNER JOIN lists l ON l.id = t.list_id
			WHERE t.workspace_id = ? AND t.list_id = ? AND t.deleted_at IS NULL AND t.is_completed = 0
			ORDER BY t.rank ASC, t.created_at ASC`
		args = []any{filter.WorkspaceID, filter.ListID}
	}

	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: gagal query tasks untuk view: %w", err)
	}
	out := make([]list.TaskSummary, 0, len(rows.Values))
	for _, r := range rows.Values {
		var due *string
		if r[8] != nil {
			d := asString(r[8])
			due = &d
		}
		out = append(out, list.TaskSummary{
			ID:             asString(r[0]),
			WorkspaceID:    asString(r[1]),
			WorkspaceName:  asString(r[2]),
			WorkspaceColor: asString(r[3]),
			ListID:         asString(r[4]),
			ListName:       asString(r[5]),
			Title:          asString(r[6]),
			Priority:       asString(r[7]),
			DueDate:        due,
			IsCompleted:    asInt(r[9]) == 1,
		})
	}
	return out, nil
}

// ListTagsByWorkspace mengembalikan daftar tag read-only milik workspace aktif.
func (s *ListStore) ListTagsByWorkspace(ctx context.Context, workspaceID string) ([]list.TagSummary, error) {
	const q = `SELECT id, name, color FROM tags WHERE workspace_id = ? ORDER BY rank ASC, created_at ASC`
	rows, err := s.db.Query(ctx, q, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: gagal list tags workspace %q: %w", workspaceID, err)
	}
	out := make([]list.TagSummary, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, list.TagSummary{
			ID:    asString(r[0]),
			Name:  asString(r[1]),
			Color: asString(r[2]),
		})
	}
	return out, nil
}

func scanListRow(r []any) list.List {
	var archived *string
	if r[8] != nil {
		s := asString(r[8])
		archived = &s
	}
	return list.List{
		ID:          asString(r[0]),
		WorkspaceID: asString(r[1]),
		Name:        asString(r[2]),
		Icon:        asString(r[3]),
		Color:       asString(r[4]),
		IsInbox:     asInt(r[5]) == 1,
		DefaultView: list.ViewMode(asString(r[6])),
		Rank:        asString(r[7]),
		ArchivedAt:  archived,
		CreatedAt:   asString(r[9]),
		UpdatedAt:   asString(r[10]),
	}
}

func asInt(v any) int {
	n, _ := v.(int64)
	return int(n)
}
