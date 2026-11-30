package theme_test

import (
	"image/color"
	"math"
	"testing"

	"github.com/spechtlabs/unifi-cli/pkg/tui/theme"
)

// The minimum WCAG contrast ratios against the scheme's background that
// every built-in theme honors.
const (
	// minTextContrast is AAA for body text.
	minTextContrast = 7.0

	// minMutedContrast is AA for secondary text.
	minMutedContrast = 4.5

	// minAccentContrast is the AA threshold for large text and graphical
	// marks; it applies to the accents, the state tones and the series.
	minAccentContrast = 3.0

	// minSubtleContrast keeps placeholders and grid lines visible.
	minSubtleContrast = 2.0

	// minBorderContrast keeps borders distinguishable from the background.
	minBorderContrast = 1.3

	// minSurfaceTextContrast keeps text readable on raised surfaces.
	minSurfaceTextContrast = 4.5
)

// luminance returns the WCAG relative luminance of a color.
func luminance(value color.Color) float64 {
	red, green, blue, _ := value.RGBA()

	channel := func(component uint32) float64 {
		normalized := float64(component) / 0xFFFF
		if normalized <= 0.03928 {
			return normalized / 12.92
		}

		return math.Pow((normalized+0.055)/1.055, 2.4)
	}

	return 0.2126*channel(red) + 0.7152*channel(green) + 0.0722*channel(blue)
}

// contrast returns the WCAG contrast ratio of two colors, from 1 to 21.
func contrast(left, right color.Color) float64 {
	lighter, darker := luminance(left), luminance(right)
	if lighter < darker {
		lighter, darker = darker, lighter
	}

	return (lighter + 0.05) / (darker + 0.05)
}

func TestContrastHelper(t *testing.T) {
	t.Parallel()

	black, white := color.RGBA{A: 0xFF}, color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}

	if got := contrast(black, white); math.Abs(got-21) > 0.01 {
		t.Errorf("contrast(black, white) = %.2f, want 21", got)
	}

	if got := contrast(white, white); math.Abs(got-1) > 0.01 {
		t.Errorf("contrast(white, white) = %.2f, want 1", got)
	}
}

func TestBuiltinThemeContrast(t *testing.T) {
	t.Parallel()

	catalog := theme.Catalog{}

	for _, entry := range catalog.Entries() {
		for _, scheme := range schemes() {
			t.Run(entry.Name+"/"+string(scheme), func(t *testing.T) {
				t.Parallel()

				resolved, resolveErr := catalog.Resolve(entry.Name, scheme)
				if resolveErr != nil {
					t.Fatalf("resolve: %v", resolveErr)
				}

				colors := resolved.Colors

				checks := []struct {
					name    string
					color   color.Color
					minimum float64
				}{
					{name: "text", color: colors.Text, minimum: minTextContrast},
					{name: "muted", color: colors.Muted, minimum: minMutedContrast},
					{name: "subtle", color: colors.Subtle, minimum: minSubtleContrast},
					{name: "border", color: colors.Border, minimum: minBorderContrast},
					{name: "primary", color: colors.Primary, minimum: minAccentContrast},
					{name: "secondary", color: colors.Secondary, minimum: minAccentContrast},
					{name: "success", color: colors.Success, minimum: minAccentContrast},
					{name: "warning", color: colors.Warning, minimum: minAccentContrast},
					{name: "danger", color: colors.Danger, minimum: minAccentContrast},
					{name: "info", color: colors.Info, minimum: minAccentContrast},
				}

				for _, check := range checks {
					if got := contrast(check.color, colors.Background); got < check.minimum {
						t.Errorf("%s on background has contrast %.2f, want at least %.1f", check.name, got, check.minimum)
					}
				}

				for index, seriesColor := range colors.Series {
					if got := contrast(seriesColor, colors.Background); got < minAccentContrast {
						t.Errorf("series[%d] on background has contrast %.2f, want at least %.1f", index, got, minAccentContrast)
					}
				}

				if got := contrast(colors.Text, colors.Surface); got < minSurfaceTextContrast {
					t.Errorf("text on surface has contrast %.2f, want at least %.1f", got, minSurfaceTextContrast)
				}

				if contrast(colors.Surface, colors.Background) <= 1.0 {
					t.Errorf("surface is indistinguishable from the background")
				}

				// The hierarchy text > muted > subtle must hold, or secondary
				// marks would outweigh primary content.
				textContrast := contrast(colors.Text, colors.Background)
				mutedContrast := contrast(colors.Muted, colors.Background)
				subtleContrast := contrast(colors.Subtle, colors.Background)

				if textContrast <= mutedContrast || mutedContrast <= subtleContrast {
					t.Errorf("contrast hierarchy text %.2f > muted %.2f > subtle %.2f does not hold", textContrast, mutedContrast, subtleContrast)
				}
			})
		}
	}
}
