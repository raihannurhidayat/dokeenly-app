package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dokeenly-app/internal/list"
	"dokeenly-app/internal/sqlite"
	"dokeenly-app/internal/task"

	"github.com/egoist/mygo/ui"
	"github.com/google/uuid"
	"roci.dev/fracdex"
)

func TestShellViewWide(t *testing.T) {
	a := newApp(nil)
	tt := ui.NewTester(a.view, 1200, 760)

	for _, want := range []string{"Inbox", "Hari Ini", "Selesai", "Hari Ini (Semua)", "DETAIL TASK"} {
		if !tt.HasText(want) {
			t.Errorf("teks %q harus tampil pada layout lebar, texts=%q", want, tt.Texts())
		}
	}

	before, after := "Gelap", "Terang"
	if !tt.HasText(before) {
		before, after = "Terang", "Gelap"
	}
	if err := tt.Click(before); err != nil {
		t.Fatalf("gagal klik toggle tema %q: %v", before, err)
	}
	if !tt.HasText(after) {
		t.Errorf("label tombol tema harus berubah ke %q setelah klik, texts=%q", after, tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read outside any binding: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects detected: %v", st)
	}
}

func TestShellViewNarrowHidesDetailPane(t *testing.T) {
	a := newApp(nil)
	tt := ui.NewTester(a.view, 900, 760)

	if !tt.HasText("Inbox") {
		t.Errorf("sidebar harus tetap tampil pada layout sempit, texts=%q", tt.Texts())
	}
	if tt.HasText("DETAIL TASK") {
		t.Errorf("DETAIL TASK tidak boleh tampil saat lebar < 1024 DIP, texts=%q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read outside any binding: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects detected: %v", st)
	}
}

func TestStartupNoLoginAndFastBoot(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "dokeenly.db")

	start := time.Now()
	db, err := sqlite.OpenAndMigrate(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenAndMigrate gagal: %v", err)
	}
	defer db.Close()

	a := newApp(db)
	tt := ui.NewTester(a.view, 1200, 760)
	elapsed := time.Since(start)

	if elapsed > time.Second {
		t.Errorf("cold start buka DB + render view awal memakan waktu %v (batas US-1.1: <= 1s)", elapsed)
	}

	forbiddenAuthLabels := []string{"login", "masuk", "password", "kata sandi"}
	for _, txt := range tt.Texts() {
		lower := strings.ToLower(txt)
		for _, kw := range forbiddenAuthLabels {
			if strings.Contains(lower, kw) {
				t.Errorf("view awal tidak boleh menampilkan prompt/label autentikasi (%q ditemukan pada %q)", kw, txt)
			}
		}
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read outside any binding: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects detected: %v", st)
	}
}

func TestPhase2EndToEndWorkspaceIsolationAndGlobalToday(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "e2e_phase2.db")

	db, err := sqlite.OpenAndMigrate(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenAndMigrate gagal: %v", err)
	}
	defer db.Close()

	a := newApp(db)
	if len(a.workspaces.Peek()) != 1 || a.workspaces.Peek()[0].Name != "Pribadi" {
		t.Fatalf("expected workspace default Pribadi, got %+v", a.workspaces.Peek())
	}

	kuliah, err := a.wsSvc.Create(ctx, struct {
		Name  string
		Icon  string
		Color string
	}{Name: "Kuliah", Icon: "K", Color: "#7C3AED"})
	if err != nil {
		t.Fatalf("gagal buat workspace Kuliah: %v", err)
	}
	kuliahList, err := a.listSvc.Create(ctx, list.CreateInput{
		WorkspaceID: kuliah.ID,
		Name:        "Skripsi",
		DefaultView: list.ViewKanban,
	})
	if err != nil {
		t.Fatalf("gagal buat list Skripsi: %v", err)
	}

	today := time.Now().Format("2006-01-02")
	now := time.Now().UTC().Format(time.RFC3339)
	rank, _ := fracdex.KeyBetween("", "")
	pribadiID := a.workspaces.Peek()[0].ID
	pribadiLists, _ := a.listSvc.ListByWorkspace(ctx, pribadiID)

	for _, seed := range []struct {
		wsID   string
		listID string
		title  string
	}{
		{kuliah.ID, kuliahList.ID, "Revisi Bab 3"},
		{pribadiID, pribadiLists[0].ID, "Bayar Listrik"},
	} {
		id, _ := uuid.NewV7()
		if _, err := db.Execute(ctx,
			"INSERT INTO tasks (id, workspace_id, list_id, title, due_date, rank, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			id.String(), seed.wsID, seed.listID, seed.title, today, rank, now, now,
		); err != nil {
			t.Fatalf("seed task gagal: %v", err)
		}
	}

	a.reloadWorkspaceData(ctx)
	tt := ui.NewTester(a.view, 1200, 760)

	if tt.HasText("Revisi Bab 3") {
		t.Errorf("task workspace Kuliah bocor ke workspace Pribadi")
	}

	if err := tt.Click("Hari Ini (Semua)"); err != nil {
		t.Fatalf("gagal klik Hari Ini (Semua): %v", err)
	}
	for _, want := range []string{"Revisi Bab 3", "Bayar Listrik", "Kuliah", "Pribadi"} {
		if !tt.HasText(want) {
			t.Errorf("global today harus menampilkan %q, texts=%q", want, tt.Texts())
		}
	}

	if err := tt.Click("«"); err != nil {
		t.Fatalf("gagal klik collapse sidebar: %v", err)
	}
	if !a.sidebarCollapsed.Peek() {
		t.Errorf("sidebarCollapsed harus true setelah klik «")
	}
	if persisted, _ := a.settings.GetSidebarCollapsed(ctx); !persisted {
		t.Errorf("sidebar_collapsed harus tersimpan ke app_settings")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read outside any binding: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects detected: %v", st)
	}
}

