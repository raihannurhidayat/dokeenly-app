package workspace

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SwitcherProps menghubungkan komponen Workspace Switcher & Dialog CRUD dengan state shell.
type SwitcherProps struct {
	Workspaces     *ui.Signal[[]Workspace]
	ActiveID       *ui.Signal[string]
	DueBadges      *ui.Signal[map[string]int]
	Collapsed      *ui.Signal[bool]
	OnSelect       func(id string)
	OnCreate       func(in CreateInput) error
	OnUpdate       func(id string, in UpdateInput) error
	OnReorder      func(movedID, beforeRank, afterRank string) error
	OnCountImpact  func(id string) (ImpactStats, error)
	OnDelete       func(id string) error
	OnToggleCollapse func()
}

var (
	switcherTriggerStyle = s.Of(
		s.Grow(1),
		s.Padding(8, 10),
		s.Radius(8),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	badgeStyle = s.Of(
		s.Padding(2, 7),
		s.Radius(99),
		s.Background(s.Palette.Danger),
		s.TextColor(s.RGB(255, 255, 255)),
		s.FontSize(11),
		s.FontWeight(s.Bold),
	)
	dotIndicatorStyle = s.Of(
		s.Width(8),
		s.Height(8),
		s.Radius(99),
		s.Background(s.Palette.Danger),
	)
	rowItemStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(8, 10),
		s.Radius(6),
		s.Align(s.Center),
		s.Gap(8),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	activeRowStyle = s.Of(
		rowItemStyle,
		s.Background(s.Palette.SurfaceHover),
	)
	errorTextStyle = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.Danger),
	)
)

