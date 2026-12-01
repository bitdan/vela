package ui

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

type speedSearchHit struct {
	positions []int
	rank      int
	found     bool
}

// Speed search matches a whole pattern against the displayed name. Within a
// fragment, text is contiguous or resumes at a word or camel-case boundary.
func matchPopupSpeedSearch(name, query string) speedSearchHit {
	type letter struct {
		char rune
		gap  rune
	}
	var pattern []letter
	gap := '*'
	for _, ch := range query {
		if ch == '*' || unicode.IsSpace(ch) {
			if gap != '*' {
				gap = ch
			}
			continue
		}
		pattern = append(pattern, letter{ch, gap})
		gap = 0
	}
	if len(pattern) == 0 {
		return speedSearchHit{found: true}
	}
	label := []rune(name)
	if len(pattern) > len(label) {
		return speedSearchHit{}
	}
	const unreachable = math.MinInt / 2
	previous, next := make([]int, len(label)), make([]int, len(label))
	parents := make([]int, len(label)*len(pattern))
	for index, wanted := range pattern {
		best, bestAt := unreachable, -1
		for i, ch := range label {
			next[i] = unreachable
			if index > 0 && i > 0 && previous[i-1] != unreachable && previous[i-1]+i-1 > best {
				best, bestAt = previous[i-1]+i-1, i-1
			}
			if unicode.ToLower(wanted.char) != unicode.ToLower(ch) {
				continue
			}
			wordStart := popupWordStart(label, i)
			parent, score := -1, unreachable
			switch {
			case index == 0:
				score = -i
			case bestAt >= 0 && (wanted.gap == '*' || wordStart || !unicode.IsLetter(ch) && !unicode.IsDigit(ch)):
				parent, score = bestAt, best-i
			}
			if index > 0 && i > 0 && wanted.gap == 0 && previous[i-1] != unreachable && previous[i-1]+4 > score {
				parent, score = i-1, previous[i-1]+4
			}
			if score != unreachable {
				if wanted.char == ch {
					score++
				}
				next[i], parents[index*len(label)+i] = score, parent
			}
		}
		previous, next = next, previous
	}
	best, bestAt := unreachable, -1
	for i, score := range previous {
		if score > best {
			best, bestAt = score, i
		}
	}
	if bestAt < 0 {
		return speedSearchHit{}
	}
	positions := make([]int, len(pattern))
	for i := len(positions) - 1; i >= 0; i-- {
		positions[i] = bestAt
		bestAt = parents[i*len(label)+bestAt]
	}
	return speedSearchHit{positions: positions, rank: best, found: true}
}

func popupWordStart(name []rune, i int) bool {
	if i == 0 {
		return true
	}
	previous, current := name[i-1], name[i]
	return !unicode.IsLetter(previous) && !unicode.IsDigit(previous) ||
		unicode.IsDigit(current) && !unicode.IsDigit(previous) ||
		unicode.IsUpper(current) && (!unicode.IsUpper(previous) || i+1 < len(name) && unicode.IsLower(name[i+1]))
}

func appendPopupSearch(query *string, text string) bool {
	if *query == "" {
		text = strings.TrimLeftFunc(text, unicode.IsSpace)
	}
	text = strings.Map(func(ch rune) rune {
		if unicode.IsControl(ch) {
			return -1
		}
		return ch
	}, text)
	*query += text
	return text != ""
}

func backspacePopupSearch(query *string) {
	_, size := utf8.DecodeLastRuneInString(*query)
	*query = (*query)[:len(*query)-size]
}
