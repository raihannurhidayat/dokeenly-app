package theme

import (
	"math"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// relativeLuminance menghitung luminansi relatif sRGB sesuai spesifikasi W3C WCAG 2.2.
func relativeLuminance(c s.Color) float64 {
	linearize := func(v uint8) float64 {
		norm := float64(v) / 255.0
		if norm <= 0.04045 {
			return norm / 12.92
		}
		return math.Pow((norm+0.055)/1.055, 2.4)
	}
	r := linearize(c.R)
	g := linearize(c.G)
	b := linearize(c.B)
	return 0.2126*r + 0.7152*g + 0.0722*b
}

func contrastRatio(fg, bg s.Color) float64 {
	l1 := relativeLuminance(fg)
	l2 := relativeLuminance(bg)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05)
}

func TestThemesMeetWCAG22AA(t *testing.T) {
	const minRatio = 4.5

	cases := []struct {
		name  string
		theme *ui.Theme
	}{
		{name: "Light", theme: Light()},
		{name: "Dark", theme: Dark()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pairs := []struct {
				label string
				fg    s.Color
				bg    s.Color
			}{
				{"Text/Background", tc.theme.Text, tc.theme.Background},
				{"Text/Surface", tc.theme.Text, tc.theme.Surface},
				{"TextMuted/Background", tc.theme.TextMuted, tc.theme.Background},
				{"TextMuted/Surface", tc.theme.TextMuted, tc.theme.Surface},
				{"AccentText/Accent", tc.theme.AccentText, tc.theme.Accent},
			}
			for _, p := range pairs {
				ratio := contrastRatio(p.fg, p.bg)
				if ratio < minRatio {
					t.Errorf("%s %s contrast ratio = %.3f (< %.1f)", tc.name, p.label, ratio, minRatio)
				}
			}
		})
	}
}
