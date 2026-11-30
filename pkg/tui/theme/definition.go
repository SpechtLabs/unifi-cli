package theme

import (
	"fmt"
	"image/color"
	"maps"
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"
	"go.yaml.in/yaml/v3"
)

// KindTheme is the kind of a theme file.
const KindTheme = "Theme"

// paletteReference is the prefix of a token value that names a palette entry,
// as in "p:blue".
const paletteReference = "p:"

// Definition is the content of a theme file.
type Definition struct {
	// APIVersion is the file format version, "unifi.specht-labs.de/v1alpha1".
	APIVersion string `json:"apiVersion,omitempty" yaml:"apiVersion,omitempty" jsonschema_description:"File format version: unifi.specht-labs.de/v1alpha1."`

	// Kind is always "Theme".
	Kind string `json:"kind,omitempty" yaml:"kind,omitempty" jsonschema:"enum=Theme" jsonschema_description:"Always Theme."`

	// Name is the theme's name. It defaults to the file name.
	Name string `json:"name,omitempty" yaml:"name,omitempty" jsonschema_description:"Name of the theme. Defaults to the file name without its extension."`

	// Description is a one-line description shown by `unifi theme get`.
	Description string `json:"description,omitempty" yaml:"description,omitempty" jsonschema_description:"One-line description shown by unifi theme get."`

	// Extends names a theme whose values this theme inherits. Only the
	// tokens set here override it.
	Extends string `json:"extends,omitempty" yaml:"extends,omitempty" jsonschema_description:"Theme whose values this theme inherits: a built-in theme or another file in the themes directory. Only what is set here overrides it."`

	// Palette names colors (as #RRGGBB) that tokens reference as "p:<name>".
	Palette map[string]string `json:"palette,omitempty" yaml:"palette,omitempty" jsonschema_description:"Named colors as #RRGGBB. Tokens reference them as p:<name>."`

	// Border is the border style: rounded, square, thick, double or ascii.
	Border string `json:"border,omitempty" yaml:"border,omitempty" jsonschema:"enum=rounded,enum=square,enum=thick,enum=double,enum=ascii" jsonschema_description:"Border style of panels."`

	// Glyphs is the glyph set: unicode or ascii.
	Glyphs string `json:"glyphs,omitempty" yaml:"glyphs,omitempty" jsonschema:"enum=unicode,enum=ascii" jsonschema_description:"Glyph set for marks, arrows and charts. ascii suits terminals and fonts without Unicode symbols."`

	// Dark maps the tokens for dark terminals.
	Dark TokenDefinition `json:"dark,omitempty" yaml:"dark,omitempty" jsonschema_description:"Tokens for terminals with a dark background."`

	// Light maps the tokens for light terminals.
	Light TokenDefinition `json:"light,omitempty" yaml:"light,omitempty" jsonschema_description:"Tokens for terminals with a light background."`
}

