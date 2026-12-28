package sqlite

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"roci.dev/fracdex"
)

func TestOpenAndMigrateIdempotent(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "dokeenly.db")

	db1, err := OpenAndMigrate(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenAndMigrate pertama gagal: %v", err)
	}
	defer db1.Close()

	// Verifikasi pragma wajib.
	fkRows, err := db1.Query(ctx, "PRAGMA foreign_keys")
	if err != nil || len(fkRows.Values) != 1 || fkRows.Values[0][0].(int64) != 1 {
		t.Fatalf("foreign_keys harus ON (1), got rows=%v err=%v", fkRows.Values, err)
	}
	jmRows, err := db1.Query(ctx, "PRAGMA journal_mode")
	if err != nil || len(jmRows.Values) != 1 || strings.ToLower(jmRows.Values[0][0].(string)) != "wal" {
		t.Fatalf("journal_mode harus wal, got rows=%v err=%v", jmRows.Values, err)
	}

	// Verifikasi seluruh 9 tabel PRD v1.1 terbentuk.
	expectedTables := []string{
		"workspaces",
		"lists",
		"sections",
		"tasks",
		"subtasks",
		"tags",
		"task_tags",
		"focus_sessions",
		"app_settings",
	}
	rows, err := db1.Query(ctx, "SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		t.Fatalf("gagal query sqlite_master: %v", err)
	}
	found := make(map[string]bool, len(rows.Values))
	for _, r := range rows.Values {
		found[r[0].(string)] = true
	}
	for _, tbl := range expectedTables {
		if !found[tbl] {
			t.Errorf("tabel wajib %q tidak ditemukan", tbl)
		}
	}
	if err := db1.Close(); err != nil {
		t.Fatalf("gagal menutup db1: %v", err)
	}

	// Run kedua harus idempotent (0 error, versi tidak duplikat).
	db2, err := OpenAndMigrate(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenAndMigrate kedua gagal: %v", err)
	}
	defer db2.Close()

	migRows, err := db2.Query(ctx, "SELECT COUNT(*) FROM schema_migrations WHERE version = '0001_initial_schema'")
	if err != nil {
		t.Fatalf("gagal hitung schema_migrations: %v", err)
	}
	if got := migRows.Values[0][0].(int64); got != 1 {
		t.Fatalf("schema_migrations 0001_initial_schema harus berjumlah 1, got %d", got)
	}
}

