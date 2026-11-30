package support

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// helpAdvice is the next step for a usage mistake when the command is not
// known.
const helpAdvice = "Run the command with `--help` to see its usage and examples."

// flagSuggestionDistance is how many edits a mistyped flag may be away from
// a real one to be suggested.
const flagSuggestionDistance = 2

// The beginnings of the messages pflag reports flag mistakes with.
const (
	unknownFlagPrefix      = "unknown flag: "
	unknownShorthandPrefix = "unknown shorthand flag: "
	needsArgumentPrefix    = "flag needs an argument: "
	invalidArgumentPrefix  = "invalid argument "
)

// FlagError turns a flag parsing failure into a humane error that names the
// flag, suggests the flag that was probably meant, and points at the
// command's help. AddGlobalFlags makes it the flag error function of the
// root command.
func FlagError(cmd *cobra.Command, err error) humane.Error {
	if err == nil {
		return nil
	}

	if already, isHumane := err.(humane.Error); isHumane { //nolint:errorlint // only an error that is humane itself needs no rewriting
		return already
	}

	path := cmd.CommandPath()
	help := fmt.Sprintf("Run `%s --help` to list its flags.", path)
	text := err.Error()

	switch {
	case strings.HasPrefix(text, unknownFlagPrefix):
		name := strings.TrimPrefix(text, unknownFlagPrefix)
		advice := []string{help}

		if suggestion := suggestFlag(cmd, strings.TrimLeft(name, "-")); suggestion != "" {
			advice = append([]string{fmt.Sprintf("Did you mean `--%s`?", suggestion)}, advice...)
		}

		return humane.New(fmt.Sprintf("The flag `%s` does not exist for `%s`.", name, path), advice...)
	case strings.HasPrefix(text, unknownShorthandPrefix):
		return humane.New(fmt.Sprintf("The flag `-%s` does not exist for `%s`.", quoted(text, "'"), path), help)
	case strings.HasPrefix(text, needsArgumentPrefix):
		name := flagName(cmd, strings.TrimPrefix(text, needsArgumentPrefix))

		return humane.New(fmt.Sprintf("The flag `%s` needs a value.", name),
			fmt.Sprintf("Pass it as `%s <value>`.", name), help)
	case strings.HasPrefix(text, invalidArgumentPrefix):
		return invalidFlagValue(cmd, text, help)
	}

	return humane.New(fmt.Sprintf("The flags of `%s` are not valid: %s", path, sentence(text)), help)
}

// invalidFlagValue explains a value a flag could not parse, as in
// `invalid argument "x" for "-n, --limit" flag: strconv.ParseInt: ...`.
func invalidFlagValue(cmd *cobra.Command, text, help string) humane.Error {
	parts := strings.Split(text, `"`)
	if len(parts) < 5 {
		return humane.New(fmt.Sprintf("A flag of `%s` has a value that is not valid: %s", cmd.CommandPath(), sentence(text)), help)
	}

	value, names := parts[1], strings.Split(parts[3], ", ")
	name := names[len(names)-1]
	advice := []string{help}

	if flag := cmd.Flags().Lookup(strings.TrimLeft(name, "-")); flag != nil {
		advice = append([]string{fmt.Sprintf("`%s` takes %s: %s.", name, valueKind(flag), flag.Usage)}, advice...)
	}

	return humane.New(fmt.Sprintf("%q is not a valid value for the flag `%s`.", value, name), advice...)
}

// valueKind names the kind of value a flag takes.
func valueKind(flag *pflag.Flag) string {
	switch flag.Value.Type() {
	case "int", "int32", "int64", "uint", "uint32", "uint64":
		return "a whole number"
	case "float32", "float64":
		return "a number"
	case "bool":
		return "true or false"
	case "duration":
		return "a duration such as 30s or 5m"
	}

	return "a value"
}

// flagName turns pflag's description of a flag ("--site", or "'s' in -s")
// into the flag's long name.
func flagName(cmd *cobra.Command, described string) string {
	if strings.HasPrefix(described, "--") {
		return described
	}

	shorthand := quoted(described, "'")
	if flag := cmd.Flags().ShorthandLookup(shorthand); flag != nil {
		return "--" + flag.Name
	}

	return "-" + shorthand
}

