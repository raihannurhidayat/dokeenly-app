package sqlite

import (
	"context"
	"fmt"
	"strings"

	"dokeenly-app/internal/task"
)

// TaskStore adalah implementasi SQLite konkret untuk internal/task.Repository.
type TaskStore struct {
	db *DB
}

// NewTaskStore membuat TaskStore baru.
func NewTaskStore(db *DB) *TaskStore {
	return &TaskStore{db: db}
}

// GetByID mengambil detail lengkap 1 task beserta tags dan jumlah subtask.
func (s *TaskStore) GetByID(ctx context.Context, workspaceID, taskID string) (task.TaskItem, error) {
	const q = `SELECT t.id, t.workspace_id, t.list_id, t.section_id, t.title, t.description_md,
		       t.priority, t.due_date, t.due_time, t.is_completed, t.completed_at, t.rank,
		       t.deleted_at, t.created_at, t.updated_at,
		       l.name, w.name, w.color,
		       COALESCE((SELECT COUNT(*) FROM subtasks st WHERE st.task_id = t.id AND st.is_completed = 1), 0),
		       COALESCE((SELECT COUNT(*) FROM subtasks st WHERE st.task_id = t.id), 0)
		FROM tasks t
		INNER JOIN lists l ON l.id = t.list_id
		INNER JOIN workspaces w ON w.id = t.workspace_id
		WHERE t.id = ? AND t.workspace_id = ?
		LIMIT 1`
	rows, err := s.db.Query(ctx, q, taskID, workspaceID)
	if err != nil {
		return task.TaskItem{}, fmt.Errorf("sqlite: gagal ambil task %q: %w", taskID, err)
	}
	if len(rows.Values) == 0 {
		return task.TaskItem{}, task.ErrNotFound
	}
	item := scanTaskItemRow(rows.Values[0])
	if err := s.hydrateTags(ctx, []task.TaskItem{item}); err != nil {
		return task.TaskItem{}, err
	}
	// hydrateTags mutates slice elements via pointer map; fetch tags explicitly for single value.
	tagMap, err := s.fetchTagsForTasks(ctx, []string{item.ID})
	if err != nil {
		return task.TaskItem{}, err
	}
	item.Tags = tagMap[item.ID]
	return item, nil
}

