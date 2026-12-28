package sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"dokeenly-app/internal/tag"
	"dokeenly-app/internal/task"
)

func TestPhase3MigrationTriggersAndIntegrity(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "phase3.db")

	db, err := OpenAndMigrate(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenAndMigrate gagal: %v", err)
	}
	defer db.Close()

	// Idempotent saat dibuka ulang (AC-003).
	_ = db.Close()
	db, err = OpenAndMigrate(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenAndMigrate kedua gagal: %v", err)
	}
	defer db.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	rank := newRank(t)
	ws1, ws2 := newID(t), newID(t)
	l1, l2 := newID(t), newID(t)
	sec2 := newID(t)
	t1 := newID(t)
	tg2 := newID(t)

	seed := []Statement{
		{SQL: "INSERT INTO workspaces (id, name, rank, created_at, updated_at) VALUES (?, 'Kuliah', ?, ?, ?)", Args: []any{ws1, rank, now, now}},
		{SQL: "INSERT INTO workspaces (id, name, rank, created_at, updated_at) VALUES (?, 'Bekerja', ?, ?, ?)", Args: []any{ws2, rank, now, now}},
		{SQL: "INSERT INTO lists (id, workspace_id, name, is_inbox, rank, created_at, updated_at) VALUES (?, ?, 'Inbox', 1, ?, ?, ?)", Args: []any{l1, ws1, rank, now, now}},
		{SQL: "INSERT INTO lists (id, workspace_id, name, is_inbox, rank, created_at, updated_at) VALUES (?, ?, 'Inbox', 1, ?, ?, ?)", Args: []any{l2, ws2, rank, now, now}},
		{SQL: "INSERT INTO sections (id, list_id, name, rank, created_at, updated_at) VALUES (?, ?, 'Col 2', ?, ?, ?)", Args: []any{sec2, l2, rank, now, now}},
		{SQL: "INSERT INTO tasks (id, workspace_id, list_id, title, rank, created_at, updated_at) VALUES (?, ?, ?, 'Skripsi', ?, ?, ?)", Args: []any{t1, ws1, l1, rank, now, now}},
		{SQL: "INSERT INTO tags (id, workspace_id, name, normalized_name, rank, created_at, updated_at) VALUES (?, ?, 'Urgent', 'urgent', ?, ?, ?)", Args: []any{tg2, ws2, rank, now, now}},
	}
	if _, err := db.Transaction(ctx, seed); err != nil {
		t.Fatalf("seed gagal: %v", err)
	}

	// AC-001: task ws1 + tag ws2 wajib ditolak trigger.
	if _, err := db.Execute(ctx, "INSERT INTO task_tags (task_id, tag_id, created_at) VALUES (?, ?, ?)", t1, tg2, now); err == nil {
		t.Fatalf("expected trigger error untuk task_tags lintas workspace")
	}

	// AC-002: task ws1 + list ws2 wajib ditolak trigger.
	if _, err := db.Execute(ctx,
		"INSERT INTO tasks (id, workspace_id, list_id, title, rank, created_at, updated_at) VALUES (?, ?, ?, 'Leak', ?, ?, ?)",
		newID(t), ws1, l2, rank, now, now,
	); err == nil {
		t.Fatalf("expected trigger error untuk tasks.workspace_id != lists.workspace_id")
	}

	// section milik l2 dimasukkan ke task milik l1 wajib ditolak trigger.
	if _, err := db.Execute(ctx,
		"INSERT INTO tasks (id, workspace_id, list_id, section_id, title, rank, created_at, updated_at) VALUES (?, ?, ?, ?, 'BadSec', ?, ?, ?)",
		newID(t), ws1, l1, sec2, rank, now, now,
	); err == nil {
		t.Fatalf("expected trigger error untuk tasks.section_id lintas list")
	}
}

