package page

import (
	"errors"
	"fmt"
)

var ErrBadCap = errors.New("a part needs room for at least one line")

func Split(lines []string, maxBytes, maxLines int) ([][]string, error) {
	if maxBytes < 1 || maxLines < 1 {
		return nil, fmt.Errorf("caps %d bytes and %d lines: %w", maxBytes, maxLines, ErrBadCap)
	}

	var parts [][]string
	var current []string

	size := 0

	for _, line := range lines {
		cost := len(line) + 1
		full := len(current) >= maxLines || size+cost > maxBytes

		if len(current) > 0 && full {
			parts = append(parts, current)
			current, size = nil, 0
		}

		current = append(current, line)

		size += cost
	}

	if len(current) > 0 {
		parts = append(parts, current)
	}

	return parts, nil
}
