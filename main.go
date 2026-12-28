package main

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"time"

	"dokeenly-app/internal/list"
	"dokeenly-app/internal/settings"
	"dokeenly-app/internal/sqlite"
	"dokeenly-app/internal/theme"
	"dokeenly-app/internal/workspace"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type app struct {
	db       *sqlite.DB
	settings *settings.Service
	wsSvc    *workspace.Service
	listSvc  *list.Service

	workspaces       *ui.Signal[[]workspace.Workspace]
	activeWSID       *ui.Signal[string]
	dueBadges        *ui.Signal[map[string]int]
	smartCounts      *ui.Signal[list.SmartCounts]
	customLists      *ui.Signal[[]list.ListWithCount]
	tags             *ui.Signal[[]list.TagSummary]
	tasks            *ui.Signal[[]list.TaskSummary]
	selectedSmart    *ui.Signal[list.SmartListKind]
	selectedListID   *ui.Signal[string]
	themeMode        *ui.Signal[settings.ThemeMode]
	sidebarCollapsed *ui.Signal[bool]
	settingsOpen     *ui.Signal[bool]
}

func newApp(db *sqlite.DB) *app {
	var (
		settingsSvc *settings.Service
		wsSvc       *workspace.Service
		listSvc     *list.Service
	)
	if db != nil {
		settingsSvc = settings.NewService(sqlite.NewSettingsStore(db))
		wsSvc = workspace.NewService(sqlite.NewWorkspaceStore(db))
		listSvc = list.NewService(sqlite.NewListStore(db))
	}

	a := &app{
		db:               db,
		settings:         settingsSvc,
		wsSvc:            wsSvc,
		listSvc:          listSvc,
		workspaces:       ui.NewSignalFunc([]workspace.Workspace(nil), nil),
		activeWSID:       ui.NewSignal(""),
		dueBadges:        ui.NewSignalFunc(map[string]int{}, nil),
		smartCounts:      ui.NewSignal(list.SmartCounts{}),
		customLists:      ui.NewSignalFunc([]list.ListWithCount(nil), nil),
		tags:             ui.NewSignalFunc([]list.TagSummary(nil), nil),
		tasks:            ui.NewSignalFunc([]list.TaskSummary(nil), nil),
		selectedSmart:    ui.NewSignal(list.SmartInbox),
		selectedListID:   ui.NewSignal(""),
		themeMode:        ui.NewSignal(settings.ThemeSystem),
		sidebarCollapsed: ui.NewSignal(false),
		settingsOpen:     ui.NewSignal(false),
	}
	a.bootstrap(context.Background())
	return a
}

func (a *app) bootstrap(ctx context.Context) {
	if a.wsSvc == nil || a.listSvc == nil || a.settings == nil {
		return
	}

	if mode, err := a.settings.GetThemeMode(ctx); err == nil {
		a.themeMode.Set(mode)
	}
	if collapsed, err := a.settings.GetSidebarCollapsed(ctx); err == nil {
		a.sidebarCollapsed.Set(collapsed)
	}

	defWS, err := a.wsSvc.EnsureDefaultWorkspace(ctx)
	if err != nil {
		log.Printf("bootstrap workspace gagal: %v", err)
		return
	}

	allWS, err := a.wsSvc.ListActive(ctx)
	if err == nil && len(allWS) > 0 {
		a.workspaces.Set(allWS)
	} else {
		a.workspaces.Set([]workspace.Workspace{defWS})
	}

	targetWS := defWS.ID
	if lastID, err := a.settings.GetLastWorkspaceID(ctx); err == nil && lastID != "" {
		for _, w := range a.workspaces.Peek() {
			if w.ID == lastID {
				targetWS = lastID
				break
			}
		}
	}

	a.activeWSID.Set(targetWS)
	a.reloadWorkspaceData(ctx)
}

func (a *app) reloadWorkspaceData(ctx context.Context) {
	if a.wsSvc == nil || a.listSvc == nil {
		return
	}
	today := time.Now().Format("2006-01-02")
	wsID := a.activeWSID.Peek()

	if allWS, err := a.wsSvc.ListActive(ctx); err == nil {
		a.workspaces.Set(allWS)
	}
	if badges, err := a.wsSvc.CountDueBadges(ctx, today); err == nil {
		a.dueBadges.Set(badges)
	}
	if counts, err := a.listSvc.GetSmartCounts(ctx, wsID, today); err == nil {
		a.smartCounts.Set(counts)
	}
	if allLists, err := a.listSvc.ListByWorkspace(ctx, wsID); err == nil {
		custom := make([]list.ListWithCount, 0, len(allLists))
		for _, item := range allLists {
			if !item.IsInbox {
				custom = append(custom, item)
			}
		}
		a.customLists.Set(custom)
	}
	if tgs, err := a.listSvc.ListTagSummariesByWorkspace(ctx, wsID); err == nil {
		a.tags.Set(tgs)
	}
	a.reloadTasks(ctx)
}