// TokenDefinition maps the semantic tokens of one scheme. Every value is a
// #RRGGBB color or a palette reference "p:<name>".
type TokenDefinition struct {
	// Background is the terminal background the scheme is designed for.
	Background string `json:"background,omitempty" yaml:"background,omitempty" jsonschema_description:"Terminal background the scheme is designed for, as #RRGGBB or p:<name>. It is only painted where a component needs an explicit fill."`

	// Surface is the fill of raised elements.
	Surface string `json:"surface,omitempty" yaml:"surface,omitempty" jsonschema_description:"Fill of raised elements such as selected rows, as #RRGGBB or p:<name>."`

	// Border is the color of borders and rules.
	Border string `json:"border,omitempty" yaml:"border,omitempty" jsonschema_description:"Color of borders and rules, as #RRGGBB or p:<name>."`

	// Text is the primary text color.
	Text string `json:"text,omitempty" yaml:"text,omitempty" jsonschema_description:"Primary text color, as #RRGGBB or p:<name>."`

	// Muted is the color of secondary text.
	Muted string `json:"muted,omitempty" yaml:"muted,omitempty" jsonschema_description:"Color of secondary text such as labels and headers, as #RRGGBB or p:<name>."`

	// Subtle is the color of the least important marks.
	Subtle string `json:"subtle,omitempty" yaml:"subtle,omitempty" jsonschema_description:"Color of the least important marks such as placeholders, as #RRGGBB or p:<name>."`

	// Primary is the brand color.
	Primary string `json:"primary,omitempty" yaml:"primary,omitempty" jsonschema_description:"Brand and accent color, as #RRGGBB or p:<name>."`

	// Secondary is the second accent.
	Secondary string `json:"secondary,omitempty" yaml:"secondary,omitempty" jsonschema_description:"Second accent color, as #RRGGBB or p:<name>."`

	// Success marks healthy state.
	Success string `json:"success,omitempty" yaml:"success,omitempty" jsonschema_description:"Color of healthy state, as #RRGGBB or p:<name>."`

	// Warning marks degraded state.
	Warning string `json:"warning,omitempty" yaml:"warning,omitempty" jsonschema_description:"Color of degraded state, as #RRGGBB or p:<name>."`

	// Danger marks failed state.
	Danger string `json:"danger,omitempty" yaml:"danger,omitempty" jsonschema_description:"Color of failed state, as #RRGGBB or p:<name>."`

	// Info marks neutral highlights.
	Info string `json:"info,omitempty" yaml:"info,omitempty" jsonschema_description:"Color of neutral highlights, as #RRGGBB or p:<name>."`

	// Series is the ordered palette for chart series.
	Series []string `json:"series,omitempty" yaml:"series,omitempty" jsonschema_description:"Ordered colors of chart series, each as #RRGGBB or p:<name>."`
}

// Parse decodes a theme file. Unknown fields are an error so that a typo in a
// token name is reported instead of silently ignored.
func Parse(data []byte) (Definition, humane.Error) {
	var definition Definition

	decoder := yaml.NewDecoder(strings.NewReader(string(data)))
	decoder.KnownFields(true)

	if decodeErr := decoder.Decode(&definition); decodeErr != nil {
		return Definition{}, humane.Wrap(decodeErr, "The theme file could not be parsed.",
			"Check the file against the theme schema: `unifi config schema theme`.",
			"Compare it with a built-in theme: `unifi theme get unifi --output yaml`.")
	}

	return definition, nil
}

// merge returns base overridden by every value set in definition.
func (definition Definition) merge(base Definition) Definition {
	merged := base
	merged.APIVersion, merged.Kind, merged.Extends = definition.APIVersion, definition.Kind, ""
	merged.Name, merged.Description = definition.Name, definition.Description

	merged.Palette = map[string]string{}
	maps.Copy(merged.Palette, base.Palette)
	maps.Copy(merged.Palette, definition.Palette)

	if definition.Border != "" {
		merged.Border = definition.Border
	}

	if definition.Glyphs != "" {
		merged.Glyphs = definition.Glyphs
	}

	merged.Dark = definition.Dark.merge(base.Dark)
	merged.Light = definition.Light.merge(base.Light)

	return merged
}

// merge returns base overridden by every token set in tokens.
func (tokens TokenDefinition) merge(base TokenDefinition) TokenDefinition {
	merged := base
	pairs := []struct {
		target *string
		value  string
	}{
		{&merged.Background, tokens.Background}, {&merged.Surface, tokens.Surface},
		{&merged.Border, tokens.Border}, {&merged.Text, tokens.Text},
		{&merged.Muted, tokens.Muted}, {&merged.Subtle, tokens.Subtle},
		{&merged.Primary, tokens.Primary}, {&merged.Secondary, tokens.Secondary},
		{&merged.Success, tokens.Success}, {&merged.Warning, tokens.Warning},
		{&merged.Danger, tokens.Danger}, {&merged.Info, tokens.Info},
	}

	for _, pair := range pairs {
		if pair.value != "" {
			*pair.target = pair.value
		}
	}

	if len(tokens.Series) > 0 {
		merged.Series = tokens.Series
	}

	return merged
}