func TestPhase3MultiTagANDORTrashAndWildcardSearch(t *testing.T) {
	ctx := context.Background()
	db, err := OpenAndMigrate(ctx, ":memory:")
	if err != nil {
		t.Fatalf("OpenAndMigrate gagal: %v", err)
	}
	defer db.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	rank := newRank(t)
	wsID, listID, secID := newID(t), newID(t), newID(t)
	for _, st := range []Statement{
		{SQL: "INSERT INTO workspaces (id, name, rank, created_at, updated_at) VALUES (?, 'Kuliah', ?, ?, ?)", Args: []any{wsID, rank, now, now}},
		{SQL: "INSERT INTO lists (id, workspace_id, name, is_inbox, rank, created_at, updated_at) VALUES (?, ?, 'Inbox', 1, ?, ?, ?)", Args: []any{listID, wsID, rank, now, now}},
		{SQL: "INSERT INTO sections (id, list_id, name, rank, created_at, updated_at) VALUES (?, ?, 'Sedang', ?, ?, ?)", Args: []any{secID, listID, rank, now, now}},
	} {
		if _, err := db.Execute(ctx, st.SQL, st.Args...); err != nil {
			t.Fatalf("seed gagal: %v", err)
		}
	}

	tagSvc := tag.NewService(NewTagStore(db))
	taskSvc := task.NewService(NewTaskStore(db))

	tgUTS, err := tagSvc.Create(ctx, wsID, "uts", "#DC2626")
	if err != nil {
		t.Fatalf("buat tag uts gagal: %v", err)
	}
	tgPrio, err := tagSvc.Create(ctx, wsID, "prioritas", "#2563EB")
	if err != nil {
		t.Fatalf("buat tag prioritas gagal: %v", err)
	}

	tA, _ := taskSvc.Create(ctx, task.CreateInput{WorkspaceID: wsID, ListID: listID, SectionID: &secID, Title: "Task A", TagIDs: []string{tgUTS.ID}})
	tB, _ := taskSvc.Create(ctx, task.CreateInput{WorkspaceID: wsID, ListID: listID, Title: "Task B 100%_real", TagIDs: []string{tgUTS.ID, tgPrio.ID}})
	tC, _ := taskSvc.Create(ctx, task.CreateInput{WorkspaceID: wsID, ListID: listID, Title: "Task C", TagIDs: []string{tgPrio.ID}})

	// AC-006: AND hanya mengembalikan Task B.
	andItems, err := taskSvc.ListItems(ctx, task.ListQuery{
		WorkspaceID:   wsID,
		TagIDs:        []string{tgUTS.ID, tgPrio.ID},
		TagFilterMode: task.FilterAND,
	})
	if err != nil || len(andItems) != 1 || andItems[0].ID != tB.ID {
		t.Fatalf("filter AND harus mengembalikan [Task B], got=%v err=%v", andItems, err)
	}

	// AC-006: OR mengembalikan Task A, B, C.
	orItems, err := taskSvc.ListItems(ctx, task.ListQuery{
		WorkspaceID:   wsID,
		TagIDs:        []string{tgUTS.ID, tgPrio.ID},
		TagFilterMode: task.FilterOR,
	})
	if err != nil || len(orItems) != 3 {
		t.Fatalf("filter OR harus mengembalikan 3 task, got=%d err=%v", len(orItems), err)
	}

	// AC-011: Wildcard literal '%' dan '_' tidak bertindak sebagai wildcard SQL.
	escItems, err := taskSvc.ListItems(ctx, task.ListQuery{
		WorkspaceID: wsID,
		SearchQuery: "100%_",
	})
	if err != nil || len(escItems) != 1 || escItems[0].ID != tB.ID {
		t.Fatalf("wildcard escape search gagal, got=%d err=%v", len(escItems), err)
	}

	// AC-010: Soft delete -> Trash -> Restore mempertahankan section_id & tags.
	if err := taskSvc.SoftDelete(ctx, wsID, tA.ID); err != nil {
		t.Fatalf("SoftDelete gagal: %v", err)
	}
	trash, _ := taskSvc.ListTrash(ctx, wsID)
	if len(trash) != 1 || trash[0].ID != tA.ID {
		t.Fatalf("Trash harus memuat Task A, got=%v", trash)
	}
	if err := taskSvc.Restore(ctx, wsID, tA.ID); err != nil {
		t.Fatalf("Restore gagal: %v", err)
	}
	restored, err := taskSvc.GetByID(ctx, wsID, tA.ID)
	if err != nil || restored.DeletedAt != nil || restored.SectionID == nil || *restored.SectionID != secID || len(restored.Tags) != 1 {
		t.Fatalf("Restore harus mempertahankan section_id dan tags: %+v err=%v", restored, err)
	}

	// AC-007: Hapus tag tidak menghapus task.
	if err := tagSvc.Delete(ctx, wsID, tgPrio.ID); err != nil {
		t.Fatalf("Delete tag gagal: %v", err)
	}
	stillThere, err := taskSvc.GetByID(ctx, wsID, tC.ID)
	if err != nil || stillThere.ID != tC.ID || len(stillThere.Tags) != 0 {
		t.Fatalf("Task C harus tetap ada tanpa tag: %+v err=%v", stillThere, err)
	}
}

