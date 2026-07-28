package index

import (
	"strings"
	"unicode"
)

const MaxTokenBytes = 64

func Tokens(text string) []string {
	var tokens []string
	var current strings.Builder

	flush := func() {
		if current.Len() == 0 {
			return
		}
		tokens = append(tokens, current.String())
		current.Reset()
	}

	for _, symbol := range text {
		if !unicode.IsLetter(symbol) && !unicode.IsDigit(symbol) {
			flush()
			continue
		}
		lowered := unicode.ToLower(symbol)
		if current.Len()+len(string(lowered)) > MaxTokenBytes {
			continue
		}
		current.WriteRune(lowered)
	}
	flush()
	return tokens
}
