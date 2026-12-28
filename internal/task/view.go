package task

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ListOption adalah opsi List milik workspace aktif untuk dropdown Quick Add & Detail Pane.
type ListOption struct {
	ID      string
	Name    string
	IsInbox bool
}

// TagOption adalah opsi Tag milik workspace aktif untuk saran autocomplete.
type TagOption struct {
	ID    string
	Name  string
	Color string
}

// AreaProps menghubungkan area daftar Task / Trash / Search / Quick Add dengan shell utama.
type AreaProps struct {
	Tasks           *ui.Signal[[]TaskItem]
	TrashItems      *ui.Signal[[]TaskItem]
	SelectedTaskID  *ui.Signal[string]
	ShowTrash       *ui.Signal[bool]
	SearchQuery     *ui.Signal[string]
	SearchAllWS     *ui.Signal[bool]
	QuickAddOpen    *ui.Signal[bool]
	ListOptions     *ui.Signal[[]ListOption]
	TagOptions      *ui.Signal[[]TagOption]
	HeaderTitle     func() string
	HeaderSubtitle  func() string
	ShowWSBadge     func() bool
	DefaultListID   func() string
	TodayISO        func() string
	RenderFilterBar func()

	OnSelectTask      func(taskID string)
	OnQuickAdd        func(rawTitle, listID string, priority Priority, dueDate *string, extraTags []string) error
	OnToggleComplete  func(taskID string, completed bool) (CompletionSnapshot, error)
	OnUndoComplete    func(snap CompletionSnapshot) error
	OnSoftDelete      func(taskID string) error
	OnRestore         func(taskID string) error
	OnDeletePermanent func(taskID string) error
	OnEmptyTrash      func() error
	OnSearchChange    func(q string, allWS bool)
}

var (
	taskRowStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(10, 12),
		s.Radius(8),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Align(s.Center),
		s.Gap(10),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	taskRowSelectedStyle = s.Of(
		taskRowStyle,
		s.BorderColor(s.Palette.Accent),
	)
	metaBadgeStyle = s.Of(
		s.Padding(2, 6),
		s.Radius(6),
		s.FontSize(11),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.TextColor(s.Palette.TextMuted),
	)
	undoToastTimeout = 5 * time.Second
)