// ListItems menjalankan query terpadu untuk Smart Lists, List, Tag View (AND/OR), dan Keyword Search.
func (s *TaskStore) ListItems(ctx context.Context, q task.ListQuery) ([]task.TaskItem, error) {
	var (
		conds []string
		args  []any
	)

	conds = append(conds, "t.deleted_at IS NULL")

	// Isolasi workspace kecuali GlobalToday atau SearchAllWorkspaces.
	if q.Smart == task.SmartGlobalToday || (q.SearchQuery != "" && q.SearchAllWorkspaces) {
		conds = append(conds, "w.archived_at IS NULL", "l.archived_at IS NULL")
	} else {
		conds = append(conds, "t.workspace_id = ?")
		args = append(args, q.WorkspaceID)
	}

	// Filter Smart List / List (ketika tidak sedang dalam Tag View murni atau Search global).
	if len(q.TagIDs) == 0 && !(q.SearchQuery != "" && q.SearchAllWorkspaces) {
		switch q.Smart {
		case task.SmartInbox:
			conds = append(conds, "l.is_inbox = 1", "t.is_completed = 0")
		case task.SmartToday, task.SmartGlobalToday:
			conds = append(conds, "t.is_completed = 0", "t.due_date IS NOT NULL", "t.due_date <= ?")
			args = append(args, q.TodayISO)
		case task.SmartCompleted:
			conds = append(conds, "t.is_completed = 1")
		default:
			if q.ListID != "" {
				conds = append(conds, "t.list_id = ?", "t.is_completed = 0")
				args = append(args, q.ListID)
			} else {
				conds = append(conds, "t.is_completed = 0")
			}
		}
	}

	// Filter pencarian teks (escape wildcard SQLite LIKE).
	if q.SearchQuery != "" {
		pat := task.EscapeLikePattern(q.SearchQuery)
		conds = append(conds, "(t.title LIKE ? ESCAPE '\\' OR t.description_md LIKE ? ESCAPE '\\')")
		args = append(args, pat, pat)
	}

	// Filter multi-tag AND (relational division) atau OR (EXISTS).
	var sqlText string
	orderBy := "ORDER BY t.is_completed ASC, t.rank ASC, t.created_at ASC"
	if q.Smart == task.SmartCompleted && len(q.TagIDs) == 0 {
		orderBy = "ORDER BY t.completed_at DESC, t.updated_at DESC"
	} else if q.Smart == task.SmartToday || q.Smart == task.SmartGlobalToday {
		orderBy = "ORDER BY t.due_date ASC, t.rank ASC, t.created_at ASC"
	}

	if len(q.TagIDs) > 0 {
		placeholders := makePlaceholders(len(q.TagIDs))
		if q.TagFilterMode == task.FilterOR {
			tagArgs := make([]any, 0, len(q.TagIDs))
			for _, id := range q.TagIDs {
				tagArgs = append(tagArgs, id)
			}
			conds = append(conds, fmt.Sprintf(
				"EXISTS (SELECT 1 FROM task_tags tt WHERE tt.task_id = t.id AND tt.tag_id IN (%s))",
				placeholders,
			))
			args = append(args, tagArgs...)
			sqlText = fmt.Sprintf(`SELECT t.id, t.workspace_id, t.list_id, t.section_id, t.title, t.description_md,
				       t.priority, t.due_date, t.due_time, t.is_completed, t.completed_at, t.rank,
				       t.deleted_at, t.created_at, t.updated_at,
				       l.name, w.name, w.color,
				       COALESCE((SELECT COUNT(*) FROM subtasks st WHERE st.task_id = t.id AND st.is_completed = 1), 0),
				       COALESCE((SELECT COUNT(*) FROM subtasks st WHERE st.task_id = t.id), 0)
				FROM tasks t
				INNER JOIN lists l ON l.id = t.list_id
				INNER JOIN workspaces w ON w.id = t.workspace_id
				WHERE %s %s`, strings.Join(conds, " AND "), orderBy)
		} else {
			tagArgs := make([]any, 0, len(q.TagIDs)+1)
			for _, id := range q.TagIDs {
				tagArgs = append(tagArgs, id)
			}
			conds = append(conds, fmt.Sprintf("tt.tag_id IN (%s)", placeholders))
			args = append(args, tagArgs...)
			args = append(args, len(q.TagIDs))
			sqlText = fmt.Sprintf(`SELECT t.id, t.workspace_id, t.list_id, t.section_id, t.title, t.description_md,
				       t.priority, t.due_date, t.due_time, t.is_completed, t.completed_at, t.rank,
				       t.deleted_at, t.created_at, t.updated_at,
				       l.name, w.name, w.color,
				       COALESCE((SELECT COUNT(*) FROM subtasks st WHERE st.task_id = t.id AND st.is_completed = 1), 0),
				       COALESCE((SELECT COUNT(*) FROM subtasks st WHERE st.task_id = t.id), 0)
				FROM tasks t
				INNER JOIN lists l ON l.id = t.list_id
				INNER JOIN workspaces w ON w.id = t.workspace_id
				INNER JOIN task_tags tt ON tt.task_id = t.id
				WHERE %s
				GROUP BY t.id
				HAVING COUNT(DISTINCT tt.tag_id) = ?
				%s`, strings.Join(conds, " AND "), orderBy)
		}
	} else {
		sqlText = fmt.Sprintf(`SELECT t.id, t.workspace_id, t.list_id, t.section_id, t.title, t.description_md,
			       t.priority, t.due_date, t.due_time, t.is_completed, t.completed_at, t.rank,
			       t.deleted_at, t.created_at, t.updated_at,
			       l.name, w.name, w.color,
			       COALESCE((SELECT COUNT(*) FROM subtasks st WHERE st.task_id = t.id AND st.is_completed = 1), 0),
			       COALESCE((SELECT COUNT(*) FROM subtasks st WHERE st.task_id = t.id), 0)
			FROM tasks t
			INNER JOIN lists l ON l.id = t.list_id
			INNER JOIN workspaces w ON w.id = t.workspace_id
			WHERE %s %s`, strings.Join(conds, " AND "), orderBy)
	}

	return s.queryTaskItems(ctx, sqlText, args...)
}

// ListTrash mengembalikan seluruh task terhapus (soft delete) di workspaceID.
func (s *TaskStore) ListTrash(ctx context.Context, workspaceID string) ([]task.TaskItem, error) {
	const q = `SELECT t.id, t.workspace_id, t.list_id, t.section_id, t.title, t.description_md,
		       t.priority, t.due_date, t.due_time, t.is_completed, t.completed_at, t.rank,
		       t.deleted_at, t.created_at, t.updated_at,
		       l.name, w.name, w.color,
		       COALESCE((SELECT COUNT(*) FROM subtasks st WHERE st.task_id = t.id AND st.is_completed = 1), 0),
		       COALESCE((SELECT COUNT(*) FROM subtasks st WHERE st.task_id = t.id), 0)
		FROM tasks t
		INNER JOIN lists l ON l.id = t.list_id
		INNER JOIN workspaces w ON w.id = t.workspace_id
		WHERE t.workspace_id = ? AND t.deleted_at IS NOT NULL
		ORDER BY t.deleted_at DESC`
	return s.queryTaskItems(ctx, q, workspaceID)
}

