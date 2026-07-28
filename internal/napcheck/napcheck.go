package napcheck

import (
	"errors"
	"strings"
	"unicode"
)

var ErrUngrounded = errors.New("a summary must invent nothing")

const (
	smallCount  = 12
	smallDigits = 2
	minNameRune = 3
)

type Report struct {
	Numbers []string
	Names   []string
}

func (r Report) Grounded() bool {
	return len(r.Numbers) == 0 && len(r.Names) == 0
}

func Check(summary string, sources []string) Report {
	joined := strings.ToLower(strings.Join(sources, "\n"))
	sourceNumbers := make(map[string]bool)
	for _, run := range digitRuns(joined) {
		sourceNumbers[stripZeros(run)] = true
	}
	sourceWords := make(map[string]bool)
	for _, word := range words(joined) {
		sourceWords[word] = true
	}

	report := Report{}
	seen := make(map[string]bool)
	for _, run := range digitRuns(summary) {
		if exempt(run) || sourceNumbers[stripZeros(run)] || seen[run] {
			continue
		}
		seen[run] = true
		report.Numbers = append(report.Numbers, run)
	}

	for _, word := range words(summary) {
		if !claimsAName(word) {
			continue
		}
		lowered := strings.ToLower(word)
		if sourceWords[lowered] || strings.Contains(joined, lowered) || seen[word] {
			continue
		}
		seen[word] = true
		report.Names = append(report.Names, word)
	}
	return report
}

func digitRuns(text string) []string {
	var runs []string
	var current strings.Builder
	for _, symbol := range text {
		if unicode.IsDigit(symbol) {
			current.WriteRune(symbol)
			continue
		}
		if current.Len() > 0 {
			runs = append(runs, current.String())
			current.Reset()
		}
	}
	if current.Len() > 0 {
		runs = append(runs, current.String())
	}
	return runs
}

func words(text string) []string {
	var out []string
	var current strings.Builder
	for _, symbol := range text {
		if isWordRune(symbol) {
			current.WriteRune(symbol)
			continue
		}
		if current.Len() > 0 {
			out = append(out, current.String())
			current.Reset()
		}
	}
	if current.Len() > 0 {
		out = append(out, current.String())
	}
	return out
}

func isWordRune(symbol rune) bool {
	if unicode.IsLetter(symbol) || unicode.IsDigit(symbol) {
		return true
	}
	return strings.ContainsRune("_/.-", symbol)
}

func claimsAName(word string) bool {
	letters := 0
	for _, symbol := range word {
		if unicode.IsLetter(symbol) {
			letters++
		}
	}
	if letters == 0 {
		return false
	}
	if strings.ContainsAny(word, "_/.") {
		return true
	}
	if isCamelCase(word) {
		return true
	}
	return letters >= minNameRune && unicode.IsUpper([]rune(word)[0])
}

func isCamelCase(word string) bool {
	previousLower := false
	for _, symbol := range word {
		if previousLower && unicode.IsUpper(symbol) {
			return true
		}
		previousLower = unicode.IsLower(symbol)
	}
	return false
}

func exempt(run string) bool {
	if len(run) > smallDigits {
		return false
	}
	value := 0
	for _, symbol := range run {
		value = value*10 + int(symbol-'0')
	}
	return value <= smallCount
}

func stripZeros(run string) string {
	trimmed := strings.TrimLeft(run, "0")
	if trimmed == "" {
		return "0"
	}
	return trimmed
}