func (a *app) reloadTasks(ctx context.Context) {
	if a.listSvc == nil {
		return
	}
	today := time.Now().Format("2006-01-02")
	filter := list.TaskViewFilter{
		WorkspaceID: a.activeWSID.Peek(),
		ListID:      a.selectedListID.Peek(),
		Smart:       a.selectedSmart.Peek(),
		TodayISO:    today,
	}
	if tasks, err := a.listSvc.ListTasksForView(ctx, filter); err == nil {
		a.tasks.Set(tasks)
	}
}

func (a *app) applyThemeMode(c *ui.Context, mode settings.ThemeMode) {
	switch mode {
	case settings.ThemeLight:
		c.SetTheme(theme.Light())
	case settings.ThemeDark:
		c.SetTheme(theme.Dark())
	default:
		theme.Apply(c)
		c.SetTheme(nil)
	}
}

func (a *app) setThemeMode(c *ui.Context, mode settings.ThemeMode) {
	a.themeMode.Set(mode)
	a.applyThemeMode(c, mode)
	if a.settings != nil {
		_ = a.settings.SetThemeMode(context.Background(), mode)
	}
}

func (a *app) toggleSidebarCollapse() {
	next := !a.sidebarCollapsed.Peek()
	a.sidebarCollapsed.Set(next)
	if a.settings != nil {
		_ = a.settings.SetSidebarCollapsed(context.Background(), next)
	}
}

func (a *app) selectWorkspace(id string) {
	if id == "" || id == a.activeWSID.Peek() {
		return
	}
	a.activeWSID.Set(id)
	a.selectedSmart.Set(list.SmartInbox)
	a.selectedListID.Set("")
	if a.settings != nil {
		_ = a.settings.SetLastWorkspaceID(context.Background(), id)
	}
	a.reloadWorkspaceData(context.Background())
}