// suggestFlag returns the flag of a command closest to a mistyped name, or
// "" when none is close.
func suggestFlag(cmd *cobra.Command, mistyped string) string {
	best, bestDistance := "", flagSuggestionDistance+1

	consider := func(flag *pflag.Flag) {
		if flag.Hidden {
			return
		}

		if distance := editDistance(mistyped, flag.Name); distance < bestDistance || distance == bestDistance && flag.Name < best {
			best, bestDistance = flag.Name, distance
		}
	}

	cmd.Flags().VisitAll(consider)
	cmd.InheritedFlags().VisitAll(consider)

	return best
}

// editDistance is the Levenshtein distance between two words.
func editDistance(from, to string) int {
	source, target := []rune(from), []rune(to)
	row := make([]int, len(target)+1)

	for column := range row {
		row[column] = column
	}

	for sourceIndex := 1; sourceIndex <= len(source); sourceIndex++ {
		diagonal := row[0]
		row[0] = sourceIndex

		for targetIndex := 1; targetIndex <= len(target); targetIndex++ {
			above := row[targetIndex]

			cost := 1
			if source[sourceIndex-1] == target[targetIndex-1] {
				cost = 0
			}

			row[targetIndex] = min(above+1, row[targetIndex-1]+1, diagonal+cost)
			diagonal = above
		}
	}

	return row[len(target)]
}

// explainUsage rewrites the message of an error that is not humane. Those
// come from cobra's validation of arguments and flag groups, which reports
// lowercase fragments such as "accepts 1 arg(s), received 2".
func explainUsage(text string) (message string, advice []string) {
	rewrites := []func(string) (string, []string, bool){
		explainFlag, explainFlagGroup, explainRequiredFlags, explainArgumentCount, explainUnknownCommand,
	}

	for _, rewrite := range rewrites {
		if rewritten, rewrittenAdvice, matched := rewrite(text); matched {
			return rewritten, rewrittenAdvice
		}
	}

	return sentence(text), []string{helpAdvice}
}

// explainFlag covers flag mistakes on a root that has no flag error
// function; FlagError gives the better message when it runs.
func explainFlag(text string) (string, []string, bool) {
	switch {
	case strings.HasPrefix(text, unknownFlagPrefix):
		return fmt.Sprintf("The flag `%s` does not exist for this command.", strings.TrimPrefix(text, unknownFlagPrefix)),
			[]string{"Run the command with `--help` to list its flags."}, true
	case strings.HasPrefix(text, unknownShorthandPrefix):
		return fmt.Sprintf("The flag `-%s` does not exist for this command.", quoted(text, "'")),
			[]string{"Run the command with `--help` to list its flags."}, true
	case strings.HasPrefix(text, needsArgumentPrefix):
		return fmt.Sprintf("The flag `%s` needs a value.", strings.TrimPrefix(text, needsArgumentPrefix)),
			[]string{"Run the command with `--help` to see what the flag takes."}, true
	}

	return "", nil, false
}

// explainFlagGroup covers the three flag group rules of cobra.
func explainFlagGroup(text string) (string, []string, bool) {
	const (
		exclusive = "] are set none of the others can be; ["
		together  = "] are set they must all be set; missing ["
		oneOf     = "at least one of the flags in the group ["
		anyOf     = "if any flags in the group ["
	)

	switch {
	case strings.HasPrefix(text, anyOf) && strings.Contains(text, exclusive):
		_, given, _ := strings.Cut(text, exclusive)
		flags := flagList(strings.TrimSuffix(given, "] were all set"), "and")

		return fmt.Sprintf("The flags %s cannot be used together.", flags),
			[]string{"Pass only one of them.", helpAdvice}, true
	case strings.HasPrefix(text, anyOf) && strings.Contains(text, together):
		group, missing, _ := strings.Cut(strings.TrimPrefix(text, anyOf), together)

		return fmt.Sprintf("The flags %s must be used together, and %s is missing.",
				flagList(group, "and"), flagList(strings.TrimSuffix(missing, "]"), "and")),
			[]string{"Pass all of them, or none.", helpAdvice}, true
	case strings.HasPrefix(text, oneOf):
		group := strings.TrimSuffix(strings.TrimPrefix(text, oneOf), "] is required")

		return fmt.Sprintf("At least one of the flags %s is required.", flagList(group, "or")),
			[]string{"Pass the flag for what you want to change.", helpAdvice}, true
	}

	return "", nil, false
}

