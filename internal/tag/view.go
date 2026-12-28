package tag

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SidebarProps menghubungkan blok TAGS interaktif di Sidebar dengan shell utama.
type SidebarProps struct {
	Tags           *ui.Signal[[]TagWithCount]
	SelectedTagIDs *ui.Signal[[]string]
	OnToggleTag    func(tagID string)
	OnCreate       func(name, color string) error
	OnUpdate       func(tagID, name, color string) error
	OnDelete       func(tagID string) error
}

// FilterBarProps menghubungkan header Tag View (AND/OR + Reset Filter).
type FilterBarProps struct {
	Tags           *ui.Signal[[]TagWithCount]
	SelectedTagIDs *ui.Signal[[]string]
	FilterMode     *ui.Signal[FilterMode]
	OnToggleTag    func(tagID string)
	OnSetMode      func(mode FilterMode)
	OnReset        func()
}

var (
	sectionHeaderStyle = s.Of(
		s.FontSize(11),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.TextMuted),
	)
	tagRowStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(5, 8),
		s.Radius(6),
		s.Align(s.Center),
		s.Gap(8),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	tagRowActiveStyle = s.Of(
		tagRowStyle,
		s.Background(s.Palette.SurfaceHover),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Accent),
	)
	chipStyle = s.Of(
		s.Padding(3, 8),
		s.Radius(99),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Align(s.Center),
		s.Gap(6),
	)
)