func (a *app) view() {
	c := ui.Current()
	theme.Apply(c)
	a.applyThemeMode(c, a.themeMode.Peek())
	size := c.Size()

	activeTitle := ui.NewMemo(func() string {
		switch a.selectedSmart.Get() {
		case list.SmartInbox:
			return "Inbox"
		case list.SmartToday:
			return "Hari Ini"
		case list.SmartCompleted:
			return "Selesai"
		case list.SmartGlobalToday:
			return "Hari Ini (Semua Workspace)"
		}
		listID := a.selectedListID.Get()
		for _, l := range a.customLists.Get() {
			if l.ID == listID {
				return l.Name
			}
		}
		return "Inbox"
	})

	activeViewSubtitle := ui.NewMemo(func() string {
		if a.selectedSmart.Get() == list.SmartGlobalToday {
			return "Menampilkan tugas jatuh tempo atau terlambat dari seluruh workspace aktif"
		}
		wsID := a.activeWSID.Get()
		wsName := "Workspace"
		for _, w := range a.workspaces.Get() {
			if w.ID == wsID {
				wsName = w.Name
				break
			}
		}
		listID := a.selectedListID.Get()
		for _, l := range a.customLists.Get() {
			if l.ID == listID {
				return fmt.Sprintf("Workspace %s · Default view: %s", wsName, strings.ToUpper(string(l.DefaultView)))
			}
		}
		return fmt.Sprintf("Workspace %s · Tampilan List", wsName)
	})

	ui.Row().Style(theme.Shell).Children(func() {
		// Kolom 1: Sidebar (dapat dilipat ke rail ringkas)
		ui.Show(func() bool { return !a.sidebarCollapsed.Get() }, func() {
			ui.Column().Style(theme.Sidebar).Children(func() {
				workspace.RenderSwitcher(workspace.SwitcherProps{
					Workspaces: a.workspaces,
					ActiveID:   a.activeWSID,
					DueBadges:  a.dueBadges,
					Collapsed:  a.sidebarCollapsed,
					OnSelect:   a.selectWorkspace,
					OnCreate: func(in workspace.CreateInput) error {
						ws, err := a.wsSvc.Create(context.Background(), in)
						if err != nil {
							return err
						}
						a.activeWSID.Set(ws.ID)
						a.selectedSmart.Set(list.SmartInbox)
						a.selectedListID.Set("")
						if a.settings != nil {
							_ = a.settings.SetLastWorkspaceID(context.Background(), ws.ID)
						}
						a.reloadWorkspaceData(context.Background())
						return nil
					},
					OnUpdate: func(id string, in workspace.UpdateInput) error {
						if _, err := a.wsSvc.Update(context.Background(), id, in); err != nil {
							return err
						}
						a.reloadWorkspaceData(context.Background())
						return nil
					},
					OnReorder: func(movedID, beforeRank, afterRank string) error {
						_, err := a.wsSvc.Reorder(context.Background(), movedID, beforeRank, afterRank)
						if err == nil {
							a.reloadWorkspaceData(context.Background())
						}
						return err
					},
					OnCountImpact: func(id string) (workspace.ImpactStats, error) {
						return a.wsSvc.CountImpact(context.Background(), id)
					},
					OnDelete: func(id string) error {
						fallbackID, err := a.wsSvc.ArchiveOrDelete(context.Background(), id, false)
						if err != nil {
							return err
						}
						if a.activeWSID.Peek() == id && fallbackID != "" {
							a.activeWSID.Set(fallbackID)
							a.selectedSmart.Set(list.SmartInbox)
							a.selectedListID.Set("")
							if a.settings != nil {
								_ = a.settings.SetLastWorkspaceID(context.Background(), fallbackID)
							}
						}
						a.reloadWorkspaceData(context.Background())
						return nil
					},
					OnToggleCollapse: a.toggleSidebarCollapse,
				})

				list.RenderSidebarSections(list.SidebarProps{
					SmartCounts:   a.smartCounts,
					CustomLists:   a.customLists,
					Tags:          a.tags,
					SelectedSmart: a.selectedSmart,
					SelectedList:  a.selectedListID,
					ActiveWSID:    a.activeWSID,
					OnSelectSmart: func(kind list.SmartListKind) {
						a.selectedSmart.Set(kind)
						a.selectedListID.Set("")
						a.reloadTasks(context.Background())
					},
					OnSelectList: func(listID string) {
						a.selectedSmart.Set(list.SmartNone)
						a.selectedListID.Set(listID)
						a.reloadTasks(context.Background())
					},
					OnCreateList: func(in list.CreateInput) error {
						created, err := a.listSvc.Create(context.Background(), in)
						if err != nil {
							return err
						}
						a.selectedSmart.Set(list.SmartNone)
						a.selectedListID.Set(created.ID)
						a.reloadWorkspaceData(context.Background())
						return nil
					},
					OnUpdateList: func(listID string, in list.UpdateInput) error {
						if _, err := a.listSvc.Update(context.Background(), a.activeWSID.Peek(), listID, in); err != nil {
							return err
						}
						a.reloadWorkspaceData(context.Background())
						return nil
					},
					OnReorderList: func(listID, prevRank, nextRank string) error {
						_, err := a.listSvc.Reorder(context.Background(), a.activeWSID.Peek(), listID, prevRank, nextRank)
						if err == nil {
							a.reloadWorkspaceData(context.Background())
						}
						return err
					},
					OnCountTasks: func(listID string) (int, error) {
						return a.listSvc.CountActiveTasksInList(context.Background(), a.activeWSID.Peek(), listID)
					},
					OnDeleteList: func(listID string) error {
						if err := a.listSvc.Delete(context.Background(), a.activeWSID.Peek(), listID); err != nil {
							return err
						}
						if a.selectedListID.Peek() == listID {
							a.selectedSmart.Set(list.SmartInbox)
							a.selectedListID.Set("")
						}
						a.reloadWorkspaceData(context.Background())
						return nil
					},
				})

				// Footer Sidebar: Pomodoro/Fokus, Pengaturan, Toggle Tema
				ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(8, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
					ui.Button("Pomodoro / Fokus").Style(s.Width(s.Fill)).OnClick(func() {
						ui.Current().AddToast(ui.Toast{
							Title:       "Pomodoro & Focus Engine",
							Description: "Timer fokus lengkap akan tersedia pada Fase 5.",
						})
					})
					ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Button("Pengaturan").Style(s.Grow(1)).OnClick(func() {
							a.settingsOpen.Set(true)
						})
						ui.Button(func() string {
							if ui.Current().Theme().Dark {
								return "Terang"
							}
							return "Gelap"
						}).OnClick(func() {
							ctx := ui.Current()
							if ctx.Theme().Dark {
								a.setThemeMode(ctx, settings.ThemeLight)
							} else {
								a.setThemeMode(ctx, settings.ThemeDark)
							}
						})
					})
				})
			})
		}, func() {
			// Rail ringkas saat sidebar terlipat
			ui.Column().Style(s.Of(
				s.Width(48),
				s.NoShrink(true),
				s.Height(s.Fill),
				s.Padding(12, 8),
				s.Align(s.Center),
				s.Gap(12),
				s.Background(s.Palette.Surface),
				s.BorderWidth(0, 1, 0, 0),
				s.BorderColor(s.Palette.Border),
			)).Children(func() {
				ui.Button("»").OnClick(a.toggleSidebarCollapse)
			})
		})

		// Kolom 2: Area Utama (Pratinjau Smart List / List aktif)
		ui.Column().Style(theme.MainPane).Children(func() {
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text(activeTitle).Style(theme.PageTitle)
				ui.Text(activeViewSubtitle).Style(theme.Muted)
			})

			ui.Show(func() bool { return len(a.tasks.Get()) == 0 }, func() {
				ui.Column().Style(theme.Card).Children(func() {
					ui.Text("Belum ada tugas di tampilan ini").Style(theme.Body, s.FontWeight(s.Bold))
					ui.Text("Tambah, edit, dan kelola tugas serta Kanban kustom akan hadir di Fase 3–4.").Style(theme.Muted)
				})
			}, func() {
				ui.Box().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
					ui.List(a.tasks, func(t list.TaskSummary) string { return t.ID }, func(t list.TaskSummary, _ ui.ListRow) {
						ui.Row().Style(theme.Card, s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
							ui.Text(t.Title).Style(s.Grow(1), theme.Body)
							ui.Show(func() bool { return a.selectedSmart.Get() == list.SmartGlobalToday }, func() {
								ui.Text(t.WorkspaceName).Style(
									s.Padding(2, 8),
									s.Radius(99),
									s.FontSize(11),
									s.FontWeight(s.Bold),
									s.Background(parseHexColor(t.WorkspaceColor)),
									s.TextColor(s.RGB(255, 255, 255)),
								)
							}, nil)
							if t.DueDate != nil {
								ui.Text(*t.DueDate).Style(theme.Muted)
							}
						})
					})
				})
			})
		})

		// Kolom 3: Detail Pane (tampil saat lebar jendela >= 1024 DIP)
		ui.Show(func() bool {
			return size.Get().Width >= theme.BreakpointWide
		}, func() {
			ui.Column().Style(theme.DetailPane).Children(func() {
				ui.Text("DETAIL TASK").Style(theme.SectionLabel)
				ui.Text("Pilih task untuk melihat catatan Markdown, subtask, dan tag pada Fase 3.").Style(theme.Muted)
			})
		}, nil)
	})

	// Dialog Pengaturan Tema (Ikuti Sistem / Terang / Gelap)
	ui.Dialog(a.settingsOpen, func(panel ui.Element) {
		panel.Style(s.Width(360), s.Padding(20), s.Gap(12))
		ui.Text("Pengaturan").Style(s.FontSize(16), s.FontWeight(s.Bold))
		ui.Text("Pilih tema tampilan aplikasi:").Style(theme.Muted)

		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			renderThemeChoice("Ikuti Sistem", settings.ThemeSystem, a)
			renderThemeChoice("Mode Terang", settings.ThemeLight, a)
			renderThemeChoice("Mode Gelap", settings.ThemeDark, a)
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			ui.PrimaryButton("Selesai").OnClick(func() { a.settingsOpen.Set(false) })
		})
	})
}