// CountTrash menghitung jumlah task di Sampah workspaceID.
func (s *TaskStore) CountTrash(ctx context.Context, workspaceID string) (int, error) {
	rows, err := s.db.Query(ctx,
		"SELECT COUNT(*) FROM tasks WHERE workspace_id = ? AND deleted_at IS NOT NULL",
		workspaceID)
	if err != nil {
		return 0, fmt.Errorf("sqlite: gagal hitung sampah: %w", err)
	}
	if len(rows.Values) == 0 {
		return 0, nil
	}
	return asInt(rows.Values[0][0]), nil
}

// LastRankInList mengembalikan nilai rank terbesar di suatu List.
func (s *TaskStore) LastRankInList(ctx context.Context, workspaceID, listID string) (string, error) {
	rows, err := s.db.Query(ctx,
		"SELECT rank FROM tasks WHERE workspace_id = ? AND list_id = ? ORDER BY rank DESC LIMIT 1",
		workspaceID, listID)
	if err != nil {
		return "", fmt.Errorf("sqlite: gagal ambil last rank list %q: %w", listID, err)
	}
	if len(rows.Values) == 0 {
		return "", nil
	}
	return asString(rows.Values[0][0]), nil
}

// CreateWithTags membuat task beserta relasi task_tags dalam 1 transaksi atomik.
func (s *TaskStore) CreateWithTags(ctx context.Context, t task.Task, tagIDs []string) error {
	stmts := make([]Statement, 0, 1+len(tagIDs))
	stmts = append(stmts, Statement{
		SQL: `INSERT INTO tasks (id, workspace_id, list_id, section_id, title, description_md, priority, due_date, due_time, is_completed, completed_at, rank, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, NULL, ?, ?, ?)`,
		Args: []any{
			t.ID, t.WorkspaceID, t.ListID, nullableStr(t.SectionID), t.Title, t.DescriptionMD,
			string(t.Priority), nullableStr(t.DueDate), nullableStr(t.DueTime), t.Rank, t.CreatedAt, t.UpdatedAt,
		},
	})
	for _, tagID := range tagIDs {
		stmts = append(stmts, Statement{
			SQL:  "INSERT INTO task_tags (task_id, tag_id, created_at) VALUES (?, ?, ?)",
			Args: []any{t.ID, tagID, t.CreatedAt},
		})
	}
	if _, err := s.db.Transaction(ctx, stmts); err != nil {
		return fmt.Errorf("sqlite: gagal buat task: %w", err)
	}
	return nil
}

// UpdateWithTags memperbarui atribut task dan menyinkronkan relasi task_tags dalam 1 transaksi.
func (s *TaskStore) UpdateWithTags(ctx context.Context, t task.Task, tagIDs []string) error {
	return s.db.TransactionFunc(ctx, func(tx *Tx) error {
		res, err := tx.Execute(`UPDATE tasks
			SET list_id = ?, section_id = ?, title = ?, description_md = ?, priority = ?,
			    due_date = ?, due_time = ?, updated_at = ?
			WHERE id = ? AND workspace_id = ?`,
			t.ListID, nullableStr(t.SectionID), t.Title, t.DescriptionMD, string(t.Priority),
			nullableStr(t.DueDate), nullableStr(t.DueTime), t.UpdatedAt, t.ID, t.WorkspaceID,
		)
		if err != nil {
			return fmt.Errorf("update task gagal: %w", err)
		}
		if res.Changes == 0 {
			return task.ErrNotFound
		}
		if _, err := tx.Execute("DELETE FROM task_tags WHERE task_id = ?", t.ID); err != nil {
			return fmt.Errorf("reset task_tags gagal: %w", err)
		}
		for _, tagID := range tagIDs {
			if _, err := tx.Execute(
				"INSERT INTO task_tags (task_id, tag_id, created_at) VALUES (?, ?, ?)",
				t.ID, tagID, t.UpdatedAt,
			); err != nil {
				return fmt.Errorf("tautkan tag gagal: %w", err)
			}
		}
		return nil
	})
}