// explainRequiredFlags covers `required flag(s) "a", "b" not set`.
func explainRequiredFlags(text string) (string, []string, bool) {
	const prefix, suffix = "required flag(s) ", " not set"

	if !strings.HasPrefix(text, prefix) || !strings.HasSuffix(text, suffix) {
		return "", nil, false
	}

	names := strings.Split(strings.TrimSuffix(strings.TrimPrefix(text, prefix), suffix), ", ")
	for index, name := range names {
		names[index] = strings.Trim(name, `"`)
	}

	verb := "is"
	if len(names) > 1 {
		verb = "are"
	}

	return fmt.Sprintf("The %s %s %s required.", plural(len(names), "flag"), flagList(strings.Join(names, " "), "and"), verb),
		[]string{helpAdvice}, true
}

// explainArgumentCount covers the argument count validators of cobra.
func explainArgumentCount(text string) (string, []string, bool) {
	var low, high, given int

	switch {
	case scans(text, "accepts between %d and %d arg(s), received %d", &low, &high, &given):
		return fmt.Sprintf("The command takes %s to %s, but got %s.", number(low), arguments(high), number(given)),
			[]string{helpAdvice}, true
	case scans(text, "accepts at most %d arg(s), received %d", &high, &given):
		return fmt.Sprintf("The command takes at most %s, but got %s.", arguments(high), number(given)),
			[]string{helpAdvice}, true
	case scans(text, "requires at least %d arg(s), only received %d", &low, &given):
		return fmt.Sprintf("The command needs at least %s, but got %s.", arguments(low), number(given)),
			[]string{helpAdvice}, true
	case scans(text, "accepts %d arg(s), received %d", &high, &given):
		return fmt.Sprintf("The command takes %s, but got %s.", arguments(high), number(given)),
			[]string{helpAdvice}, true
	}

	return "", nil, false
}

// explainUnknownCommand covers `unknown command "x" for "unifi version"`,
// which is how cobra reports an argument to a command that takes none.
func explainUnknownCommand(text string) (string, []string, bool) {
	const prefix = "unknown command "

	parts := strings.Split(text, `"`)
	if !strings.HasPrefix(text, prefix) || len(parts) < 5 {
		return "", nil, false
	}

	word, path := parts[1], parts[3]

	return fmt.Sprintf("`%s` takes no arguments, so %q is not understood.", path, word),
		[]string{fmt.Sprintf("Run `%s --help` to see its usage and examples.", path)}, true
}

// scans reports whether text matches a format exactly, storing its numbers.
func scans(text, format string, targets ...any) bool {
	matched, scanErr := fmt.Sscanf(text, format, targets...)

	return scanErr == nil && matched == len(targets)
}

// flagList phrases the space-separated flag names of a group, as in
// "`--enable` and `--disable`".
func flagList(group, conjunction string) string {
	names := strings.Fields(group)
	for index, name := range names {
		names[index] = "`--" + name + "`"
	}

	switch len(names) {
	case 0:
		return "of the group"
	case 1:
		return names[0]
	}

	return strings.Join(names[:len(names)-1], ", ") + " " + conjunction + " " + names[len(names)-1]
}

// quoted returns what text holds between the first pair of a quote mark.
func quoted(text, mark string) string {
	parts := strings.Split(text, mark)
	if len(parts) < 3 {
		return text
	}

	return parts[1]
}

// sentence turns a fragment into a sentence: capitalized, ending in a
// period.
func sentence(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return "The command failed."
	}

	first, size := utf8.DecodeRuneInString(text)
	text = string(unicode.ToUpper(first)) + text[size:]

	if strings.ContainsRune(".!?", rune(text[len(text)-1])) {
		return text
	}

	return text + "."
}

// numberWords spells the numbers a command line counts in.
func numberWords() []string {
	return []string{"no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}
}

// number spells a small number; "none" stands for zero on its own.
func number(value int) string {
	if value == 0 {
		return "none"
	}

	if words := numberWords(); value > 0 && value < len(words) {
		return words[value]
	}

	return fmt.Sprintf("%d", value)
}

// arguments phrases a number of arguments, as in "one argument", "two
// arguments" or "no arguments".
func arguments(value int) string {
	if value == 0 {
		return "no arguments"
	}

	return number(value) + " " + plural(value, "argument")
}

// plural returns the noun in the form a count of it takes.
func plural(value int, noun string) string {
	if value == 1 {
		return noun
	}

	return noun + "s"
}
