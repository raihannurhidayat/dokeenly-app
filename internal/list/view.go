package list

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SidebarProps menghubungkan komponen Smart Lists, Lists, dan Tag preview di Sidebar.
type SidebarProps struct {
	SmartCounts   *ui.Signal[SmartCounts]
	CustomLists   *ui.Signal[[]ListWithCount]
	Tags          *ui.Signal[[]TagSummary]
	SelectedSmart *ui.Signal[SmartListKind]
	SelectedList  *ui.Signal[string]
	OnSelectSmart func(kind SmartListKind)
	OnSelectList  func(listID string)
	OnCreateList  func(in CreateInput) error
	OnUpdateList  func(listID string, in UpdateInput) error
	OnReorderList func(listID, prevRank, nextRank string) error
	OnCountTasks  func(listID string) (int, error)
	OnDeleteList  func(listID string) error
	ActiveWSID    *ui.Signal[string]
	RenderTags    func()
}

var (
	navRowStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(6, 8),
		s.Radius(6),
		s.Align(s.Center),
		s.Gap(8),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	navRowActiveStyle = s.Of(
		navRowStyle,
		s.Background(s.Palette.SurfaceHover),
	)
	counterStyle = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
	)
	sectionHeaderStyle = s.Of(
		s.FontSize(11),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.TextMuted),
	)
	presetListColors = []string{
		"#2563EB",
		"#7C3AED",
		"#059669",
		"#D97706",
		"#DC2626",
		"#0891B2",
	}
)