// Resolve turns the definition into a Theme for a scheme. Tokens the
// definition leaves empty fall back to the default theme's values, so a
// partial theme file is always renderable.
func (definition Definition) Resolve(scheme Scheme) (Theme, humane.Error) {
	fallback := Default(scheme)

	tokens := definition.Dark
	if scheme == Light {
		tokens = definition.Light
	}

	resolved := Theme{
		Name:   definition.Name,
		Scheme: scheme,
		Colors: fallback.Colors,
		Border: borderFor(definition.Border),
		Glyphs: GlyphsFor(GlyphSet(definition.Glyphs)),
	}

	pairs := []struct {
		name   string
		value  string
		target *color.Color
	}{
		{"background", tokens.Background, &resolved.Colors.Background},
		{"surface", tokens.Surface, &resolved.Colors.Surface},
		{"border", tokens.Border, &resolved.Colors.Border},
		{"text", tokens.Text, &resolved.Colors.Text},
		{"muted", tokens.Muted, &resolved.Colors.Muted},
		{"subtle", tokens.Subtle, &resolved.Colors.Subtle},
		{"primary", tokens.Primary, &resolved.Colors.Primary},
		{"secondary", tokens.Secondary, &resolved.Colors.Secondary},
		{"success", tokens.Success, &resolved.Colors.Success},
		{"warning", tokens.Warning, &resolved.Colors.Warning},
		{"danger", tokens.Danger, &resolved.Colors.Danger},
		{"info", tokens.Info, &resolved.Colors.Info},
	}

	for _, pair := range pairs {
		if pair.value == "" {
			continue
		}

		resolvedColor, colorErr := definition.color(pair.name, pair.value)
		if colorErr != nil {
			return Theme{}, colorErr
		}

		*pair.target = resolvedColor
	}

	if len(tokens.Series) > 0 {
		series := make([]color.Color, 0, len(tokens.Series))
		for index, value := range tokens.Series {
			resolvedColor, colorErr := definition.color(fmt.Sprintf("series[%d]", index), value)
			if colorErr != nil {
				return Theme{}, colorErr
			}

			series = append(series, resolvedColor)
		}

		resolved.Colors.Series = series
	}

	return resolved, nil
}

// color resolves one token value, following a palette reference.
func (definition Definition) color(token, value string) (color.Color, humane.Error) {
	if name, isReference := strings.CutPrefix(value, paletteReference); isReference {
		paletteValue, found := definition.Palette[name]
		if !found {
			return nil, humane.New(
				fmt.Sprintf("Theme %q sets %q to the palette color %q, which the palette does not define.", definition.Name, token, name),
				fmt.Sprintf("Add %q to the theme's `palette`, or set the token to a #RRGGBB color.", name))
		}

		value = paletteValue
	}

	if !hexColor.MatchString(value) {
		return nil, humane.New(
			fmt.Sprintf("Theme %q sets %q to %q, which is not a color.", definition.Name, token, value),
			"Use a #RRGGBB hex color or a palette reference such as \"p:blue\".")
	}

	return lipgloss.Color(value), nil
}

// hexColor matches a #RRGGBB color.
var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// borderFor returns the border set of a border style name.
func borderFor(name string) lipgloss.Border {
	switch strings.ToLower(name) {
	case "square", "sharp", "normal":
		return lipgloss.NormalBorder()
	case "thick":
		return lipgloss.ThickBorder()
	case "double":
		return lipgloss.DoubleBorder()
	case "ascii":
		return lipgloss.ASCIIBorder()
	}

	return lipgloss.RoundedBorder()
}
