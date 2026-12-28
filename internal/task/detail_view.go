package task

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// DetailProps menghubungkan Task Detail Pane (split column atau overlay drawer) dengan shell.
type DetailProps struct {
	SelectedTask *ui.Signal[*TaskItem]
	Subtasks     *ui.Signal[[]Subtask]
	ListOptions  *ui.Signal[[]ListOption]
	TagOptions   *ui.Signal[[]TagOption]
	Wide         func() bool

	OnClose          func()
	OnSave           func(taskID string, patch UpdatePatch, tagNames []string) error
	OnToggleComplete func(taskID string, completed bool) (CompletionSnapshot, error)
	OnUndoComplete   func(snap CompletionSnapshot) error
	OnSoftDelete     func(taskID string) error
	OnRestore        func(taskID string) error
	OnStartPomodoro  func(taskID, title string)

	OnAddSubtask     func(taskID, title string) error
	OnToggleSubtask  func(st Subtask, completed bool) error
	OnRenameSubtask  func(st Subtask, title string) error
	OnReorderSubtask func(taskID, subtaskID, prevRank, nextRank string) error
	OnDeleteSubtask  func(taskID, subtaskID string) error
}

// SafeMarkdownOptions membangun konfigurasi markdown.Options yang hanya mengizinkan
// tautan http dan https; skema berbahaya diblokir dan dilaporkan lewat onBlocked.
func SafeMarkdownOptions(onBlocked func(rawURL string)) *markdown.Options {
	return &markdown.Options{
		PreserveLineBreaks: true,
		OnLink: func(raw string) bool {
			u, err := url.Parse(strings.TrimSpace(raw))
			if err != nil {
				if onBlocked != nil {
					onBlocked(raw)
				}
				return true
			}
			scheme := strings.ToLower(u.Scheme)
			if scheme == "http" || scheme == "https" {
				return false
			}
			if onBlocked != nil {
				onBlocked(raw)
			}
			return true
		},
	}
}