// RenderSidebarSections merender Smart Lists, LISTS (tanpa judul task individual), dan TAGS preview.
func RenderSidebarSections(p SidebarProps) {
	formOpen := ui.NewSignal(false)
	confirmOpen := ui.NewSignal(false)

	editListID := ui.NewSignal("")
	formName := ui.NewSignal("")
	formColor := ui.NewSignal(DefaultColor)
	formView := ui.NewSignal(ViewList)
	formErr := ui.NewSignal("")

	deleteListTarget := ui.NewSignal(List{})
	deleteTaskCount := ui.NewSignal(0)

	openCreate := func() {
		editListID.Set("")
		formName.Set("")
		formColor.Set(DefaultColor)
		formView.Set(ViewList)
		formErr.Set("")
		formOpen.Set(true)
	}

	openEdit := func(l List) {
		editListID.Set(l.ID)
		formName.Set(l.Name)
		formColor.Set(l.Color)
		formView.Set(l.DefaultView)
		formErr.Set("")
		formOpen.Set(true)
	}

	// 1. Smart Lists minimal per workspace + Global Today
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		renderSmartItem("Inbox", SmartInbox, func() int { return p.SmartCounts.Get().Inbox }, p)
		renderSmartItem("Hari Ini", SmartToday, func() int { return p.SmartCounts.Get().Today }, p)
		renderSmartItem("Selesai", SmartCompleted, func() int { return p.SmartCounts.Get().Completed }, p)
		ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(s.Palette.Border), s.Margin(4, 0))
		renderSmartItem("Hari Ini (Semua)", SmartGlobalToday, func() int { return p.SmartCounts.Get().GlobalToday }, p)
	})

	// 2. LISTS (nama + counter + drag reorder, tanpa daftar task)
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(120), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text("LISTS").Style(sectionHeaderStyle, s.Grow(1))
			ui.Button("+").Style(s.Padding(2, 8)).OnClick(openCreate)
		})

		ui.Show(func() bool { return len(p.CustomLists.Get()) == 0 }, func() {
			ui.Text("Belum ada list kustom").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(4, 8))
		}, func() {
			ui.Box().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
				ui.List(p.CustomLists, func(item ListWithCount) string { return item.ID }, func(item ListWithCount, _ ui.ListRow) {
					menuOpen := ui.NewSignal(false)
					isSelected := func() bool {
						return p.SelectedSmart.Get() == SmartNone && p.SelectedList.Get() == item.ID
					}

					ui.Row().
						Style(s.Dynamic(func() s.Attr {
							if isSelected() {
								return navRowActiveStyle
							}
							return navRowStyle
						})).
						OnClick(func() {
							if p.OnSelectList != nil {
								p.OnSelectList(item.ID)
							}
						}).
						Children(func() {
							ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(99)), s.Background(parseHexOrDefault(item.Color)))
							ui.Text(item.Name).Style(s.Grow(1), s.FontSize(13), s.TextColor(s.Palette.Text))
							ui.Textf("%d", item.ActiveTaskCount).Style(counterStyle)
							moreBtn := ui.Button("⋮").Style(s.Padding(1, 5)).OnClick(func() {
								menuOpen.Set(!menuOpen.Peek())
							})
							ui.Popover(moreBtn, menuOpen, func(panel ui.Element) {
								panel.Style(s.Width(170), s.Padding(6), s.Gap(4))
								ui.Button("Edit List").Style(s.Width(s.Fill)).OnClick(func() {
									menuOpen.Set(false)
									openEdit(item.List)
								})
								ui.Button("Hapus List").Style(s.Width(s.Fill)).OnClick(func() {
									menuOpen.Set(false)
									cnt := item.ActiveTaskCount
									if p.OnCountTasks != nil {
										if c, err := p.OnCountTasks(item.ID); err == nil {
											cnt = c
										}
									}
									deleteListTarget.Set(item.List)
									deleteTaskCount.Set(cnt)
									confirmOpen.Set(true)
								})
							})
						})
				}).
					MoveAnimation(ui.Snappy).
					Reorder(func(rows []int, to int) {
						prev := p.CustomLists.Peek()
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
						var prevRank, nextRank string
						if movedIdx > 0 {
							prevRank = next[movedIdx-1].Rank
						}
						if movedIdx+1 < len(next) {
							nextRank = next[movedIdx+1].Rank
						}
						p.CustomLists.Set(next)
						if p.OnReorderList != nil {
							if err := p.OnReorderList(movedID, prevRank, nextRank); err != nil {
								p.CustomLists.Set(prev)
							}
						}
					})
			})
		})
	})

	// 3. TAGS (didelegasikan ke internal/tag jika RenderTags disediakan)
	if p.RenderTags != nil {
		p.RenderTags()
	} else {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("TAGS").Style(sectionHeaderStyle)
			ui.Show(func() bool { return len(p.Tags.Get()) == 0 }, func() {
				ui.Text("Belum ada tag — hadir di Fase 3").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			}, func() {
				ui.For(p.Tags, func(tg TagSummary) string { return tg.ID }, func(tg TagSummary) {
					ui.Row().Style(s.Gap(6), s.Padding(2, 6), s.Align(s.Center)).Children(func() {
						ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(99)), s.Background(parseHexOrDefault(tg.Color)))
						ui.Text("#" + tg.Name).Style(s.FontSize(12), s.TextColor(s.Palette.Text))
					})
				})
			})
		})
	}

	// Modal Buat / Edit List
	ui.Dialog(formOpen, func(panel ui.Element) {
		panel.Style(s.Width(360), s.Padding(20), s.Gap(12))
		ui.Text(func() string {
			if editListID.Get() == "" {
				return "List Baru"
			}
			return "Edit List"
		}).Style(s.FontSize(16), s.FontWeight(s.Bold))

		submit := func() {
			var err error
			if editListID.Peek() == "" {
				err = p.OnCreateList(CreateInput{
					WorkspaceID: p.ActiveWSID.Peek(),
					Name:        formName.Peek(),
					Color:       formColor.Peek(),
					DefaultView: formView.Peek(),
				})
			} else {
				err = p.OnUpdateList(editListID.Peek(), UpdateInput{
					Name:        formName.Peek(),
					Color:       formColor.Peek(),
					DefaultView: formView.Peek(),
				})
			}
			if err != nil {
				formErr.Set(err.Error())
				return
			}
			formOpen.Set(false)
		}

		ui.TextInput(formName).OnSubmit(submit).Label("Nama List").Placeholder("Mis. Tugas Kuliah")

		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Text("Default View").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Button("List").
					Style(s.Dynamic(func() s.Attr {
						if formView.Get() == ViewList {
							return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
						}
						return s.Attr{}
					})).
					OnClick(func() { formView.Set(ViewList) })
				ui.Button("Kanban").
					Style(s.Dynamic(func() s.Attr {
						if formView.Get() == ViewKanban {
							return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
						}
						return s.Attr{}
					})).
					OnClick(func() { formView.Set(ViewKanban) })
			})
		})

		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Text("Warna List").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Gap(8)).Children(func() {
				for _, hex := range presetListColors {
					cHex := hex
					ui.Box().
						Style(
							s.Width(22), s.Height(22), s.Radius(99),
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
			ui.Text(formErr).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
		}, nil)

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Batal").OnClick(func() { formOpen.Set(false) })
			ui.PrimaryButton("Simpan").OnClick(submit)
		})
	})

	// Konfirmasi Hapus List
	ui.Dialog(confirmOpen, func(panel ui.Element) {
		panel.Style(s.Width(360), s.Padding(20), s.Gap(12))
		ui.Text("Hapus List?").Style(s.FontSize(16), s.FontWeight(s.Bold))
		ui.Text(func() string {
			l := deleteListTarget.Get()
			cnt := deleteTaskCount.Get()
			return fmt.Sprintf("List %q memiliki %d task aktif. Menghapus List akan menghapus task di dalamnya.", l.Name, cnt)
		}).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Batal").OnClick(func() { confirmOpen.Set(false) })
			ui.PrimaryButton("Ya, Hapus").OnClick(func() {
				if p.OnDeleteList != nil {
					_ = p.OnDeleteList(deleteListTarget.Peek().ID)
				}
				confirmOpen.Set(false)
			})
		})
	})
}

func renderSmartItem(label string, kind SmartListKind, countFn func() int, p SidebarProps) {
	isSelected := func() bool { return p.SelectedSmart.Get() == kind }
	ui.Row().
		Style(s.Dynamic(func() s.Attr {
			if isSelected() {
				return navRowActiveStyle
			}
			return navRowStyle
		})).
		OnClick(func() {
			if p.OnSelectSmart != nil {
				p.OnSelectSmart(kind)
			}
		}).
		Children(func() {
			ui.Text(label).Style(s.Grow(1), s.FontSize(13), s.TextColor(s.Palette.Text))
			ui.Text(func() string { return fmt.Sprintf("%d", countFn()) }).Style(counterStyle)
		})
}

func parseHexOrDefault(raw string) s.Color {
	c, err := s.ParseHex(raw)
	if err != nil {
		return s.RGB(37, 99, 235)
	}
	return c
}