// RenderTaskArea merender header, pencarian, filter tag, inline add, daftar task, Trash view, dan modal Quick Add.
func RenderTaskArea(p AreaProps) {
	inlineDraft := ui.NewSignal("")
	inlineErr := ui.NewSignal("")

	qaTitle := ui.NewSignal("")
	qaListLabel := ui.NewSignal("")
	qaPriority := ui.NewSignal("Tidak Ada")
	qaDue := ui.NewSignal("")
	qaTags := ui.NewSignalFunc([]string(nil), nil)
	qaErr := ui.NewSignal("")

	confirmPurgeOpen := ui.NewSignal(false)
	purgeTarget := ui.NewSignalFunc(TaskItem{}, nil)
	confirmEmptyOpen := ui.NewSignal(false)

	listLabels := func() []string {
		opts := p.ListOptions.Get()
		out := make([]string, 0, len(opts))
		for _, o := range opts {
			out = append(out, o.Name)
		}
		return out
	}

	tagSuggestions := func() []string {
		opts := p.TagOptions.Get()
		out := make([]string, 0, len(opts))
		for _, o := range opts {
			out = append(out, o.Name)
		}
		return out
	}

	activeHashToken := ui.NewMemo(func() string {
		draft := inlineDraft.Get()
		idx := strings.LastIndex(draft, "#")
		if idx < 0 {
			return ""
		}
		if idx > 0 && draft[idx-1] != ' ' && draft[idx-1] != '\t' {
			return ""
		}
		tok := draft[idx+1:]
		if strings.ContainsAny(tok, " \t") {
			return ""
		}
		return strings.ToLower(tok)
	})

	hashMatches := func() []TagOption {
		tok := activeHashToken.Get()
		if tok == "" {
			return nil
		}
		var out []TagOption
		for _, o := range p.TagOptions.Get() {
			if strings.HasPrefix(strings.ToLower(o.Name), tok) {
				out = append(out, o)
				if len(out) >= 5 {
					break
				}
			}
		}
		return out
	}

	submitInline := func() {
		raw := strings.TrimSpace(inlineDraft.Peek())
		if raw == "" {
			return
		}
		listID := p.DefaultListID()
		if err := p.OnQuickAdd(raw, listID, PriorityNone, nil, nil); err != nil {
			inlineErr.Set(err.Error())
			return
		}
		inlineDraft.Set("")
		inlineErr.Set("")
	}

	openQuickAdd := func() {
		qaTitle.Set("")
		qaPriority.Set("Tidak Ada")
		qaDue.Set("")
		qaTags.Set(nil)
		qaErr.Set("")
		defID := p.DefaultListID()
		for _, o := range p.ListOptions.Peek() {
			if o.ID == defID {
				qaListLabel.Set(o.Name)
				break
			}
		}
		if qaListLabel.Peek() == "" && len(p.ListOptions.Peek()) > 0 {
			qaListLabel.Set(p.ListOptions.Peek()[0].Name)
		}
		p.QuickAddOpen.Set(true)
	}

	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(20, 24), s.Gap(12), s.Background(s.Palette.Background)).Children(func() {
		// Header + Search + Quick Add button
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(180), s.Gap(2)).Children(func() {
				ui.Text(p.HeaderTitle).Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
				ui.Text(p.HeaderSubtitle).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			})

			ui.Show(func() bool { return !p.ShowTrash.Get() }, func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.TextInput(p.SearchQuery).
						OnChange(func() {
							if p.OnSearchChange != nil {
								p.OnSearchChange(p.SearchQuery.Peek(), p.SearchAllWS.Peek())
							}
						}).
						Placeholder("Cari task...").
						Label("Cari task").
						Style(s.Width(190))

					ui.Checkbox(p.SearchAllWS, "Semua WS").OnChange(func() {
						if p.OnSearchChange != nil {
							p.OnSearchChange(p.SearchQuery.Peek(), p.SearchAllWS.Peek())
						}
					})

					ui.PrimaryButton("+ Task").OnClick(openQuickAdd)
				})
			}, func() {
				ui.Button("Kosongkan Sampah").
					Disabled(func() bool { return len(p.TrashItems.Get()) == 0 }).
					OnClick(func() { confirmEmptyOpen.Set(true) })
			})
		})

		// Filter Bar multi-tag (jika ada tag terpilih)
		ui.Show(func() bool { return !p.ShowTrash.Get() }, func() {
			if p.RenderFilterBar != nil {
				p.RenderFilterBar()
			}
		}, nil)

		// Inline Add Bar (hanya tampil pada tampilan non-Trash)
		ui.Show(func() bool { return !p.ShowTrash.Get() }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.TextInput(inlineDraft).
						OnSubmit(submitInline).
						Placeholder("Tambah task cepat... gunakan #tag untuk memberi label").
						Label("Tambah task cepat").
						Style(s.Grow(1))
					ui.Button("Tambah").OnClick(submitInline)
				})

				ui.Show(func() bool { return len(hashMatches()) > 0 }, func() {
					ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
						ui.For(hashMatches, func(o TagOption) string { return o.ID }, func(o TagOption) {
							ui.Button("#"+o.Name).
								Style(s.Padding(2, 8), s.FontSize(11)).
								OnClick(func() {
									cur := inlineDraft.Peek()
									if idx := strings.LastIndex(cur, "#"); idx >= 0 {
										inlineDraft.Set(cur[:idx] + "#" + o.Name + " ")
									}
								})
						})
					})
				}, nil)

				ui.Show(func() bool { return inlineErr.Get() != "" }, func() {
					ui.Text(inlineErr).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
				}, nil)
			})
		}, nil)

		// Konten Utama: Daftar Task atau Trash
		ui.Show(func() bool { return p.ShowTrash.Get() }, func() {
			renderTrashList(p, func(it TaskItem) {
				purgeTarget.Set(it)
				confirmPurgeOpen.Set(true)
			})
		}, func() {
			ui.Show(func() bool { return len(p.Tasks.Get()) == 0 }, func() {
				ui.Column().Style(s.Padding(16), s.Gap(6), s.Radius(8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
					ui.Text("Belum ada tugas di tampilan ini").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
					ui.Text("Tambahkan task lewat kolom di atas atau tekan Ctrl+N untuk Quick Add.").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				})
			}, func() {
				ui.Box().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
					ui.List(p.Tasks, func(it TaskItem) string { return it.ID }, func(it TaskItem, _ ui.ListRow) {
						doneSig := ui.NewSignal(it.IsCompleted)
						isSelected := func() bool { return p.SelectedTaskID.Get() == it.ID }
						isOverdue := it.DueDate != nil && !it.IsCompleted && *it.DueDate < p.TodayISO()

						ui.Row().
							Style(s.Dynamic(func() s.Attr {
								if isSelected() {
									return taskRowSelectedStyle
								}
								return taskRowStyle
							})).
							OnClick(func() {
								if p.OnSelectTask != nil {
									p.OnSelectTask(it.ID)
								}
							}).
							Children(func() {
								ui.Checkbox(doneSig, "").OnChange(func() {
									target := doneSig.Peek()
									ctx := ui.Current()
									snap, err := p.OnToggleComplete(it.ID, target)
									if err != nil {
										doneSig.Set(!target)
										ctx.AddToast(ui.Toast{Title: "Gagal memperbarui task", Description: err.Error(), Type: "error"})
										return
									}
									msg := "Tugas ditandai selesai"
									if !target {
										msg = "Tugas dibuka kembali"
									}
									ctx.AddToast(ui.Toast{
										Title:   msg,
										Action:  "Undo",
										Timeout: undoToastTimeout,
										OnAction: func() {
											if p.OnUndoComplete != nil {
												_ = p.OnUndoComplete(snap)
											}
										},
									})
								})

								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
									ui.Text(it.Title).Style(
										s.FontSize(14),
										s.Dynamic(func() s.Attr {
											if it.IsCompleted {
												return s.TextColor(s.Palette.TextMuted)
											}
											return s.TextColor(s.Palette.Text)
										}),
									)

									ui.Row().Style(s.Gap(6), s.Wrap(true), s.Align(s.Center)).Children(func() {
										if it.Priority != PriorityNone && it.Priority != "" {
											ui.Text(priorityLabel(it.Priority)).Style(metaBadgeStyle, s.TextColor(priorityColor(it.Priority)))
										}
										if it.DueDate != nil {
											dueStyle := metaBadgeStyle
											if isOverdue {
												dueStyle = s.Of(metaBadgeStyle, s.TextColor(s.Palette.Danger), s.BorderColor(s.Palette.Danger))
											}
											label := *it.DueDate
											if it.DueTime != nil && *it.DueTime != "" {
												label += " " + *it.DueTime
											}
											ui.Text(label).Style(dueStyle)
										}
										if it.SubtaskTotal > 0 {
											ui.Text(fmt.Sprintf("%d/%d", it.SubtaskDone, it.SubtaskTotal)).Style(metaBadgeStyle)
										}
										for _, tg := range it.Tags {
											tItem := tg
											ui.Row().Style(
												s.Padding(1, 6), s.Radius(99), s.Align(s.Center), s.Gap(4),
												s.Background(s.Palette.Background),
												s.BorderWidth(1), s.BorderColor(s.Palette.Border),
											).Children(func() {
												ui.Box().Style(s.Of(s.Width(6), s.Height(6), s.Radius(99)), s.Background(parseHexColor(tItem.Color)))
												ui.Text("#"+tItem.Name).Style(s.FontSize(11), s.TextColor(s.Palette.Text))
											})
										}
										ui.Show(func() bool { return p.ShowWSBadge() || p.SearchAllWS.Get() && strings.TrimSpace(p.SearchQuery.Get()) != "" }, func() {
											ui.Text(it.WorkspaceName).Style(
												s.Padding(1, 7), s.Radius(99), s.FontSize(10), s.FontWeight(s.Bold),
												s.Background(parseHexColor(it.WorkspaceColor)),
												s.TextColor(s.RGB(255, 255, 255)),
											)
										}, nil)
									})
								})

								ui.Button("Hapus").
									Style(s.Padding(3, 8), s.FontSize(11)).
									OnClick(func() {
										ctx := ui.Current()
										if err := p.OnSoftDelete(it.ID); err != nil {
											ctx.AddToast(ui.Toast{Title: "Gagal menghapus task", Description: err.Error(), Type: "error"})
											return
										}
										ctx.AddToast(ui.Toast{
											Title:   "Task dipindahkan ke Sampah",
											Action:  "Undo",
											Timeout: undoToastTimeout,
											OnAction: func() {
												if p.OnRestore != nil {
													_ = p.OnRestore(it.ID)
												}
											},
										})
									})
							})
					})
				})
			})
		})
	})

	// Modal Quick Add
	ui.Dialog(p.QuickAddOpen, func(panel ui.Element) {
		panel.Style(s.Width(420), s.Padding(20), s.Gap(12))
		ui.Text("Quick Add Task").Style(s.FontSize(16), s.FontWeight(s.Bold))

		submitQA := func() {
			targetListID := p.DefaultListID()
			for _, o := range p.ListOptions.Peek() {
				if o.Name == qaListLabel.Peek() {
					targetListID = o.ID
					break
				}
			}
			var due *string
			if d := strings.TrimSpace(qaDue.Peek()); d != "" {
				due = &d
			}
			if err := p.OnQuickAdd(qaTitle.Peek(), targetListID, priorityFromLabel(qaPriority.Peek()), due, qaTags.Peek()); err != nil {
				qaErr.Set(err.Error())
				return
			}
			p.QuickAddOpen.Set(false)
		}

		ui.TextInput(qaTitle).OnSubmit(submitQA).Label("Judul Task").Placeholder("Mis. Kumpul laporan #uts")

		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text("List Tujuan").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				ui.Select(qaListLabel, listLabels).Label("List Tujuan")
			})
			ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
				ui.Text("Prioritas").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				ui.Select(qaPriority, []string{"Tidak Ada", "Rendah", "Sedang", "Tinggi"}).Label("Prioritas")
			})
		})

		ui.TextInput(qaDue).Label("Tenggat Tanggal (opsional, YYYY-MM-DD)").Placeholder("2026-12-31")
		ui.TokenField(qaTags, tagSuggestions).Label("Tags").Placeholder("Ketik tag lalu Enter...")

		ui.Show(func() bool { return qaErr.Get() != "" }, func() {
			ui.Text(qaErr).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
		}, nil)

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Batal").OnClick(func() { p.QuickAddOpen.Set(false) })
			ui.PrimaryButton("Simpan Task").OnClick(submitQA)
		})
	})

	// Konfirmasi Hapus Permanen 1 task di Sampah
	ui.Dialog(confirmPurgeOpen, func(panel ui.Element) {
		panel.Style(s.Width(360), s.Padding(20), s.Gap(12))
		ui.Text("Hapus Permanen?").Style(s.FontSize(16), s.FontWeight(s.Bold))
		ui.Text(func() string {
			return fmt.Sprintf("Task %q akan dihapus permanen dan tidak dapat dipulihkan.", purgeTarget.Get().Title)
		}).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Batal").OnClick(func() { confirmPurgeOpen.Set(false) })
			ui.PrimaryButton("Hapus Permanen").OnClick(func() {
				if p.OnDeletePermanent != nil {
					_ = p.OnDeletePermanent(purgeTarget.Peek().ID)
				}
				confirmPurgeOpen.Set(false)
			})
		})
	})

	// Konfirmasi Kosongkan Sampah
	ui.Dialog(confirmEmptyOpen, func(panel ui.Element) {
		panel.Style(s.Width(360), s.Padding(20), s.Gap(12))
		ui.Text("Kosongkan Sampah?").Style(s.FontSize(16), s.FontWeight(s.Bold))
		ui.Text("Seluruh task di Sampah workspace ini akan dihapus secara permanen.").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("Batal").OnClick(func() { confirmEmptyOpen.Set(false) })
			ui.PrimaryButton("Kosongkan").OnClick(func() {
				if p.OnEmptyTrash != nil {
					_ = p.OnEmptyTrash()
				}
				confirmEmptyOpen.Set(false)
			})
		})
	})
}