// SetCompleted memperbarui status selesai manual task.
func (s *TaskStore) SetCompleted(ctx context.Context, workspaceID, taskID string, completed bool, completedAt *string, updatedAt string) error {
	flag := int64(0)
	if completed {
		flag = 1
	}
	res, err := s.db.Execute(ctx,
		"UPDATE tasks SET is_completed = ?, completed_at = ?, updated_at = ? WHERE id = ? AND workspace_id = ?",
		flag, nullableStr(completedAt), updatedAt, taskID, workspaceID)
	if err != nil {
		return fmt.Errorf("sqlite: gagal ubah status selesai task: %w", err)
	}
	if res.Changes == 0 {
		return task.ErrNotFound
	}
	return nil
}

// SoftDelete menandai deleted_at tanpa menghapus relasi task.
func (s *TaskStore) SoftDelete(ctx context.Context, workspaceID, taskID, deletedAt, updatedAt string) error {
	res, err := s.db.Execute(ctx,
		"UPDATE tasks SET deleted_at = ?, updated_at = ? WHERE id = ? AND workspace_id = ?",
		deletedAt, updatedAt, taskID, workspaceID)
	if err != nil {
		return fmt.Errorf("sqlite: gagal soft delete task: %w", err)
	}
	if res.Changes == 0 {
		return task.ErrNotFound
	}
	return nil
}

// Restore mengembalikan task dari Sampah.
func (s *TaskStore) Restore(ctx context.Context, workspaceID, taskID, updatedAt string) error {
	res, err := s.db.Execute(ctx,
		"UPDATE tasks SET deleted_at = NULL, updated_at = ? WHERE id = ? AND workspace_id = ?",
		updatedAt, taskID, workspaceID)
	if err != nil {
		return fmt.Errorf("sqlite: gagal restore task: %w", err)
	}
	if res.Changes == 0 {
		return task.ErrNotFound
	}
	return nil
}

// DeletePermanent menghapus task secara permanen.
func (s *TaskStore) DeletePermanent(ctx context.Context, workspaceID, taskID string) error {
	res, err := s.db.Execute(ctx, "DELETE FROM tasks WHERE id = ? AND workspace_id = ?", taskID, workspaceID)
	if err != nil {
		return fmt.Errorf("sqlite: gagal hapus permanen task: %w", err)
	}
	if res.Changes == 0 {
		return task.ErrNotFound
	}
	return nil
}

// EmptyTrash menghapus permanen seluruh task yang ada di Sampah workspace.
func (s *TaskStore) EmptyTrash(ctx context.Context, workspaceID string) error {
	if _, err := s.db.Execute(ctx,
		"DELETE FROM tasks WHERE workspace_id = ? AND deleted_at IS NOT NULL",
		workspaceID); err != nil {
		return fmt.Errorf("sqlite: gagal kosongkan sampah: %w", err)
	}
	return nil
}

// ListSubtasks mengembalikan checklist 1 level untuk suatu task.
func (s *TaskStore) ListSubtasks(ctx context.Context, taskID string) ([]task.Subtask, error) {
	rows, err := s.db.Query(ctx,
		"SELECT id, task_id, title, is_completed, rank, created_at, updated_at FROM subtasks WHERE task_id = ? ORDER BY rank ASC, created_at ASC",
		taskID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: gagal list subtasks: %w", err)
	}
	out := make([]task.Subtask, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, task.Subtask{
			ID:          asString(r[0]),
			TaskID:      asString(r[1]),
			Title:       asString(r[2]),
			IsCompleted: asInt(r[3]) == 1,
			Rank:        asString(r[4]),
			CreatedAt:   asString(r[5]),
			UpdatedAt:   asString(r[6]),
		})
	}
	return out, nil
}

// CreateSubtask menambahkan item checklist baru.
func (s *TaskStore) CreateSubtask(ctx context.Context, st task.Subtask) error {
	flag := int64(0)
	if st.IsCompleted {
		flag = 1
	}
	if _, err := s.db.Execute(ctx,
		"INSERT INTO subtasks (id, task_id, title, is_completed, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		st.ID, st.TaskID, st.Title, flag, st.Rank, st.CreatedAt, st.UpdatedAt); err != nil {
		return fmt.Errorf("sqlite: gagal tambah subtask: %w", err)
	}
	return nil
}

// UpdateSubtask memperbarui judul atau status selesai subtask.
func (s *TaskStore) UpdateSubtask(ctx context.Context, st task.Subtask) error {
	flag := int64(0)
	if st.IsCompleted {
		flag = 1
	}
	res, err := s.db.Execute(ctx,
		"UPDATE subtasks SET title = ?, is_completed = ?, updated_at = ? WHERE id = ? AND task_id = ?",
		st.Title, flag, st.UpdatedAt, st.ID, st.TaskID)
	if err != nil {
		return fmt.Errorf("sqlite: gagal update subtask: %w", err)
	}
	if res.Changes == 0 {
		return task.ErrNotFound
	}
	return nil
}