// RenderSwitcher merender Workspace Switcher beserta popover daftar workspace, badge overdue,
// dan dialog pembuatan/pengelolaan workspace.
func RenderSwitcher(p SwitcherProps) {
	popoverOpen := ui.NewSignal(false)
	formOpen := ui.NewSignal(false)
	manageOpen := ui.NewSignal(false)
	confirmOpen := ui.NewSignal(false)

	editID := ui.NewSignal("")
	formName := ui.NewSignal("")
	formColor := ui.NewSignal(DefaultColor)
	formIcon := ui.NewSignal("")
	formErr := ui.NewSignal("")

	deleteTarget := ui.NewSignal(Workspace{})
	deleteImpact := ui.NewSignal(ImpactStats{})
	manageErr := ui.NewSignal("")

	openCreateDialog := func() {
		editID.Set("")
		formName.Set("")
		formColor.Set(DefaultColor)
		formIcon.Set("")
		formErr.Set("")
		popoverOpen.Set(false)
		formOpen.Set(true)
	}

	openEditDialog := func(w Workspace) {
		editID.Set(w.ID)
		formName.Set(w.Name)
		formColor.Set(w.Color)
		formIcon.Set(w.Icon)
		formErr.Set("")
		manageOpen.Set(false)
		formOpen.Set(true)
	}

	activeWorkspace := ui.NewMemo(func() Workspace {
		id := p.ActiveID.Get()
		for _, w := range p.Workspaces.Get() {
			if w.ID == id {
				return w
			}
		}
		all := p.Workspaces.Get()
		if len(all) > 0 {
			return all[0]
		}
		return Workspace{Name: "Workspace", Icon: "W", Color: DefaultColor}
	})

	otherDueTotal := ui.NewMemo(func() int {
		active := p.ActiveID.Get()
		badges := p.DueBadges.Get()
		total := 0
		for wsID, count := range badges {
			if wsID != active {
				total += count
			}
		}
		return total
	})

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		trigger := ui.Row().
			Style(switcherTriggerStyle, s.Align(s.Center), s.Gap(8)).
			OnClick(func() { popoverOpen.Set(!popoverOpen.Peek()) }).
			Children(func() {
				ui.Box().Style(s.Of(s.Width(22), s.Height(22), s.Radius(6), s.Align(s.Center), s.Justify(s.Center)),
					s.Background(func() s.Color { return parseHexOrDefault(activeWorkspace.Get().Color) }),
				).Children(func() {
					ui.Text(func() string { return activeWorkspace.Get().Icon }).
						Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.RGB(255, 255, 255)))
				})
				ui.Text(func() string { return activeWorkspace.Get().Name }).
					Style(s.Grow(1), s.FontWeight(s.Bold), s.FontSize(13), s.TextColor(s.Palette.Text))
				ui.Show(func() bool { return otherDueTotal.Get() > 0 }, func() {
					ui.Box().Style(dotIndicatorStyle)
				}, nil)
				ui.Text("▾").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})

		ui.Button("«").
			Style(s.Padding(6, 8)).
			OnClick(func() {
				if p.OnToggleCollapse != nil {
					p.OnToggleCollapse()
				}
			})

		ui.Popover(trigger, popoverOpen, func(panel ui.Element) {
			panel.Style(s.Width(250), s.Padding(8), s.Gap(4))
			ui.Text("WORKSPACE").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Padding(4, 6))

			ui.For(p.Workspaces, func(w Workspace) string { return w.ID }, func(w Workspace) {
				isActive := func() bool { return p.ActiveID.Get() == w.ID }
				dueCount := func() int { return p.DueBadges.Get()[w.ID] }

				ui.Row().
					Style(s.Dynamic(func() s.Attr {
						if isActive() {
							return activeRowStyle
						}
						return rowItemStyle
					})).
					OnClick(func() {
						popoverOpen.Set(false)
						if p.OnSelect != nil {
							p.OnSelect(w.ID)
						}
					}).
					Children(func() {
						ui.Box().Style(s.Of(s.Width(10), s.Height(10), s.Radius(99)), s.Background(parseHexOrDefault(w.Color)))
						ui.Text(w.Name).Style(s.Grow(1), s.FontSize(13), s.TextColor(s.Palette.Text))
						ui.Show(func() bool { return !isActive() && dueCount() > 0 }, func() {
							ui.Text(func() string { return fmt.Sprintf("%d", dueCount()) }).Style(badgeStyle)
						}, nil)
						ui.Show(isActive, func() {
							ui.Text("✓").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Accent))
						}, nil)
					})
			})

			ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(s.Palette.Border), s.Margin(4, 0))
			ui.Button("+ Workspace Baru").Style(s.Width(s.Fill)).OnClick(openCreateDialog)
			ui.Button("Kelola Workspace").Style(s.Width(s.Fill)).OnClick(func() {
				manageErr.Set("")
				popoverOpen.Set(false)
				manageOpen.Set(true)
			})
		})
	})

	// Modal Buat / Edit Workspace
	ui.Dialog(formOpen, func(panel ui.Element) {
		panel.Style(s.Width(380), s.Padding(20), s.Gap(12))
		ui.Text(func() string {
			if editID.Get() == "" {
				return "Workspace Baru"
			}
			return "Edit Workspace"
		}).Style(s.FontSize(16), s.FontWeight(s.Bold))

		ui.TextInput(formName).
			OnSubmit(func() {
				var err error
				if editID.Peek() == "" {
					err = p.OnCreate(CreateInput{
						Name:  formName.Peek(),
						Icon:  formIcon.Peek(),
						Color: formColor.Peek(),
					})
				} else {
					err = p.OnUpdate(editID.Peek(), UpdateInput{
						Name:  formName.Peek(),
						Icon:  formIcon.Peek(),
						Color: formColor.Peek(),
					})
				}
				if err != nil {
					formErr.Set(err.Error())
					return
				}
				formOpen.Set(false)
			}).
			Label("Nama Workspace").
			Placeholder("Mis. Kuliah atau Bekerja")

		ui.TextInput(formIcon).Label("Inisial Ikon (opsional)").Placeholder("Mis. K")

		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Text("Warna Aksen").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Gap(8)).Children(func() {
				for _, hex := range PresetColors {
					cHex := hex
					ui.Box().
						Style(
							s.Width(24), s.Height(24), s.Radius(99),
							s.Background(parseHexOrDefault(cHex)),
							s.Dynamic(func() s.Attr {
								if formColor.Get() == cHex {
									return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Text))
								}
								return s.Attr{}
							}),
						).
						OnClick(func() { formColor.Set(cHex) })
				}
			})
		})

		ui.Show(func() bool { return formErr.Get() != "" }, func() {
			ui.Text(formErr).Style(errorTextStyle)
		}, nil)

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Batal").OnClick(func() { formOpen.Set(false) })
			ui.PrimaryButton("Simpan").OnClick(func() {
				var err error
				if editID.Peek() == "" {
					err = p.OnCreate(CreateInput{
						Name:  formName.Peek(),
						Icon:  formIcon.Peek(),
						Color: formColor.Peek(),
					})
				} else {
					err = p.OnUpdate(editID.Peek(), UpdateInput{
						Name:  formName.Peek(),
						Icon:  formIcon.Peek(),
						Color: formColor.Peek(),
					})
				}
				if err != nil {
					formErr.Set(err.Error())
					return
				}
				formOpen.Set(false)
			})
		})
	})

	// Modal Kelola Workspace (Reorder + Edit + Hapus berlapis)
	ui.Dialog(manageOpen, func(panel ui.Element) {
		panel.Style(s.Width(440), s.Padding(20), s.Gap(12))
		ui.Text("Kelola Workspace").Style(s.FontSize(16), s.FontWeight(s.Bold))
		ui.Text("Seret baris untuk mengubah urutan workspace.").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))

		ui.Box().Style(s.Width(s.Fill), s.Height(220)).Children(func() {
			ui.List(p.Workspaces, func(w Workspace) string { return w.ID }, func(w Workspace, _ ui.ListRow) {
				ui.Row().Style(s.Width(s.Fill), s.Padding(6, 8), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Box().Style(s.Of(s.Width(10), s.Height(10), s.Radius(99)), s.Background(parseHexOrDefault(w.Color)))
					ui.Text(w.Name).Style(s.Grow(1), s.FontSize(13))
					ui.Button("Edit").OnClick(func() { openEditDialog(w) })
					ui.Button("Hapus").
						Disabled(func() bool { return len(p.Workspaces.Get()) <= 1 }).
						OnClick(func() {
							if len(p.Workspaces.Peek()) <= 1 {
								manageErr.Set(ErrLastWorkspace.Error())
								return
							}
							stats, err := p.OnCountImpact(w.ID)
							if err != nil {
								manageErr.Set(err.Error())
								return
							}
							deleteTarget.Set(w)
							deleteImpact.Set(stats)
							manageOpen.Set(false)
							confirmOpen.Set(true)
						})
				})
			}).
				MoveAnimation(ui.Snappy).
				Reorder(func(rows []int, to int) {
					prev := p.Workspaces.Peek()
					next := ui.MoveItems(prev, rows, to)
					if len(rows) == 0 {
						return
					}
					movedID := prev[rows[0]].ID
					movedIdx := -1
					for i, item := range next {
						if item.ID == movedID {
							movedIdx = i
							break
						}
					}
					if movedIdx < 0 {
						return
					}
					var beforeRank, afterRank string
					if movedIdx > 0 {
						beforeRank = next[movedIdx-1].Rank
					}
					if movedIdx+1 < len(next) {
						afterRank = next[movedIdx+1].Rank
					}
					p.Workspaces.Set(next)
					if p.OnReorder != nil {
						if err := p.OnReorder(movedID, beforeRank, afterRank); err != nil {
							p.Workspaces.Set(prev)
							manageErr.Set(err.Error())
						}
					}
				})
		})

		ui.Show(func() bool { return manageErr.Get() != "" }, func() {
			ui.Text(manageErr).Style(errorTextStyle)
		}, nil)

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			ui.Button("Tutup").OnClick(func() { manageOpen.Set(false) })
		})
	})

	// Dialog Konfirmasi Hapus Workspace Berlapis
	ui.Dialog(confirmOpen, func(panel ui.Element) {
		panel.Style(s.Width(380), s.Padding(20), s.Gap(12))
		ui.Text("Arsipkan Workspace?").Style(s.FontSize(16), s.FontWeight(s.Bold))
		ui.Text(func() string {
			w := deleteTarget.Get()
			st := deleteImpact.Get()
			return fmt.Sprintf("Workspace %q memiliki %d List dan %d Task aktif. Yakin ingin mengarsipkannya?", w.Name, st.ListCount, st.TaskCount)
		}).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Batal").OnClick(func() {
				confirmOpen.Set(false)
				manageOpen.Set(true)
			})
			ui.PrimaryButton("Ya, Arsipkan").OnClick(func() {
				if err := p.OnDelete(deleteTarget.Peek().ID); err != nil {
					manageErr.Set(err.Error())
					confirmOpen.Set(false)
					manageOpen.Set(true)
					return
				}
				confirmOpen.Set(false)
			})
		})
	})
}

func parseHexOrDefault(raw string) s.Color {
	c, err := s.ParseHex(raw)
	if err != nil {
		return s.RGB(37, 99, 235)
	}
	return c
}