func renderThemeChoice(label string, mode settings.ThemeMode, a *app) {
	ui.Button(label).
		Style(s.Width(s.Fill), s.Dynamic(func() s.Attr {
			if a.themeMode.Get() == mode {
				return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
			}
			return s.Attr{}
		})).
		OnClick(func() {
			a.setThemeMode(ui.Current(), mode)
		})
}

func parseHexColor(raw string) s.Color {
	c, err := s.ParseHex(raw)
	if err != nil {
		return s.RGB(37, 99, 235)
	}
	return c
}

func openDatabase() (*sqlite.DB, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return nil, err
	}
	return sqlite.OpenAndMigrate(context.Background(), filepath.Join(dir, "dokeenly.db"))
}

func main() {
	var db *sqlite.DB
	defer func() {
		if db != nil {
			_ = db.Close()
		}
	}()

	mygo.App.WhenReady(func() {
		var err error
		db, err = openDatabase()
		if err != nil {
			log.Printf("gagal inisialisasi database: %v", err)
			mygo.Dialog.Error("Gagal Membuka Database", err.Error())
			mygo.App.Quit()
			return
		}

		a := newApp(db)
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "Dokeenly",
			Width:     1200,
			Height:    760,
			MinWidth:  640,
			MinHeight: 480,
			StateKey:  "main",
			Content:   ui.View(a.view),
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
