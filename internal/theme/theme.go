// Package theme mendefinisikan palet warna Light/Dark, metrik tipografi, dan
// bundle style bersama untuk Dokeenly App dengan kontras ramah baca (WCAG AA).
package theme

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// BreakpointWide adalah ambang lebar minimum (DIP) untuk menampilkan Detail Pane sebagai kolom ke-3.
const BreakpointWide float32 = 1024

// Light mengembalikan tema mode terang Dokeenly.
func Light() *ui.Theme {
	t := ui.LightTheme()
	t.Dark = false
	t.Background = s.RGB(248, 250, 252) // #F8FAFC
	t.Surface = s.RGB(255, 255, 255)    // #FFFFFF
	t.SurfaceHover = s.RGB(241, 245, 249)
	t.SurfacePressed = s.RGB(226, 232, 240)
	t.Border = s.RGB(226, 232, 240)    // #E2E8F0
	t.Text = s.RGB(15, 23, 42)         // #0F172A
	t.TextMuted = s.RGB(71, 85, 105)   // #475569 (AA >= 4.5:1)
	t.Accent = s.RGB(37, 99, 235)      // #2563EB (AA >= 4.5:1 vs putih)
	t.AccentHover = s.RGB(29, 78, 216) // #1D4ED8
	t.AccentPressed = s.RGB(30, 64, 175)
	t.AccentText = s.RGB(255, 255, 255)
	t.Focus = s.RGB(37, 99, 235)
	t.Danger = s.RGB(220, 38, 38)
	t.Warning = s.RGB(217, 119, 6)
	t.Success = s.RGB(22, 163, 74)
	t.Radius = 6
	t.FontSize = 14
	t.Spacing = 4
	return t
}

// Dark mengembalikan tema mode gelap Dokeenly.
func Dark() *ui.Theme {
	t := ui.DarkTheme()
	t.Dark = true
	t.Background = s.RGB(15, 23, 42)   // #0F172A
	t.Surface = s.RGB(30, 41, 59)      // #1E293B
	t.SurfaceHover = s.RGB(51, 65, 85) // #334155
	t.SurfacePressed = s.RGB(71, 85, 105)
	t.Border = s.RGB(51, 65, 85)       // #334155
	t.Text = s.RGB(248, 250, 252)      // #F8FAFC
	t.TextMuted = s.RGB(148, 163, 184) // #94A3B8 (AA >= 4.5:1)
	t.Accent = s.RGB(37, 99, 235)      // #2563EB
	t.AccentHover = s.RGB(59, 130, 246)
	t.AccentPressed = s.RGB(29, 78, 216)
	t.AccentText = s.RGB(255, 255, 255)
	t.Focus = s.RGB(96, 165, 250)
	t.Danger = s.RGB(248, 113, 113)
	t.Warning = s.RGB(251, 191, 36)
	t.Success = s.RGB(74, 222, 128)
	t.Radius = 6
	t.FontSize = 14
	t.Spacing = 4
	return t
}

// Apply menerapkan tema Light & Dark Dokeenly agar mengikuti preferensi sistem secara default.
func Apply(c *ui.Context) {
	c.SetThemes(Light(), Dark())
}

// Shared style bundles untuk konsistensi shell UI 3-kolom.
var (
	Shell = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.Palette.Background),
	)
	Sidebar = s.Of(
		s.Width(240),
		s.NoShrink(true),
		s.Height(s.Fill),
		s.Padding(16),
		s.Gap(16),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
	)
	MainPane = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
		s.Padding(24),
		s.Gap(12),
		s.Background(s.Palette.Background),
	)
	DetailPane = s.Of(
		s.Width(320),
		s.NoShrink(true),
		s.Height(s.Fill),
		s.Padding(20),
		s.Gap(12),
		s.Background(s.Palette.Surface),
		s.BorderWidth(0, 0, 0, 1),
		s.BorderColor(s.Palette.Border),
	)
	Card = s.Of(
		s.Padding(12),
		s.Gap(6),
		s.Radius(8),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	)
	BrandTitle = s.Of(
		s.FontSize(18),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
	)
	PageTitle = s.Of(
		s.FontSize(22),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
	)
	SectionLabel = s.Of(
		s.FontSize(11),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.TextMuted),
	)
	Body = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.Text),
	)
	Muted = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
	)
	Spacer = s.Of(s.Grow(1))
)
