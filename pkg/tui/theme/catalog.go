package theme

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"
)

// DefaultName is the name of the theme used when none is configured.
const DefaultName = "unifi"

// extension is the file extension of theme files.
const extension = ".yaml"

// maxExtendsDepth bounds an `extends` chain so a cycle cannot loop forever.
const maxExtendsDepth = 8

//go:embed builtin/*.yaml
var builtinFiles embed.FS

// Entry is one theme a Catalog can load.
type Entry struct {
	// Name is the theme's name.
	Name string `json:"name" yaml:"name"`

	// Description is the theme's one-line description.
	Description string `json:"description" yaml:"description"`

	// Builtin reports whether the theme ships with the binary.
	Builtin bool `json:"builtin" yaml:"builtin"`
}

// Catalog finds themes by name: first among the user's theme files, then
// among the built-in themes. Its zero value knows only the built-in themes.
type Catalog struct {
	// User is the file system holding the user's theme files, one
	// <name>.yaml per theme (~/.config/unifi-cli/themes). Nil means the user
	// has none.
	User fs.FS
}

// Definition loads the named theme with its `extends` chain applied.
func (catalog Catalog) Definition(name string) (Definition, humane.Error) {
	return catalog.definition(name, 0)
}

// definition loads a theme and merges it over the theme it extends.
func (catalog Catalog) definition(name string, depth int) (Definition, humane.Error) {
	if depth > maxExtendsDepth {
		return Definition{}, humane.New(
			fmt.Sprintf("Theme %q extends too many themes, or extends itself.", name),
			"Break the cycle in the theme files' `extends` fields.")
	}

	data, readErr := catalog.read(name)
	if readErr != nil {
		return Definition{}, readErr
	}

	definition, parseErr := Parse(data)
	if parseErr != nil {
		return Definition{}, humane.Wrap(parseErr, fmt.Sprintf("Theme %q is not a valid theme file.", name),
			"Fix the file, or switch themes with `unifi theme use unifi`.")
	}

	if definition.Name == "" {
		definition.Name = name
	}

	if definition.Extends == "" || definition.Extends == name {
		return definition, nil
	}

	base, baseErr := catalog.definition(definition.Extends, depth+1)
	if baseErr != nil {
		return Definition{}, humane.Wrap(baseErr,
			fmt.Sprintf("Theme %q extends %q, which could not be loaded.", name, definition.Extends),
			"Set `extends` to one of the themes listed by `unifi theme get`.")
	}

	return definition.merge(base), nil
}

// read returns the bytes of the named theme file, preferring the user's.
func (catalog Catalog) read(name string) ([]byte, humane.Error) {
	if name == "" || strings.ContainsAny(name, `/\`) {
		return nil, humane.New(fmt.Sprintf("%q is not a theme name.", name),
			"Use the bare name of a theme listed by `unifi theme get`.")
	}

	if catalog.User != nil {
		data, userErr := fs.ReadFile(catalog.User, name+extension)
		if userErr == nil {
			return data, nil
		}

		if !errors.Is(userErr, fs.ErrNotExist) {
			return nil, humane.Wrap(userErr, fmt.Sprintf("The theme file of %q could not be read.", name),
				"Check the permissions of the files in your themes directory.")
		}
	}

	data, builtinErr := builtinFiles.ReadFile(path.Join("builtin", name+extension))
	if builtinErr != nil {
		return nil, humane.New(fmt.Sprintf("Theme %q does not exist.", name),
			"List the available themes with `unifi theme get`.",
			fmt.Sprintf("Create it as %s%s in your themes directory.", name, extension))
	}

	return data, nil
}

// Resolve loads the named theme for a scheme.
func (catalog Catalog) Resolve(name string, scheme Scheme) (Theme, humane.Error) {
	if name == "" {
		name = DefaultName
	}

	definition, loadErr := catalog.Definition(name)
	if loadErr != nil {
		return Theme{}, loadErr
	}

	return definition.Resolve(scheme)
}

// Entries lists every theme, user themes shadowing built-in ones, by name.
func (catalog Catalog) Entries() []Entry {
	entries := map[string]Entry{}

	collectEntries(entries, builtinFiles, "builtin", true)

	if catalog.User != nil {
		collectEntries(entries, catalog.User, ".", false)
	}

	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}

	slices.Sort(names)

	listed := make([]Entry, 0, len(names))
	for _, name := range names {
		listed = append(listed, entries[name])
	}

	return listed
}

// collectEntries adds the themes of one directory to entries, replacing the
// entries of the same name that are already there. A directory that cannot
// be listed contributes nothing.
func collectEntries(entries map[string]Entry, fsys fs.FS, dir string, builtin bool) {
	files, listErr := fs.ReadDir(fsys, dir)
	if listErr != nil {
		return
	}

	for _, file := range files {
		name, isTheme := strings.CutSuffix(file.Name(), extension)
		if file.IsDir() || !isTheme {
			continue
		}

		entries[name] = Entry{
			Name:        name,
			Description: describeTheme(fsys, path.Join(dir, file.Name())),
			Builtin:     builtin,
		}
	}
}

// describeTheme returns the description of a theme file, or nothing when the
// file cannot be read or parsed.
func describeTheme(fsys fs.FS, name string) string {
	data, readErr := fs.ReadFile(fsys, name)
	if readErr != nil {
		return ""
	}

	definition, parseErr := Parse(data)
	if parseErr != nil {
		return ""
	}

	return definition.Description
}

// Default returns the built-in default theme for a scheme. It is defined in
// code as well as in builtin/unifi.yaml so that rendering never depends on a
// file being readable; a test keeps the two in sync.
func Default(scheme Scheme) Theme {
	colors := Tokens{
		Background: lipgloss.Color("#0B0C0E"), Surface: lipgloss.Color("#1C1E23"),
		Border: lipgloss.Color("#42454D"), Text: lipgloss.Color("#F4F5F6"),
		Muted: lipgloss.Color("#9EA2AB"), Subtle: lipgloss.Color("#555963"),
		Primary: lipgloss.Color("#4797FF"), Secondary: lipgloss.Color("#38CCCC"),
		Success: lipgloss.Color("#39CC64"), Warning: lipgloss.Color("#F5A524"),
		Danger: lipgloss.Color("#F0383B"), Info: lipgloss.Color("#4797FF"),
		Series: seriesOf("#4797FF", "#38CCCC", "#A259FF", "#F5A524", "#39CC64", "#F0527A", "#8FA2FF", "#C8D12C"),
	}

	if scheme == Light {
		colors = Tokens{
			Background: lipgloss.Color("#FFFFFF"), Surface: lipgloss.Color("#EEF0F3"),
			Border: lipgloss.Color("#BFC3CB"), Text: lipgloss.Color("#16181D"),
			Muted: lipgloss.Color("#5F6470"), Subtle: lipgloss.Color("#A5A9B2"),
			Primary: lipgloss.Color("#006FFF"), Secondary: lipgloss.Color("#00838F"),
			Success: lipgloss.Color("#1A8F3C"), Warning: lipgloss.Color("#B26A00"),
			Danger: lipgloss.Color("#D32F2F"), Info: lipgloss.Color("#006FFF"),
			Series: seriesOf("#006FFF", "#00838F", "#7B2FD6", "#B26A00", "#1A8F3C", "#C2185B", "#3F51B5", "#7A8500"),
		}
	}

	return Theme{
		Name:   DefaultName,
		Scheme: scheme,
		Colors: colors,
		Border: lipgloss.RoundedBorder(),
		Glyphs: GlyphsFor(GlyphsUnicode),
	}
}
