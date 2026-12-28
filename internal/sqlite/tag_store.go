package sqlite

import (
	"context"
	"fmt"

	"dokeenly-app/internal/tag"
)

// TagStore adalah implementasi SQLite konkret untuk internal/tag.Repository.
type TagStore struct {
	db *DB
}

// NewTagStore membuat TagStore baru.
func NewTagStore(db *DB) *TagStore {
	return &TagStore{db: db}
}

// ListByWorkspace mengembalikan seluruh tag di workspaceID beserta jumlah task aktif.
func (s *TagStore) ListByWorkspace(ctx context.Context, workspaceID string) ([]tag.TagWithCount, error) {
	const q = `SELECT tg.id, tg.workspace_id, tg.name, tg.normalized_name, tg.color, tg.rank, tg.created_at, tg.updated_at,
		       COALESCE((
		           SELECT COUNT(DISTINCT tt.task_id)
		           FROM task_tags tt
		           INNER JOIN tasks t ON t.id = tt.task_id
		           WHERE tt.tag_id = tg.id
		             AND t.workspace_id = tg.workspace_id
		             AND t.deleted_at IS NULL
		             AND t.is_completed = 0
		       ), 0) AS active_count
		FROM tags tg
		WHERE tg.workspace_id = ?
		ORDER BY tg.rank ASC, tg.created_at ASC`
	rows, err := s.db.Query(ctx, q, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: gagal list tags workspace %q: %w", workspaceID, err)
	}
	out := make([]tag.TagWithCount, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, tag.TagWithCount{
			Tag:             scanTagRow(r),
			ActiveTaskCount: asInt(r[8]),
		})
	}
	return out, nil
}

// GetByID mengambil 1 tag pada workspaceID.
func (s *TagStore) GetByID(ctx context.Context, workspaceID, tagID string) (tag.Tag, error) {
	const q = `SELECT id, workspace_id, name, normalized_name, color, rank, created_at, updated_at
		FROM tags WHERE id = ? AND workspace_id = ? LIMIT 1`
	rows, err := s.db.Query(ctx, q, tagID, workspaceID)
	if err != nil {
		return tag.Tag{}, fmt.Errorf("sqlite: gagal ambil tag %q: %w", tagID, err)
	}
	if len(rows.Values) == 0 {
		return tag.Tag{}, tag.ErrNotFound
	}
	return scanTagRow(rows.Values[0]), nil
}

// GetByNormalizedName mencari tag berdasarkan normalized_name dalam satu workspace.
func (s *TagStore) GetByNormalizedName(ctx context.Context, workspaceID, normalizedName string) (tag.Tag, bool, error) {
	const q = `SELECT id, workspace_id, name, normalized_name, color, rank, created_at, updated_at
		FROM tags WHERE workspace_id = ? AND normalized_name = ? LIMIT 1`
	rows, err := s.db.Query(ctx, q, workspaceID, normalizedName)
	if err != nil {
		return tag.Tag{}, false, fmt.Errorf("sqlite: gagal cari tag %q: %w", normalizedName, err)
	}
	if len(rows.Values) == 0 {
		return tag.Tag{}, false, nil
	}
	return scanTagRow(rows.Values[0]), true, nil
}

// Create menambahkan tag baru ke workspace.
func (s *TagStore) Create(ctx context.Context, t tag.Tag) error {
	const q = `INSERT INTO tags (id, workspace_id, name, normalized_name, color, rank, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	if _, err := s.db.Execute(ctx, q,
		t.ID, t.WorkspaceID, t.Name, t.NormalizedName, t.Color, t.Rank, t.CreatedAt, t.UpdatedAt,
	); err != nil {
		return fmt.Errorf("sqlite: gagal buat tag %q: %w", t.Name, err)
	}
	return nil
}

// Update memperbarui nama dan warna tag.
func (s *TagStore) Update(ctx context.Context, t tag.Tag) error {
	const q = `UPDATE tags
		SET name = ?, normalized_name = ?, color = ?, updated_at = ?
		WHERE id = ? AND workspace_id = ?`
	res, err := s.db.Execute(ctx, q, t.Name, t.NormalizedName, t.Color, t.UpdatedAt, t.ID, t.WorkspaceID)
	if err != nil {
		return fmt.Errorf("sqlite: gagal update tag %q: %w", t.ID, err)
	}
	if res.Changes == 0 {
		return tag.ErrNotFound
	}
	return nil
}

// Delete menghapus tag (relasi di task_tags ikut terhapus via ON DELETE CASCADE).
func (s *TagStore) Delete(ctx context.Context, workspaceID, tagID string) error {
	res, err := s.db.Execute(ctx, "DELETE FROM tags WHERE id = ? AND workspace_id = ?", tagID, workspaceID)
	if err != nil {
		return fmt.Errorf("sqlite: gagal hapus tag %q: %w", tagID, err)
	}
	if res.Changes == 0 {
		return tag.ErrNotFound
	}
	return nil
}

func scanTagRow(r []any) tag.Tag {
	return tag.Tag{
		ID:             asString(r[0]),
		WorkspaceID:    asString(r[1]),
		Name:           asString(r[2]),
		NormalizedName: asString(r[3]),
		Color:          asString(r[4]),
		Rank:           asString(r[5]),
		CreatedAt:      asString(r[6]),
		UpdatedAt:      asString(r[7]),
	}
}