func renderTrashList(p AreaProps, onAskPurge func(it TaskItem)) {
	ui.Show(func() bool { return len(p.TrashItems.Get()) == 0 }, func() {
		ui.Column().Style(s.Padding(16), s.Gap(6), s.Radius(8), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
			ui.Text("Sampah kosong").Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			ui.Text("Task yang Anda hapus akan tampil sementara di sini sebelum dihapus permanen.").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		})
	}, func() {
		ui.Box().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			ui.List(p.TrashItems, func(it TaskItem) string { return it.ID }, func(it TaskItem, _ ui.ListRow) {
				ui.Row().Style(taskRowStyle).Children(func() {
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(it.Title).Style(s.FontSize(14), s.TextColor(s.Palette.Text))
						ui.Text("Dari list: "+it.ListName).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
					ui.Button("Pulihkan").OnClick(func() {
						if p.OnRestore != nil {
							_ = p.OnRestore(it.ID)
						}
					})
					ui.Button("Hapus Permanen").OnClick(func() { onAskPurge(it) })
				})
			})
		})
	})
}

func priorityLabel(p Priority) string {
	switch p {
	case PriorityLow:
		return "Rendah"
	case PriorityMedium:
		return "Sedang"
	case PriorityHigh:
		return "Tinggi"
	default:
		return "Tidak Ada"
	}
}

func priorityFromLabel(l string) Priority {
	switch l {
	case "Rendah":
		return PriorityLow
	case "Sedang":
		return PriorityMedium
	case "Tinggi":
		return PriorityHigh
	default:
		return PriorityNone
	}
}

func priorityColor(p Priority) s.Color {
	switch p {
	case PriorityHigh:
		return s.RGB(220, 38, 38)
	case PriorityMedium:
		return s.RGB(217, 119, 6)
	case PriorityLow:
		return s.RGB(37, 99, 235)
	default:
		return s.Palette.TextMuted
	}
}

func parseHexColor(raw string) s.Color {
	c, err := s.ParseHex(raw)
	if err != nil {
		return s.RGB(37, 99, 235)
	}
	return c
}
