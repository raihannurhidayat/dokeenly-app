package sqlite

import (
	"context"
	"fmt"
)

// SettingsStore adalah implementasi SQLite konkret untuk internal/settings.Repository.
type SettingsStore struct {
	db *DB
}

// NewSettingsStore membuat SettingsStore baru.
func NewSettingsStore(db *DB) *SettingsStore {
	return &SettingsStore{db: db}
}

// Get membaca nilai JSON dari app_settings berdasarkan key.
func (s *SettingsStore) Get(ctx context.Context, key string) (string, bool, error) {
	rows, err := s.db.Query(ctx, "SELECT value_json FROM app_settings WHERE key = ? LIMIT 1", key)
	if err != nil {
		return "", false, fmt.Errorf("sqlite: gagal baca setting %q: %w", key, err)
	}
	if len(rows.Values) == 0 {
		return "", false, nil
	}
	val, _ := rows.Values[0][0].(string)
	return val, true, nil
}

// Set menyimpan atau memperbarui nilai JSON di app_settings.
func (s *SettingsStore) Set(ctx context.Context, key, valueJSON, updatedAt string) error {
	const q = `INSERT INTO app_settings (key, value_json, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET
			value_json = excluded.value_json,
			updated_at = excluded.updated_at`
	if _, err := s.db.Execute(ctx, q, key, valueJSON, updatedAt); err != nil {
		return fmt.Errorf("sqlite: gagal simpan setting %q: %w", key, err)
	}
	return nil
}