func TestTagUniquePerWorkspace(t *testing.T) {
	ctx := context.Background()
	db, err := OpenAndMigrate(ctx, ":memory:")
	if err != nil {
		t.Fatalf("OpenAndMigrate gagal: %v", err)
	}
	defer db.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	ws1, ws2 := newID(t), newID(t)
	rank := newRank(t)

	for _, ws := range []struct {
		id   string
		name string
	}{
		{ws1, "Kuliah"},
		{ws2, "Bekerja"},
	} {
		if _, err := db.Execute(ctx,
			"INSERT INTO workspaces (id, name, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
			ws.id, ws.name, rank, now, now,
		); err != nil {
			t.Fatalf("gagal insert workspace %s: %v", ws.name, err)
		}
	}

	normalize := func(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

	if _, err := db.Execute(ctx,
		"INSERT INTO tags (id, workspace_id, name, normalized_name, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		newID(t), ws1, "Urgent", normalize("Urgent"), rank, now, now,
	); err != nil {
		t.Fatalf("insert tag pertama gagal: %v", err)
	}

	// Duplikat case-insensitive pada workspace sama wajib ditolak.
	if _, err := db.Execute(ctx,
		"INSERT INTO tags (id, workspace_id, name, normalized_name, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		newID(t), ws1, "urgent", normalize(" urgent "), rank, now, now,
	); err == nil {
		t.Fatalf("expected UNIQUE constraint error untuk tag duplikat case-insensitive di workspace yang sama")
	}

	// Nama sama pada workspace berbeda wajib diizinkan.
	if _, err := db.Execute(ctx,
		"INSERT INTO tags (id, workspace_id, name, normalized_name, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		newID(t), ws2, "urgent", normalize("urgent"), rank, now, now,
	); err != nil {
		t.Fatalf("tag dengan nama sama di workspace berbeda harus diizinkan: %v", err)
	}
}

func TestDeleteSectionSetsTaskSectionNull(t *testing.T) {
	ctx := context.Background()
	db, err := OpenAndMigrate(ctx, ":memory:")
	if err != nil {
		t.Fatalf("OpenAndMigrate gagal: %v", err)
	}
	defer db.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	wsID, listID, secID, taskID := newID(t), newID(t), newID(t), newID(t)
	rank := newRank(t)

	statements := []Statement{
		{
			SQL:  "INSERT INTO workspaces (id, name, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
			Args: []any{wsID, "Pribadi", rank, now, now},
		},
		{
			SQL:  "INSERT INTO lists (id, workspace_id, name, is_inbox, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
			Args: []any{listID, wsID, "Inbox", 1, rank, now, now},
		},
		{
			SQL:  "INSERT INTO sections (id, list_id, name, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
			Args: []any{secID, listID, "Sedang Dikerjakan", rank, now, now},
		},
		{
			SQL:  "INSERT INTO tasks (id, workspace_id, list_id, section_id, title, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			Args: []any{taskID, wsID, listID, secID, "Baca PRD", rank, now, now},
		},
	}
	if _, err := db.Transaction(ctx, statements); err != nil {
		t.Fatalf("gagal seed relasi task/section: %v", err)
	}

	if _, err := db.Execute(ctx, "DELETE FROM sections WHERE id = ?", secID); err != nil {
		t.Fatalf("gagal hapus section: %v", err)
	}

	rows, err := db.Query(ctx, "SELECT id, section_id FROM tasks WHERE id = ?", taskID)
	if err != nil {
		t.Fatalf("gagal query task setelah hapus section: %v", err)
	}
	if len(rows.Values) != 1 {
		t.Fatalf("task tidak boleh ikut terhapus saat section dihapus, got %d baris", len(rows.Values))
	}
	if rows.Values[0][1] != nil {
		t.Fatalf("section_id harus NULL setelah section dihapus, got %#v", rows.Values[0][1])
	}
}

func TestCoreDependenciesFracdexAndUUIDv7(t *testing.T) {
	id := newID(t)
	if id == "" {
		t.Fatal("uuid.NewV7() mengembalikan string kosong")
	}
	k1 := newRank(t)
	k2, err := fracdex.KeyBetween(k1, "")
	if err != nil || k2 <= k1 {
		t.Fatalf("fracdex.KeyBetween(%q, \"\") = (%q, %v); diharapkan > %q", k1, k2, err, k1)
	}
}

func TestNoAuthTablesInMVPSchema(t *testing.T) {
	ctx := context.Background()
	db, err := OpenAndMigrate(ctx, ":memory:")
	if err != nil {
		t.Fatalf("OpenAndMigrate gagal: %v", err)
	}
	defer db.Close()

	rows, err := db.Query(ctx, "SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		t.Fatalf("gagal query sqlite_master: %v", err)
	}
	forbiddenTables := map[string]bool{
		"users":    true,
		"sessions": true,
		"accounts": true,
		"roles":    true,
	}
	for _, r := range rows.Values {
		name := strings.ToLower(r[0].(string))
		if forbiddenTables[name] {
			t.Errorf("tabel auth %q tidak boleh ada pada skema MVP", name)
		}
	}

	colRows, err := db.Query(ctx, "PRAGMA table_info(workspaces)")
	if err != nil {
		t.Fatalf("gagal query table_info(workspaces): %v", err)
	}
	for _, r := range colRows.Values {
		colName := strings.ToLower(r[1].(string))
		if colName == "owner_id" || colName == "password_hash" {
			t.Errorf("kolom %q tidak boleh ada pada tabel workspaces di MVP", colName)
		}
	}
}

func newID(t *testing.T) string {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid.NewV7 gagal: %v", err)
	}
	return id.String()
}

func newRank(t *testing.T) string {
	t.Helper()
	rank, err := fracdex.KeyBetween("", "")
	if err != nil || rank == "" {
		t.Fatalf("fracdex.KeyBetween(\"\", \"\") gagal: rank=%q err=%v", rank, err)
	}
	return rank
}