func TestPhase3EndToEndInlineAddTagFilterTrashAndSafeMarkdown(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "e2e_phase3.db")

	db, err := sqlite.OpenAndMigrate(ctx, dbPath)
	if err != nil {
		t.Fatalf("OpenAndMigrate gagal: %v", err)
	}
	defer db.Close()

	a := newApp(db)
	wsID := a.activeWSID.Peek()
	inboxID := a.defaultListID()

	// Uji AC-008: inline add dengan #tag.
	if err := a.handleQuickAdd("Kumpul makalah #uts #prioritas", inboxID, task.PriorityHigh, nil, nil); err != nil {
		t.Fatalf("handleQuickAdd gagal: %v", err)
	}
	if err := a.handleQuickAdd("Belanja mingguan #uts", inboxID, task.PriorityNone, nil, nil); err != nil {
		t.Fatalf("handleQuickAdd kedua gagal: %v", err)
	}

	tt := ui.NewTester(a.view, 1200, 760)
	if !tt.HasText("Kumpul makalah") || !tt.HasText("#uts") || !tt.HasText("#prioritas") {
		t.Fatalf("task & tag hasil inline add harus tampil, texts=%q", tt.Texts())
	}

	// Klik tag filter #uts dan #prioritas -> mode AND default menampilkan hanya "Kumpul makalah".
	tgs, _ := a.tagSvc.ListByWorkspace(ctx, wsID)
	if len(tgs) != 2 {
		t.Fatalf("expected 2 tags, got %d", len(tgs))
	}
	a.toggleTagFilter(tgs[0].ID)
	a.toggleTagFilter(tgs[1].ID)
	tt.Advance(0)
	if len(a.tasks.Peek()) != 1 || a.tasks.Peek()[0].Title != "Kumpul makalah" {
		t.Fatalf("filter AND harus menghasilkan hanya Kumpul makalah, got=%+v", a.tasks.Peek())
	}

	// Toggle ke OR -> kedua task tampil.
	if err := tt.Click("OR"); err != nil {
		t.Fatalf("gagal klik tombol OR: %v", err)
	}
	if len(a.tasks.Peek()) != 2 {
		t.Fatalf("filter OR harus menghasilkan 2 task, got=%d", len(a.tasks.Peek()))
	}

	// Uji soft delete -> Trash -> Restore.
	targetID := a.tasks.Peek()[0].ID
	if err := a.taskSvc.SoftDelete(ctx, wsID, targetID); err != nil {
		t.Fatalf("SoftDelete gagal: %v", err)
	}
	a.reloadWorkspaceData(ctx)
	if a.trashCount.Peek() != 1 {
		t.Fatalf("trashCount harus 1, got %d", a.trashCount.Peek())
	}
	if err := a.taskSvc.Restore(ctx, wsID, targetID); err != nil {
		t.Fatalf("Restore gagal: %v", err)
	}
	a.reloadWorkspaceData(ctx)
	if a.trashCount.Peek() != 0 {
		t.Fatalf("trashCount harus 0 setelah restore, got %d", a.trashCount.Peek())
	}

	// Uji kebijakan link Markdown aman (AC-013).
	var blocked []string
	opts := task.SafeMarkdownOptions(func(u string) { blocked = append(blocked, u) })
	if opts.OnLink("https://example.com") {
		t.Errorf("https harus diizinkan (return false)")
	}
	if opts.OnLink("http://example.com") {
		t.Errorf("http harus diizinkan (return false)")
	}
	if !opts.OnLink("javascript:alert(1)") || !opts.OnLink("file:///etc/passwd") {
		t.Errorf("skema berbahaya javascript:/file: wajib diblokir (return true)")
	}
	if len(blocked) != 2 {
		t.Errorf("expected 2 blocked callbacks, got %v", blocked)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read outside any binding: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects detected: %v", st)
	}
}