// DeleteSubtask menghapus item subtask.
func (s *TaskStore) DeleteSubtask(ctx context.Context, taskID, subtaskID string) error {
	if _, err := s.db.Execute(ctx, "DELETE FROM subtasks WHERE id = ? AND task_id = ?", subtaskID, taskID); err != nil {
		return fmt.Errorf("sqlite: gagal hapus subtask: %w", err)
	}
	return nil
}

// UpdateSubtaskRank memperbarui urutan 1 baris subtask.
func (s *TaskStore) UpdateSubtaskRank(ctx context.Context, taskID, subtaskID, rank, updatedAt string) error {
	if _, err := s.db.Execute(ctx,
		"UPDATE subtasks SET rank = ?, updated_at = ? WHERE id = ? AND task_id = ?",
		rank, updatedAt, subtaskID, taskID); err != nil {
		return fmt.Errorf("sqlite: gagal reorder subtask: %w", err)
	}
	return nil
}

func (s *TaskStore) queryTaskItems(ctx context.Context, sqlText string, args ...any) ([]task.TaskItem, error) {
	rows, err := s.db.Query(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: gagal query tasks: %w", err)
	}
	items := make([]task.TaskItem, 0, len(rows.Values))
	ids := make([]string, 0, len(rows.Values))
	for _, r := range rows.Values {
		it := scanTaskItemRow(r)
		items = append(items, it)
		ids = append(ids, it.ID)
	}
	if len(ids) > 0 {
		tagMap, err := s.fetchTagsForTasks(ctx, ids)
		if err != nil {
			return nil, err
		}
		for i := range items {
			items[i].Tags = tagMap[items[i].ID]
		}
	}
	return items, nil
}

func (s *TaskStore) hydrateTags(_ context.Context, _ []task.TaskItem) error {
	return nil
}

func (s *TaskStore) fetchTagsForTasks(ctx context.Context, taskIDs []string) (map[string][]task.TagRef, error) {
	out := make(map[string][]task.TagRef, len(taskIDs))
	if len(taskIDs) == 0 {
		return out, nil
	}
	// Query dalam chunk <= 500 ID untuk aman terhadap batas parameter SQLite.
	const chunkSize = 500
	for start := 0; start < len(taskIDs); start += chunkSize {
		end := start + chunkSize
		if end > len(taskIDs) {
			end = len(taskIDs)
		}
		chunk := taskIDs[start:end]
		args := make([]any, len(chunk))
		for i, id := range chunk {
			args[i] = id
		}
		q := fmt.Sprintf(`SELECT tt.task_id, tg.id, tg.name, tg.color
			FROM task_tags tt
			INNER JOIN tags tg ON tg.id = tt.tag_id
			WHERE tt.task_id IN (%s)
			ORDER BY tg.rank ASC, tg.created_at ASC`, makePlaceholders(len(chunk)))
		rows, err := s.db.Query(ctx, q, args...)
		if err != nil {
			return nil, fmt.Errorf("sqlite: gagal load task_tags: %w", err)
		}
		for _, r := range rows.Values {
			tid := asString(r[0])
			out[tid] = append(out[tid], task.TagRef{
				ID:    asString(r[1]),
				Name:  asString(r[2]),
				Color: asString(r[3]),
			})
		}
	}
	return out, nil
}

func scanTaskItemRow(r []any) task.TaskItem {
	return task.TaskItem{
		Task: task.Task{
			ID:            asString(r[0]),
			WorkspaceID:   asString(r[1]),
			ListID:        asString(r[2]),
			SectionID:     asOptionalString(r[3]),
			Title:         asString(r[4]),
			DescriptionMD: asString(r[5]),
			Priority:      task.Priority(asString(r[6])),
			DueDate:       asOptionalString(r[7]),
			DueTime:       asOptionalString(r[8]),
			IsCompleted:   asInt(r[9]) == 1,
			CompletedAt:   asOptionalString(r[10]),
			Rank:          asString(r[11]),
			DeletedAt:     asOptionalString(r[12]),
			CreatedAt:     asString(r[13]),
			UpdatedAt:     asString(r[14]),
		},
		ListName:       asString(r[15]),
		WorkspaceName:  asString(r[16]),
		WorkspaceColor: asString(r[17]),
		SubtaskDone:    asInt(r[18]),
		SubtaskTotal:   asInt(r[19]),
	}
}

func asOptionalString(v any) *string {
	if v == nil {
		return nil
	}
	s := asString(v)
	return &s
}

func nullableStr(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func makePlaceholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