func TestPhase3Benchmark2000TasksMultiTagAndSearch(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "bench_phase3.db")
	db, err := OpenAndMigrate(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenAndMigrate gagal: %v", err)
	}
	defer db.Close()

	now := time.Now().UTC().Format(time.RFC3339)
	rank := newRank(t)
	wsID, listID := newID(t), newID(t)
	tag1, tag2 := newID(t), newID(t)

	for _, st := range []Statement{
		{SQL: "INSERT INTO workspaces (id, name, rank, created_at, updated_at) VALUES (?, 'Kerja', ?, ?, ?)", Args: []any{wsID, rank, now, now}},
		{SQL: "INSERT INTO lists (id, workspace_id, name, is_inbox, rank, created_at, updated_at) VALUES (?, ?, 'Inbox', 1, ?, ?, ?)", Args: []any{listID, wsID, rank, now, now}},
		{SQL: "INSERT INTO tags (id, workspace_id, name, normalized_name, rank, created_at, updated_at) VALUES (?, ?, 'urgent', 'urgent', ?, ?, ?)", Args: []any{tag1, wsID, rank, now, now}},
		{SQL: "INSERT INTO tags (id, workspace_id, name, normalized_name, rank, created_at, updated_at) VALUES (?, ?, 'fokus', 'fokus', ?, ?, ?)", Args: []any{tag2, wsID, rank, now, now}},
	} {
		if _, err := db.Execute(ctx, st.SQL, st.Args...); err != nil {
			t.Fatalf("seed gagal: %v", err)
		}
	}

	stmts := make([]Statement, 0, 3500)
	for i := 0; i < 2000; i++ {
		tid := newID(t)
		title := fmt.Sprintf("Tugas #%d umum", i)
		if i%10 == 0 {
			title = fmt.Sprintf("Laporan khusus #%d", i)
		}
		stmts = append(stmts, Statement{
			SQL:  "INSERT INTO tasks (id, workspace_id, list_id, title, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
			Args: []any{tid, wsID, listID, title, rank, now, now},
		})
		if i%3 == 0 {
			stmts = append(stmts, Statement{SQL: "INSERT INTO task_tags (task_id, tag_id, created_at) VALUES (?, ?, ?)", Args: []any{tid, tag1, now}})
		}
		if i%5 == 0 {
			stmts = append(stmts, Statement{SQL: "INSERT INTO task_tags (task_id, tag_id, created_at) VALUES (?, ?, ?)", Args: []any{tid, tag2, now}})
		}
	}
	if _, err := db.Transaction(ctx, stmts); err != nil {
		t.Fatalf("seed 2000 tasks gagal: %v", err)
	}

	svc := task.NewService(NewTaskStore(db))
	const runs = 20
	durations := make([]time.Duration, 0, runs)
	for i := 0; i < runs; i++ {
		start := time.Now()
		if _, err := svc.ListItems(ctx, task.ListQuery{
			WorkspaceID:   wsID,
			TagIDs:        []string{tag1, tag2},
			TagFilterMode: task.FilterAND,
		}); err != nil {
			t.Fatalf("filter AND gagal: %v", err)
		}
		if _, err := svc.ListItems(ctx, task.ListQuery{
			WorkspaceID: wsID,
			SearchQuery: "khusus",
		}); err != nil {
			t.Fatalf("search gagal: %v", err)
		}
		durations = append(durations, time.Since(start))
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	p95 := durations[(len(durations)*95)/100-1]
	t.Logf("2.000 tasks multi-tag AND + keyword search p95 = %v", p95)
	if p95 > 150*time.Millisecond {
		t.Fatalf("p95 melebihi 150 ms: %v", p95)
	}
}
