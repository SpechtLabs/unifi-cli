package format

import "strings"

// SuggestDistance is how many edits a mistyped word may be away from a
// candidate to be suggested in "Did you mean …?" advice: enough for a
// transposition or two slips, too few to suggest something unrelated.
const SuggestDistance = 2

// EditDistance is the Levenshtein distance between two words: the number of
// single-character insertions, deletions and substitutions that turn one
// into the other. It compares characters, not bytes, and is case-sensitive.
func EditDistance(from, to string) int {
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

// Closest finds what a mistyped word was probably meant to be: the candidate
// nearest to it, ignoring case, and whether one is within maxDistance edits.
// Of several candidates at the same distance the alphabetically first wins,
// so that the answer does not depend on the order of the candidates. A
// candidate equal to the word is found as it is.
func Closest(input string, candidates []string, maxDistance int) (string, bool) {
	best, bestDistance := "", maxDistance+1
	lowered := strings.ToLower(input)

	for _, candidate := range candidates {
		distance := EditDistance(lowered, strings.ToLower(candidate))
		if distance < bestDistance || distance == bestDistance && candidate < best {
			best, bestDistance = candidate, distance
		}
	}

	return best, bestDistance <= maxDistance
}
