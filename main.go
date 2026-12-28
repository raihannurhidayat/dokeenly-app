package main

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"dokeenly-app/internal/list"
	"dokeenly-app/internal/settings"
	"dokeenly-app/internal/sqlite"
	"dokeenly-app/internal/tag"
	"dokeenly-app/internal/task"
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
	tagSvc   *tag.Service
	taskSvc  *task.Service

	workspaces       *ui.Signal[[]workspace.Workspace]
	activeWSID       *ui.Signal[string]
	dueBadges        *ui.Signal[map[string]int]
	smartCounts      *ui.Signal[list.SmartCounts]
	customLists      *ui.Signal[[]list.ListWithCount]
	allLists         *ui.Signal[[]list.ListWithCount]
	tags             *ui.Signal[[]tag.TagWithCount]
	tasks            *ui.Signal[[]task.TaskItem]
	trashItems       *ui.Signal[[]task.TaskItem]
	trashCount       *ui.Signal[int]
	selectedSmart    *ui.Signal[list.SmartListKind]
	selectedListID   *ui.Signal[string]
	selectedTagIDs   *ui.Signal[[]string]
	tagFilterMode    *ui.Signal[tag.FilterMode]
	selectedTaskID   *ui.Signal[string]
	selectedTask     *ui.Signal[*task.TaskItem]
	subtasks         *ui.Signal[[]task.Subtask]
	showTrash        *ui.Signal[bool]
	searchQuery      *ui.Signal[string]
	searchAllWS      *ui.Signal[bool]
	quickAddOpen     *ui.Signal[bool]
	themeMode        *ui.Signal[settings.ThemeMode]
	sidebarCollapsed *ui.Signal[bool]
	settingsOpen     *ui.Signal[bool]
}

