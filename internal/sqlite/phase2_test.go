package sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestPhase2MigrationAndOneInboxPerWorkspace(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "phase2.db")

	db, err := OpenAndMigrate(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenAndMigrate gagal: %v", err)
	}
	defer db.Close()

	// Pastikan migrasi 0002 tercatat tepat 1 kali.
	migRows, err := db.Query(ctx, "SELECT COUNT(*) FROM schema_migrations WHERE version = '0002_phase2_indexes'")
	if err != nil || len(migRows.Values) != 1 || migRows.Values[0][0].(int64) != 1 {
		t.Fatalf("migrasi 0002_phase2_indexes harus tercatat 1 kali, got=%v err=%v", migRows.Values, err)
	}

	// Idempotent saat dibuka ulang.
	_ = db.Close()
	db2, err := OpenAndMigrate(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenAndMigrate kedua gagal: %v", err)
	}
	defer db2.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	ws1, ws2 := newID(t), newID(t)
	rank := newRank(t)

	for _, wsID := range []string{ws1, ws2} {
		if _, err := db2.Execute(ctx,
			"INSERT INTO workspaces (id, name, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
			wsID, "WS-"+wsID[:4], rank, now, now,
		); err != nil {
			t.Fatalf("gagal insert workspace: %v", err)
		}
	}

	// Inbox pertama pada ws1 berhasil.
	if _, err := db2.Execute(ctx,
		"INSERT INTO lists (id, workspace_id, name, is_inbox, rank, created_at, updated_at) VALUES (?, ?, 'Inbox', 1, ?, ?, ?)",
		newID(t), ws1, rank, now, now,
	); err != nil {
		t.Fatalf("insert inbox pertama ws1 gagal: %v", err)
	}

	// Inbox kedua pada ws1 wajib ditolak oleh idx_lists_one_inbox_per_ws.
	if _, err := db2.Execute(ctx,
		"INSERT INTO lists (id, workspace_id, name, is_inbox, rank, created_at, updated_at) VALUES (?, ?, 'Inbox 2', 1, ?, ?, ?)",
		newID(t), ws1, rank, now, now,
	); err == nil {
		t.Fatalf("expected UNIQUE index error untuk Inbox kedua pada workspace yang sama")
	}

	// Inbox pertama pada ws2 wajib berhasil.
	if _, err := db2.Execute(ctx,
		"INSERT INTO lists (id, workspace_id, name, is_inbox, rank, created_at, updated_at) VALUES (?, ?, 'Inbox', 1, ?, ?, ?)",
		newID(t), ws2, rank, now, now,
	); err != nil {
		t.Fatalf("insert inbox pada ws2 harus diizinkan: %v", err)
	}
}

func TestPhase2QueryPlanAnd2000TasksLatency(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "bench2k.db")

	db, err := OpenAndMigrate(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenAndMigrate gagal: %v", err)
	}
	defer db.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	today := time.Now().Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	rank := newRank(t)

	// Seed 3 workspace + masing-masing 1 Inbox + 1 List kustom.
	wsIDs := []string{newID(t), newID(t), newID(t)}
	listIDs := make([]string, 0, 6)
	for i, wsID := range wsIDs {
		if _, err := db.Execute(ctx,
			"INSERT INTO workspaces (id, name, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?)",
			wsID, fmt.Sprintf("WS-%d", i), rank, now, now,
		); err != nil {
			t.Fatalf("seed workspace gagal: %v", err)
		}
		inboxID, customID := newID(t), newID(t)
		listIDs = append(listIDs, inboxID, customID)
		if _, err := db.Execute(ctx,
			"INSERT INTO lists (id, workspace_id, name, is_inbox, rank, created_at, updated_at) VALUES (?, ?, 'Inbox', 1, ?, ?, ?)",
			inboxID, wsID, rank, now, now,
		); err != nil {
			t.Fatalf("seed inbox gagal: %v", err)
		}
		if _, err := db.Execute(ctx,
			"INSERT INTO lists (id, workspace_id, name, is_inbox, rank, created_at, updated_at) VALUES (?, ?, 'Kerja', 0, ?, ?, ?)",
			customID, wsID, rank, now, now,
		); err != nil {
			t.Fatalf("seed custom list gagal: %v", err)
		}
	}

	// Seed 2.000 tasks dalam transaksi batch.
	stmts := make([]Statement, 0, 2000)
	for i := 0; i < 2000; i++ {
		wsIdx := i % 3
		listID := listIDs[wsIdx*2+(i%2)]
		var due any
		if i%4 == 0 {
			due = yesterday
		} else if i%4 == 1 {
			due = today
		}
		isCompleted := int64(0)
		if i%5 == 0 {
			isCompleted = 1
		}
		stmts = append(stmts, Statement{
			SQL:  "INSERT INTO tasks (id, workspace_id, list_id, title, is_completed, due_date, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
			Args: []any{newID(t), wsIDs[wsIdx], listID, fmt.Sprintf("Task #%d", i), isCompleted, due, rank, now, now},
		})
	}
	if _, err := db.Transaction(ctx, stmts); err != nil {
		t.Fatalf("seed 2000 tasks gagal: %v", err)
	}

	// Verifikasi EXPLAIN QUERY PLAN memakai partial index idx_tasks_active_due_ws.
	planRows, err := db.Query(ctx,
		`EXPLAIN QUERY PLAN
		SELECT COUNT(*) FROM tasks
		WHERE workspace_id = ? AND deleted_at IS NULL AND is_completed = 0 AND due_date IS NOT NULL AND due_date <= ?`,
		wsIDs[0], today,
	)
	if err != nil {
		t.Fatalf("EXPLAIN QUERY PLAN gagal: %v", err)
	}
	var planText strings.Builder
	for _, r := range planRows.Values {
		for _, col := range r {
			planText.WriteString(fmt.Sprintf("%v ", col))
		}
	}
	planStr := planText.String()
	if strings.Contains(planStr, "SCAN tasks") || (!strings.Contains(planStr, "idx_tasks_active_due_ws") && !strings.Contains(planStr, "idx_tasks_ws_due")) {
		t.Fatalf("query planner tidak memakai index tasks yang diharapkan: %s", planStr)
	}

	// Ukur p95 perpindahan workspace (CountDueByWorkspace + ListActiveByWorkspace + GetSmartCounts).
	wsStore := NewWorkspaceStore(db)
	listStore := NewListStore(db)

	const runs = 25
	durations := make([]time.Duration, 0, runs)
	for i := 0; i < runs; i++ {
		targetWS := wsIDs[i%len(wsIDs)]
		start := time.Now()
		if _, err := wsStore.CountDueByWorkspace(ctx, today); err != nil {
			t.Fatalf("CountDueByWorkspace gagal: %v", err)
		}
		if _, err := listStore.ListActiveByWorkspace(ctx, targetWS); err != nil {
			t.Fatalf("ListActiveByWorkspace gagal: %v", err)
		}
		if _, err := listStore.GetSmartCounts(ctx, targetWS, today); err != nil {
			t.Fatalf("GetSmartCounts gagal: %v", err)
		}
		durations = append(durations, time.Since(start))
	}

	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	p95 := durations[(len(durations)*95)/100-1]
	t.Logf("2.000 tasks switch workspace p95 = %v", p95)
	if p95 > 150*time.Millisecond {
		t.Fatalf("p95 perpindahan workspace melebihi 150 ms: %v", p95)
	}
}