// RenderSidebarTags merender daftar Tag interaktif milik workspace aktif lengkap dengan CRUD modal.
func RenderSidebarTags(p SidebarProps) {
	formOpen := ui.NewSignal(false)
	confirmOpen := ui.NewSignal(false)

	editID := ui.NewSignal("")
	formName := ui.NewSignal("")
	formColor := ui.NewSignal(DefaultColor)
	formErr := ui.NewSignal("")
	deleteTarget := ui.NewSignal(TagWithCount{})

	openCreate := func() {
		editID.Set("")
		formName.Set("")
		formColor.Set(DefaultColor)
		formErr.Set("")
		formOpen.Set(true)
	}

	openEdit := func(tg Tag) {
		editID.Set(tg.ID)
		formName.Set(tg.Name)
		formColor.Set(tg.Color)
		formErr.Set("")
		formOpen.Set(true)
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Text("TAGS").Style(sectionHeaderStyle, s.Grow(1))
			ui.Button("+ Tag").Style(s.Padding(2, 6), s.FontSize(11)).OnClick(openCreate)
		})

		ui.Show(func() bool { return len(p.Tags.Get()) == 0 }, func() {
			ui.Text("Belum ada tag di workspace ini").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(2, 6))
		}, func() {
			ui.For(p.Tags, func(tg TagWithCount) string { return tg.ID }, func(tg TagWithCount) {
				menuOpen := ui.NewSignal(false)
				isSelected := func() bool { return slices.Contains(p.SelectedTagIDs.Get(), tg.ID) }

				ui.Row().
					Style(s.Dynamic(func() s.Attr {
						if isSelected() {
							return tagRowActiveStyle
						}
						return tagRowStyle
					})).
					OnClick(func() {
						if p.OnToggleTag != nil {
							p.OnToggleTag(tg.ID)
						}
					}).
					Children(func() {
						ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Radius(99)), s.Background(parseHexOrDefault(tg.Color)))
						ui.Text("#"+tg.Name).Style(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.Text))
						ui.Text(fmt.Sprintf("%d", tg.ActiveTaskCount)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						moreBtn := ui.Button("⋮").Style(s.Padding(0, 4), s.FontSize(11)).OnClick(func() {
							menuOpen.Set(!menuOpen.Peek())
						})
						ui.Popover(moreBtn, menuOpen, func(panel ui.Element) {
							panel.Style(s.Width(150), s.Padding(6), s.Gap(4))
							ui.Button("Edit Tag").Style(s.Width(s.Fill)).OnClick(func() {
								menuOpen.Set(false)
								openEdit(tg.Tag)
							})
							ui.Button("Hapus Tag").Style(s.Width(s.Fill)).OnClick(func() {
								menuOpen.Set(false)
								deleteTarget.Set(tg)
								confirmOpen.Set(true)
							})
						})
					})
			})
		})
	})

	// Modal Buat / Edit Tag
	ui.Dialog(formOpen, func(panel ui.Element) {
		panel.Style(s.Width(340), s.Padding(20), s.Gap(12))
		ui.Text(func() string {
			if editID.Get() == "" {
				return "Tag Baru"
			}
			return "Edit Tag"
		}).Style(s.FontSize(16), s.FontWeight(s.Bold))

		submit := func() {
			var err error
			if editID.Peek() == "" {
				err = p.OnCreate(formName.Peek(), formColor.Peek())
			} else {
				err = p.OnUpdate(editID.Peek(), formName.Peek(), formColor.Peek())
			}
			if err != nil {
				formErr.Set(err.Error())
				return
			}
			formOpen.Set(false)
		}

		ui.TextInput(formName).OnSubmit(submit).Label("Nama Tag").Placeholder("Mis. uts atau prioritas")

		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Text("Warna Tag").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Gap(8)).Children(func() {
				for _, hex := range PresetColors {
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

	// Konfirmasi Hapus Tag (Invarian #5: task tidak ikut terhapus)
	ui.Dialog(confirmOpen, func(panel ui.Element) {
		panel.Style(s.Width(360), s.Padding(20), s.Gap(12))
		ui.Text("Hapus Tag?").Style(s.FontSize(16), s.FontWeight(s.Bold))
		ui.Text(func() string {
			tg := deleteTarget.Get()
			return fmt.Sprintf("Tag #%s terpasang pada %d task aktif. Menghapus tag tidak akan menghapus task terkait.", tg.Name, tg.ActiveTaskCount)
		}).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Batal").OnClick(func() { confirmOpen.Set(false) })
			ui.PrimaryButton("Ya, Hapus").OnClick(func() {
				if p.OnDelete != nil {
					_ = p.OnDelete(deleteTarget.Peek().ID)
				}
				confirmOpen.Set(false)
			})
		})
	})
}

// RenderFilterBar merender bar filter multi-tag aktif dengan toggle eksplisit AND/OR & tombol Reset Filter.
func RenderFilterBar(p FilterBarProps) {
	selectedItems := func() []TagWithCount {
		ids := p.SelectedTagIDs.Get()
		all := p.Tags.Get()
		out := make([]TagWithCount, 0, len(ids))
		for _, tg := range all {
			if slices.Contains(ids, tg.ID) {
				out = append(out, tg)
			}
		}
		return out
	}

	ui.Show(func() bool { return len(p.SelectedTagIDs.Get()) > 0 }, func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(8, 12),
			s.Radius(8),
			s.Background(s.Palette.Surface),
			s.BorderWidth(1),
			s.BorderColor(s.Palette.Border),
			s.Align(s.Center),
			s.Gap(8),
			s.Wrap(true),
		).Children(func() {
			ui.Text("Filter Tag:").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))

			ui.For(selectedItems, func(tg TagWithCount) string { return tg.ID }, func(tg TagWithCount) {
				ui.Row().Style(chipStyle).Children(func() {
					ui.Box().Style(s.Of(s.Width(7), s.Height(7), s.Radius(99)), s.Background(parseHexOrDefault(tg.Color)))
					ui.Text("#"+tg.Name).Style(s.FontSize(12), s.TextColor(s.Palette.Text))
					ui.Button("×").Style(s.Padding(0, 3), s.FontSize(11)).OnClick(func() {
						if p.OnToggleTag != nil {
							p.OnToggleTag(tg.ID)
						}
					})
				})
			})

			ui.Box().Style(s.Grow(1))

			ui.Button("AND").
				Style(s.Padding(3, 8), s.FontSize(11), s.Dynamic(func() s.Attr {
					if p.FilterMode.Get() == FilterAND {
						return s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
					}
					return s.Attr{}
				})).
				OnClick(func() {
					if p.OnSetMode != nil {
						p.OnSetMode(FilterAND)
					}
				})

			ui.Button("OR").
				Style(s.Padding(3, 8), s.FontSize(11), s.Dynamic(func() s.Attr {
					if p.FilterMode.Get() == FilterOR {
						return s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
					}
					return s.Attr{}
				})).
				OnClick(func() {
					if p.OnSetMode != nil {
						p.OnSetMode(FilterOR)
					}
				})

			ui.Button("Reset Filter").Style(s.Padding(3, 8), s.FontSize(11)).OnClick(func() {
				if p.OnReset != nil {
					p.OnReset()
				}
			})
		})
	}, nil)
}

func parseHexOrDefault(raw string) s.Color {
	c, err := s.ParseHex(raw)
	if err != nil {
		return s.RGB(37, 99, 235)
	}
	return c
}