// RenderDetailPane merender Detail Pane sebagai kolom ke-3 (lebar >= 1024) atau overlay drawer (< 1024).
func RenderDetailPane(p DetailProps) {
	// Draft sinyal yang disinkronkan ketika task terpilih berubah.
	draftID := ui.NewSignal("")
	draftTitle := ui.NewSignal("")
	draftDesc := ui.NewSignal("")
	draftListLabel := ui.NewSignal("")
	draftPriority := ui.NewSignal("Tidak Ada")
	draftHasDue := ui.NewSignal(false)
	draftDue := ui.NewSignal(time.Now())
	draftDueTime := ui.NewSignal("")
	draftTags := ui.NewSignalFunc([]string(nil), nil)
	draftDone := ui.NewSignal(false)
	draftErr := ui.NewSignal("")

	previewMode := ui.NewSignal(false)
	newSubtask := ui.NewSignal("")

	syncFromTask := func(it *TaskItem) {
		if it == nil {
			draftID.Set("")
			return
		}
		draftID.Set(it.ID)
		draftTitle.Set(it.Title)
		draftDesc.Set(it.DescriptionMD)
		draftPriority.Set(priorityLabel(it.Priority))
		draftDone.Set(it.IsCompleted)
		draftErr.Set("")

		listName := it.ListName
		for _, o := range p.ListOptions.Peek() {
			if o.ID == it.ListID {
				listName = o.Name
				break
			}
		}
		draftListLabel.Set(listName)

		if it.DueDate != nil && *it.DueDate != "" {
			if parsed, err := time.ParseInLocation("2006-01-02", *it.DueDate, time.Local); err == nil {
				draftDue.Set(parsed)
				draftHasDue.Set(true)
			} else {
				draftHasDue.Set(false)
			}
		} else {
			draftHasDue.Set(false)
		}
		if it.DueTime != nil {
			draftDueTime.Set(*it.DueTime)
		} else {
			draftDueTime.Set("")
		}

		names := make([]string, 0, len(it.Tags))
		for _, tg := range it.Tags {
			names = append(names, tg.Name)
		}
		draftTags.Set(names)
	}

	ui.Watch(func() string {
		it := p.SelectedTask.Get()
		if it == nil {
			return ""
		}
		return it.ID + "|" + it.UpdatedAt
	}, func(_, _ string) {
		syncFromTask(p.SelectedTask.Peek())
	})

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

	subtaskProgress := ui.NewMemo(func() string {
		list := p.Subtasks.Get()
		done := 0
		for _, st := range list {
			if st.IsCompleted {
				done++
			}
		}
		return fmt.Sprintf("%d/%d", done, len(list))
	})

	saveChanges := func() {
		id := draftID.Peek()
		if id == "" || p.OnSave == nil {
			return
		}
		listID := ""
		for _, o := range p.ListOptions.Peek() {
			if o.Name == draftListLabel.Peek() {
				listID = o.ID
				break
			}
		}
		var dueDate *string
		if draftHasDue.Peek() {
			d := draftDue.Peek().Format("2006-01-02")
			dueDate = &d
		}
		var dueTime *string
		if tm := strings.TrimSpace(draftDueTime.Peek()); tm != "" {
			dueTime = &tm
		}
		patch := UpdatePatch{
			ListID:        listID,
			Title:         draftTitle.Peek(),
			DescriptionMD: draftDesc.Peek(),
			Priority:      priorityFromLabel(draftPriority.Peek()),
			DueDate:       dueDate,
			DueTime:       dueTime,
		}
		if err := p.OnSave(id, patch, draftTags.Peek()); err != nil {
			draftErr.Set(err.Error())
			return
		}
		draftErr.Set("")
		ui.Current().AddToast(ui.Toast{Title: "Perubahan task disimpan"})
	}

	mdOpts := SafeMarkdownOptions(func(blocked string) {
		ui.Current().AddToast(ui.Toast{
			Title:       "Tautan diblokir",
			Description: fmt.Sprintf("Hanya tautan http/https yang diizinkan (%s).", blocked),
			Type:        "error",
		})
	})

	renderContent := func() {
		ui.Show(func() bool { return p.SelectedTask.Get() == nil }, func() {
			ui.Column().Style(s.Padding(20), s.Gap(8)).Children(func() {
				ui.Text("DETAIL TASK").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
				ui.Text("Pilih task untuk mengedit catatan Markdown, subtask, tenggat waktu, dan multi-tag.").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			})
		}, func() {
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
					// Header aksi Detail Pane
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Checkbox(draftDone, "").OnChange(func() {
							id := draftID.Peek()
							target := draftDone.Peek()
							ctx := ui.Current()
							snap, err := p.OnToggleComplete(id, target)
							if err != nil {
								draftDone.Set(!target)
								return
							}
							ctx.AddToast(ui.Toast{
								Title:   "Status tugas diperbarui",
								Action:  "Undo",
								Timeout: undoToastTimeout,
								OnAction: func() {
									if p.OnUndoComplete != nil {
										_ = p.OnUndoComplete(snap)
									}
								},
							})
						})

						ui.Button("Mulai Pomodoro").
							Style(s.Padding(4, 8), s.FontSize(12)).
							OnClick(func() {
								if p.OnStartPomodoro != nil {
									p.OnStartPomodoro(draftID.Peek(), draftTitle.Peek())
								}
							})

						ui.Box().Style(s.Grow(1))

						ui.Button("Hapus").
							Style(s.Padding(4, 8), s.FontSize(12)).
							OnClick(func() {
								id := draftID.Peek()
								ctx := ui.Current()
								if err := p.OnSoftDelete(id); err != nil {
									draftErr.Set(err.Error())
									return
								}
								ctx.AddToast(ui.Toast{
									Title:   "Task dipindahkan ke Sampah",
									Action:  "Undo",
									Timeout: undoToastTimeout,
									OnAction: func() {
										if p.OnRestore != nil {
											_ = p.OnRestore(id)
										}
									},
								})
							})

						ui.Button("×").
							Style(s.Padding(4, 8)).
							OnClick(func() {
								if p.OnClose != nil {
									p.OnClose()
								}
							})
					})

					// Judul task
					ui.TextInput(draftTitle).Label("Judul Task").Placeholder("Judul task")

					// List tujuan & Prioritas
					ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
							ui.Text("List").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							ui.Select(draftListLabel, listLabels).Label("List Tujuan")
						})
						ui.Column().Style(s.Grow(1), s.Gap(4)).Children(func() {
							ui.Text("Prioritas").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
							ui.Select(draftPriority, []string{"Tidak Ada", "Rendah", "Sedang", "Tinggi"}).Label("Prioritas")
						})
					})

					// Tenggat tanggal (ui.DateInput) & waktu opsional
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Checkbox(draftHasDue, "Tenggat tanggal")
							ui.Show(func() bool { return draftHasDue.Get() }, func() {
								ui.DateInput(draftDue)
							}, nil)
						})
						ui.TextInput(draftDueTime).Label("Waktu (opsional, HH:mm)").Placeholder("14:30")
					})

					// Multi-tag (ui.TokenField)
					ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
						ui.Text("Tags").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
						ui.TokenField(draftTags, tagSuggestions).Label("Tags Task").Placeholder("Tambah tag...")
					})

					// Catatan Markdown: Edit <-> Pratinjau aman GPU
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
							ui.Text("Catatan (Markdown)").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Grow(1))
							ui.Button("Edit").
								Style(s.Padding(2, 8), s.FontSize(11), s.Dynamic(func() s.Attr {
									if !previewMode.Get() {
										return s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
									}
									return s.Attr{}
								})).
								OnClick(func() { previewMode.Set(false) })
							ui.Button("Pratinjau").
								Style(s.Padding(2, 8), s.FontSize(11), s.Dynamic(func() s.Attr {
									if previewMode.Get() {
										return s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
									}
									return s.Attr{}
								})).
								OnClick(func() { previewMode.Set(true) })
						})

						ui.Show(func() bool { return previewMode.Get() }, func() {
							ui.Box().Style(
								s.Width(s.Fill), s.MinHeight(120), s.Padding(10), s.Radius(6),
								s.Background(s.Palette.Background),
								s.BorderWidth(1), s.BorderColor(s.Palette.Border),
							).Children(func() {
								markdown.View(draftDesc, mdOpts)
							})
						}, func() {
							ui.TextArea(draftDesc).
								Lines(5, 12).
								Placeholder("Tulis catatan dalam format Markdown...")
						})
					})

					ui.Show(func() bool { return draftErr.Get() != "" }, func() {
						ui.Text(draftErr).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
					}, nil)

					ui.PrimaryButton("Simpan Perubahan").Style(s.Width(s.Fill)).OnClick(saveChanges)

					ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(s.Palette.Border), s.Margin(4, 0))

					// Subtask / Checklist 1 level
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
							ui.Text("SUBTASK").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Grow(1))
							ui.Text(subtaskProgress).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						})

						addSub := func() {
							txt := strings.TrimSpace(newSubtask.Peek())
							if txt == "" || p.OnAddSubtask == nil {
								return
							}
							if err := p.OnAddSubtask(draftID.Peek(), txt); err != nil {
								draftErr.Set(err.Error())
								return
							}
							newSubtask.Set("")
						}

						ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.TextInput(newSubtask).OnSubmit(addSub).Placeholder("+ Tambah subtask").Label("Subtask baru").Style(s.Grow(1))
							ui.Button("Tambah").OnClick(addSub)
						})

						ui.For(p.Subtasks, func(st Subtask) string { return st.ID }, func(st Subtask) {
							doneSig := ui.NewSignal(st.IsCompleted)
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Checkbox(doneSig, st.Title).OnChange(func() {
									if p.OnToggleSubtask != nil {
										_ = p.OnToggleSubtask(st, doneSig.Peek())
									}
								})
								ui.Box().Style(s.Grow(1))
								ui.Button("×").Style(s.Padding(0, 5), s.FontSize(11)).OnClick(func() {
									if p.OnDeleteSubtask != nil {
										_ = p.OnDeleteSubtask(st.TaskID, st.ID)
									}
								})
							})
						})
					})
				})
			})
		})
	}

	// Layout lebar (>= 1024 DIP): kolom ke-3 permanen.
	ui.Show(p.Wide, func() {
		ui.Column().Style(
			s.Width(340), s.NoShrink(true), s.Height(s.Fill),
			s.Background(s.Palette.Surface),
			s.BorderWidth(0, 0, 0, 1), s.BorderColor(s.Palette.Border),
		).Children(renderContent)
	}, func() {
		// Layout sempit (< 1024 DIP): overlay drawer di sisi kanan ketika ada task terpilih.
		ui.Show(func() bool { return p.SelectedTask.Get() != nil }, func() {
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.ZIndex(20),
				s.Background(s.RGBA(0, 0, 0, 0.32)),
			).OnClick(func() {
				if p.OnClose != nil {
					p.OnClose()
				}
			})
			ui.Column().Style(
				s.Position(s.Absolute), s.Top(0), s.Right(0), s.Bottom(0), s.ZIndex(21),
				s.Width(340), s.MaxWidth(360),
				s.Background(s.Palette.Surface),
				s.BorderWidth(0, 0, 0, 1), s.BorderColor(s.Palette.Border),
			).Children(renderContent)
		}, nil)
	})
}