func newApp(db *sqlite.DB) *app {
	var (
		settingsSvc *settings.Service
		wsSvc       *workspace.Service
		listSvc     *list.Service
		tagSvc      *tag.Service
		taskSvc     *task.Service
	)
	if db != nil {
		settingsSvc = settings.NewService(sqlite.NewSettingsStore(db))
		wsSvc = workspace.NewService(sqlite.NewWorkspaceStore(db))
		listSvc = list.NewService(sqlite.NewListStore(db))
		tagSvc = tag.NewService(sqlite.NewTagStore(db))
		taskSvc = task.NewService(sqlite.NewTaskStore(db))
	}

	a := &app{
		db:               db,
		settings:         settingsSvc,
		wsSvc:            wsSvc,
		listSvc:          listSvc,
		tagSvc:           tagSvc,
		taskSvc:          taskSvc,
		workspaces:       ui.NewSignalFunc([]workspace.Workspace(nil), nil),
		activeWSID:       ui.NewSignal(""),
		dueBadges:        ui.NewSignalFunc(map[string]int{}, nil),
		smartCounts:      ui.NewSignal(list.SmartCounts{}),
		customLists:      ui.NewSignalFunc([]list.ListWithCount(nil), nil),
		allLists:         ui.NewSignalFunc([]list.ListWithCount(nil), nil),
		tags:             ui.NewSignalFunc([]tag.TagWithCount(nil), nil),
		tasks:            ui.NewSignalFunc([]task.TaskItem(nil), nil),
		trashItems:       ui.NewSignalFunc([]task.TaskItem(nil), nil),
		trashCount:       ui.NewSignal(0),
		selectedSmart:    ui.NewSignal(list.SmartInbox),
		selectedListID:   ui.NewSignal(""),
		selectedTagIDs:   ui.NewSignalFunc([]string(nil), slices.Equal[[]string]),
		tagFilterMode:    ui.NewSignal(tag.FilterAND),
		selectedTaskID:   ui.NewSignal(""),
		selectedTask:     ui.NewSignalFunc((*task.TaskItem)(nil), nil),
		subtasks:         ui.NewSignalFunc([]task.Subtask(nil), nil),
		showTrash:        ui.NewSignal(false),
		searchQuery:      ui.NewSignal(""),
		searchAllWS:      ui.NewSignal(false),
		quickAddOpen:     ui.NewSignal(false),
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
	if fm, err := a.settings.GetTagFilterMode(ctx); err == nil {
		a.tagFilterMode.Set(tag.FilterMode(fm))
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
		a.allLists.Set(allLists)
		custom := make([]list.ListWithCount, 0, len(allLists))
		for _, item := range allLists {
			if !item.IsInbox {
				custom = append(custom, item)
			}
		}
		a.customLists.Set(custom)
	}
	if a.tagSvc != nil {
		if tgs, err := a.tagSvc.ListByWorkspace(ctx, wsID); err == nil {
			a.tags.Set(tgs)
		}
	}
	if a.taskSvc != nil {
		if cnt, err := a.taskSvc.CountTrash(ctx, wsID); err == nil {
			a.trashCount.Set(cnt)
		}
		if a.showTrash.Peek() {
			if items, err := a.taskSvc.ListTrash(ctx, wsID); err == nil {
				a.trashItems.Set(items)
			}
		}
	}
	a.reloadTasks(ctx)
	a.reloadSelectedTask(ctx)
}

func (a *app) reloadTasks(ctx context.Context) {
	if a.taskSvc == nil {
		return
	}
	today := time.Now().Format("2006-01-02")
	q := task.ListQuery{
		WorkspaceID:         a.activeWSID.Peek(),
		ListID:              a.selectedListID.Peek(),
		Smart:               task.SmartView(a.selectedSmart.Peek()),
		TagIDs:              a.selectedTagIDs.Peek(),
		TagFilterMode:       task.FilterMode(a.tagFilterMode.Peek()),
		SearchQuery:         a.searchQuery.Peek(),
		SearchAllWorkspaces: a.searchAllWS.Peek(),
		TodayISO:            today,
	}
	if items, err := a.taskSvc.ListItems(ctx, q); err == nil {
		a.tasks.Set(items)
	}
}

func (a *app) reloadSelectedTask(ctx context.Context) {
	id := a.selectedTaskID.Peek()
	if id == "" || a.taskSvc == nil {
		a.selectedTask.Set(nil)
		a.subtasks.Set(nil)
		return
	}
	item, err := a.taskSvc.GetByID(ctx, a.activeWSID.Peek(), id)
	if err != nil || item.DeletedAt != nil {
		a.selectedTaskID.Set("")
		a.selectedTask.Set(nil)
		a.subtasks.Set(nil)
		return
	}
	a.selectedTask.Set(&item)
	if subs, err := a.taskSvc.ListSubtasks(ctx, item.ID); err == nil {
		a.subtasks.Set(subs)
	}
}

func (a *app) defaultListID() string {
	if id := a.selectedListID.Peek(); id != "" {
		return id
	}
	for _, l := range a.allLists.Peek() {
		if l.IsInbox {
			return l.ID
		}
	}
	if all := a.allLists.Peek(); len(all) > 0 {
		return all[0].ID
	}
	return ""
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
	a.selectedTagIDs.Set(nil)
	a.selectedTaskID.Set("")
	a.selectedTask.Set(nil)
	a.subtasks.Set(nil)
	a.showTrash.Set(false)
	if a.settings != nil {
		_ = a.settings.SetLastWorkspaceID(context.Background(), id)
	}
	a.reloadWorkspaceData(context.Background())
}

func (a *app) toggleTagFilter(tagID string) {
	cur := slices.Clone(a.selectedTagIDs.Peek())
	if idx := slices.Index(cur, tagID); idx >= 0 {
		cur = append(cur[:idx], cur[idx+1:]...)
	} else {
		cur = append(cur, tagID)
	}
	a.showTrash.Set(false)
	a.selectedTagIDs.Set(cur)
	a.reloadTasks(context.Background())
}

func (a *app) handleQuickAdd(rawTitle, listID string, priority task.Priority, dueDate *string, extraTags []string) error {
	cleanTitle, inlineTags := tag.ParseInlineHashtags(rawTitle)
	allNames := append(inlineTags, extraTags...)
	var tagIDs []string
	if len(allNames) > 0 && a.tagSvc != nil {
		ensured, err := a.tagSvc.EnsureTagsByName(context.Background(), a.activeWSID.Peek(), allNames)
		if err != nil {
			return err
		}
		for _, tg := range ensured {
			tagIDs = append(tagIDs, tg.ID)
		}
	}
	if _, err := a.taskSvc.Create(context.Background(), task.CreateInput{
		WorkspaceID: a.activeWSID.Peek(),
		ListID:      listID,
		Title:       cleanTitle,
		Priority:    priority,
		DueDate:     dueDate,
		TagIDs:      tagIDs,
	}); err != nil {
		return err
	}
	a.reloadWorkspaceData(context.Background())
	return nil
}

func (a *app) view() {
	c := ui.Current()
	theme.Apply(c)
	a.applyThemeMode(c, a.themeMode.Peek())
	size := c.Size()

	// Shortcut keyboard produktivitas dasar: Ctrl/Cmd+N (Quick Add) & Esc (tutup Detail Pane).
	ui.Shortcut(ui.Cmd, ui.KeyN, func() {
		if !a.showTrash.Peek() && a.taskSvc != nil {
			a.quickAddOpen.Set(true)
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		if a.selectedTaskID.Peek() != "" {
			a.selectedTaskID.Set("")
			a.selectedTask.Set(nil)
			a.subtasks.Set(nil)
		}
	})

	listOptsSig := ui.NewSignalFunc([]task.ListOption(nil), nil)
	tagOptsSig := ui.NewSignalFunc([]task.TagOption(nil), nil)
	ui.Watch(func() string {
		all := a.allLists.Get()
		var b strings.Builder
		for _, l := range all {
			b.WriteString(l.ID + ":" + l.Name + "|")
		}
		return b.String()
	}, func(_, _ string) {
		all := a.allLists.Peek()
		out := make([]task.ListOption, 0, len(all))
		for _, l := range all {
			out = append(out, task.ListOption{ID: l.ID, Name: l.Name, IsInbox: l.IsInbox})
		}
		listOptsSig.Set(out)
	})
	ui.Watch(func() string {
		all := a.tags.Get()
		var b strings.Builder
		for _, tg := range all {
			b.WriteString(tg.ID + ":" + tg.Name + ":" + tg.Color + "|")
		}
		return b.String()
	}, func(_, _ string) {
		all := a.tags.Peek()
		out := make([]task.TagOption, 0, len(all))
		for _, tg := range all {
			out = append(out, task.TagOption{ID: tg.ID, Name: tg.Name, Color: tg.Color})
		}
		tagOptsSig.Set(out)
	})

	emptyTagSummaries := ui.NewSignalFunc([]list.TagSummary(nil), nil)

	activeTitle := func() string {
		if a.showTrash.Get() {
			return "Sampah"
		}
		if len(a.selectedTagIDs.Get()) > 0 {
			return "Filter Tag"
		}
		if strings.TrimSpace(a.searchQuery.Get()) != "" && a.searchAllWS.Get() {
			return "Hasil Pencarian (Semua Workspace)"
		}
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
	}

	activeViewSubtitle := func() string {
		if a.showTrash.Get() {
			return "Pulihkan task ke List/section asalnya atau hapus permanen"
		}
		if len(a.selectedTagIDs.Get()) > 0 {
			return fmt.Sprintf("Menampilkan task lintas List dalam workspace aktif (mode %s)", strings.ToUpper(string(a.tagFilterMode.Get())))
		}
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
	}

	ui.Row().Style(theme.Shell, s.Position(s.Relative)).Children(func() {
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
						a.selectedTagIDs.Set(nil)
						a.showTrash.Set(false)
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
							a.selectedTagIDs.Set(nil)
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
					Tags:          emptyTagSummaries,
					SelectedSmart: a.selectedSmart,
					SelectedList:  a.selectedListID,
					ActiveWSID:    a.activeWSID,
					OnSelectSmart: func(kind list.SmartListKind) {
						a.showTrash.Set(false)
						a.selectedTagIDs.Set(nil)
						a.selectedSmart.Set(kind)
						a.selectedListID.Set("")
						a.reloadTasks(context.Background())
					},
					OnSelectList: func(listID string) {
						a.showTrash.Set(false)
						a.selectedTagIDs.Set(nil)
						a.selectedSmart.Set(list.SmartNone)
						a.selectedListID.Set(listID)
						a.reloadTasks(context.Background())
					},
					OnCreateList: func(in list.CreateInput) error {
						created, err := a.listSvc.Create(context.Background(), in)
						if err != nil {
							return err
						}
						a.showTrash.Set(false)
						a.selectedTagIDs.Set(nil)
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
					RenderTags: func() {
						tag.RenderSidebarTags(tag.SidebarProps{
							Tags:           a.tags,
							SelectedTagIDs: a.selectedTagIDs,
							OnToggleTag:    a.toggleTagFilter,
							OnCreate: func(name, color string) error {
								if _, err := a.tagSvc.Create(context.Background(), a.activeWSID.Peek(), name, color); err != nil {
									return err
								}
								a.reloadWorkspaceData(context.Background())
								return nil
							},
							OnUpdate: func(tagID, name, color string) error {
								if _, err := a.tagSvc.Update(context.Background(), a.activeWSID.Peek(), tagID, name, color); err != nil {
									return err
								}
								a.reloadWorkspaceData(context.Background())
								return nil
							},
							OnDelete: func(tagID string) error {
								if err := a.tagSvc.Delete(context.Background(), a.activeWSID.Peek(), tagID); err != nil {
									return err
								}
								cur := slices.Clone(a.selectedTagIDs.Peek())
								if idx := slices.Index(cur, tagID); idx >= 0 {
									cur = append(cur[:idx], cur[idx+1:]...)
									a.selectedTagIDs.Set(cur)
								}
								a.reloadWorkspaceData(context.Background())
								return nil
							},
						})
					},
				})

				// Footer Sidebar: Sampah, Pomodoro/Fokus, Pengaturan, Toggle Tema
				ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(8, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border)).Children(func() {
					ui.Button(func() string {
						return fmt.Sprintf("Sampah (%d)", a.trashCount.Get())
					}).Style(s.Width(s.Fill)).OnClick(func() {
						a.showTrash.Set(true)
						a.selectedTagIDs.Set(nil)
						a.selectedTaskID.Set("")
						a.selectedTask.Set(nil)
						a.reloadWorkspaceData(context.Background())
					})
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

		// Kolom 2: Area Utama (Task CRUD, Multi-Tag AND/OR, Search, Trash)
		task.RenderTaskArea(task.AreaProps{
			Tasks:          a.tasks,
			TrashItems:     a.trashItems,
			SelectedTaskID: a.selectedTaskID,
			ShowTrash:      a.showTrash,
			SearchQuery:    a.searchQuery,
			SearchAllWS:    a.searchAllWS,
			QuickAddOpen:   a.quickAddOpen,
			ListOptions:    listOptsSig,
			TagOptions:     tagOptsSig,
			HeaderTitle:    activeTitle,
			HeaderSubtitle: activeViewSubtitle,
			ShowWSBadge: func() bool {
				return a.selectedSmart.Get() == list.SmartGlobalToday
			},
			DefaultListID: a.defaultListID,
			TodayISO:      func() string { return time.Now().Format("2006-01-02") },
			RenderFilterBar: func() {
				tag.RenderFilterBar(tag.FilterBarProps{
					Tags:           a.tags,
					SelectedTagIDs: a.selectedTagIDs,
					FilterMode:     a.tagFilterMode,
					OnToggleTag:    a.toggleTagFilter,
					OnSetMode: func(mode tag.FilterMode) {
						a.tagFilterMode.Set(mode)
						if a.settings != nil {
							_ = a.settings.SetTagFilterMode(context.Background(), settings.TagFilterMode(mode))
						}
						a.reloadTasks(context.Background())
					},
					OnReset: func() {
						a.selectedTagIDs.Set(nil)
						a.reloadTasks(context.Background())
					},
				})
			},
			OnSelectTask: func(taskID string) {
				a.selectedTaskID.Set(taskID)
				a.reloadSelectedTask(context.Background())
			},
			OnQuickAdd: a.handleQuickAdd,
			OnToggleComplete: func(taskID string, completed bool) (task.CompletionSnapshot, error) {
				snap, err := a.taskSvc.SetCompleted(context.Background(), a.activeWSID.Peek(), taskID, completed)
				if err == nil {
					a.reloadWorkspaceData(context.Background())
				}
				return snap, err
			},
			OnUndoComplete: func(snap task.CompletionSnapshot) error {
				err := a.taskSvc.RestoreCompletion(context.Background(), a.activeWSID.Peek(), snap)
				if err == nil {
					a.reloadWorkspaceData(context.Background())
				}
				return err
			},
			OnSoftDelete: func(taskID string) error {
				err := a.taskSvc.SoftDelete(context.Background(), a.activeWSID.Peek(), taskID)
				if err == nil {
					a.reloadWorkspaceData(context.Background())
				}
				return err
			},
			OnRestore: func(taskID string) error {
				err := a.taskSvc.Restore(context.Background(), a.activeWSID.Peek(), taskID)
				if err == nil {
					a.reloadWorkspaceData(context.Background())
				}
				return err
			},
			OnDeletePermanent: func(taskID string) error {
				err := a.taskSvc.DeletePermanent(context.Background(), a.activeWSID.Peek(), taskID)
				if err == nil {
					a.reloadWorkspaceData(context.Background())
				}
				return err
			},
			OnEmptyTrash: func() error {
				err := a.taskSvc.EmptyTrash(context.Background(), a.activeWSID.Peek())
				if err == nil {
					a.reloadWorkspaceData(context.Background())
				}
				return err
			},
			OnSearchChange: func(_ string, _ bool) {
				a.reloadTasks(context.Background())
			},
		})

		// Kolom 3: Detail Pane Responsif (kolom >= 1024 DIP / overlay drawer < 1024 DIP)
		task.RenderDetailPane(task.DetailProps{
			SelectedTask: a.selectedTask,
			Subtasks:     a.subtasks,
			ListOptions:  listOptsSig,
			TagOptions:   tagOptsSig,
			Wide:         func() bool { return size.Get().Width >= theme.BreakpointWide },
			OnClose: func() {
				a.selectedTaskID.Set("")
				a.selectedTask.Set(nil)
				a.subtasks.Set(nil)
			},
			OnSave: func(taskID string, patch task.UpdatePatch, tagNames []string) error {
				var tagIDs []string
				if len(tagNames) > 0 && a.tagSvc != nil {
					ensured, err := a.tagSvc.EnsureTagsByName(context.Background(), a.activeWSID.Peek(), tagNames)
					if err != nil {
						return err
					}
					for _, tg := range ensured {
						tagIDs = append(tagIDs, tg.ID)
					}
				}
				patch.TagIDs = tagIDs
				if _, err := a.taskSvc.Update(context.Background(), a.activeWSID.Peek(), taskID, patch); err != nil {
					return err
				}
				a.reloadWorkspaceData(context.Background())
				return nil
			},
			OnToggleComplete: func(taskID string, completed bool) (task.CompletionSnapshot, error) {
				snap, err := a.taskSvc.SetCompleted(context.Background(), a.activeWSID.Peek(), taskID, completed)
				if err == nil {
					a.reloadWorkspaceData(context.Background())
				}
				return snap, err
			},
			OnUndoComplete: func(snap task.CompletionSnapshot) error {
				err := a.taskSvc.RestoreCompletion(context.Background(), a.activeWSID.Peek(), snap)
				if err == nil {
					a.reloadWorkspaceData(context.Background())
				}
				return err
			},
			OnSoftDelete: func(taskID string) error {
				err := a.taskSvc.SoftDelete(context.Background(), a.activeWSID.Peek(), taskID)
				if err == nil {
					a.reloadWorkspaceData(context.Background())
				}
				return err
			},
			OnRestore: func(taskID string) error {
				err := a.taskSvc.Restore(context.Background(), a.activeWSID.Peek(), taskID)
				if err == nil {
					a.reloadWorkspaceData(context.Background())
				}
				return err
			},
			OnStartPomodoro: func(_, title string) {
				ui.Current().AddToast(ui.Toast{
					Title:       "Focus Engine hadir di Fase 5",
					Description: fmt.Sprintf("Task %q siap ditautkan ke sesi Pomodoro.", title),
				})
			},
			OnAddSubtask: func(taskID, title string) error {
				if _, err := a.taskSvc.AddSubtask(context.Background(), taskID, title); err != nil {
					return err
				}
				a.reloadWorkspaceData(context.Background())
				return nil
			},
			OnToggleSubtask: func(st task.Subtask, completed bool) error {
				if _, err := a.taskSvc.ToggleSubtask(context.Background(), st, completed); err != nil {
					return err
				}
				a.reloadWorkspaceData(context.Background())
				return nil
			},
			OnRenameSubtask: func(st task.Subtask, title string) error {
				if _, err := a.taskSvc.RenameSubtask(context.Background(), st, title); err != nil {
					return err
				}
				a.reloadWorkspaceData(context.Background())
				return nil
			},
			OnReorderSubtask: func(taskID, subtaskID, prevRank, nextRank string) error {
				if _, err := a.taskSvc.ReorderSubtask(context.Background(), taskID, subtaskID, prevRank, nextRank); err != nil {
					return err
				}
				a.reloadWorkspaceData(context.Background())
				return nil
			},
			OnDeleteSubtask: func(taskID, subtaskID string) error {
				if err := a.taskSvc.DeleteSubtask(context.Background(), taskID, subtaskID); err != nil {
					return err
				}
				a.reloadWorkspaceData(context.Background())
				return nil
			},
		})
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
