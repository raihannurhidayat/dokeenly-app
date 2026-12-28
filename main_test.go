package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dokeenly-app/internal/list"
	"dokeenly-app/internal/sqlite"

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

	// Uji toggle tema Light/Dark.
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

	// Workspace default "Pribadi" otomatis tersedia.
	if len(a.workspaces.Peek()) != 1 || a.workspaces.Peek()[0].Name != "Pribadi" {
		t.Fatalf("expected workspace default Pribadi, got %+v", a.workspaces.Peek())
	}

	// Buat workspace "Kuliah" & List kustom di dalamnya.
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

	// Seed 1 task due today di Kuliah & 1 task due today di Pribadi.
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

	// Saat Pribadi aktif, task "Revisi Bab 3" milik Kuliah tidak boleh bocor.
	if tt.HasText("Revisi Bab 3") {
		t.Errorf("task workspace Kuliah bocor ke workspace Pribadi")
	}

	// Klik "Hari Ini (Semua)" -> kedua task dari kedua workspace muncul bersama label workspace.
	if err := tt.Click("Hari Ini (Semua)"); err != nil {
		t.Fatalf("gagal klik Hari Ini (Semua): %v", err)
	}
	for _, want := range []string{"Revisi Bab 3", "Bayar Listrik", "Kuliah", "Pribadi"} {
		if !tt.HasText(want) {
			t.Errorf("global today harus menampilkan %q, texts=%q", want, tt.Texts())
		}
	}

	// Uji collapse sidebar & persistensi setting.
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
