package page_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mateusfdl/mmemo/internal/page"
)

func lines(count int, text string) []string {
	out := make([]string, 0, count)
	for i := range count {
		out = append(out, fmt.Sprintf("%s %d", text, i))
	}
	return out
}

func TestSplitKeepsSmallOutputWhole(t *testing.T) {
	in := []string{"one", "two", "three"}

	parts, err := page.Split(in, 100, 10)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if len(parts) != 1 {
		t.Fatalf("parts = %d, want 1", len(parts))
	}
	if strings.Join(parts[0], ",") != "one,two,three" {
		t.Fatalf("part = %v", parts[0])
	}
}

func TestSplitOnTheLineCap(t *testing.T) {
	parts, err := page.Split(lines(10, "line"), 10000, 4)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}

	want := []int{4, 4, 2}
	if len(parts) != len(want) {
		t.Fatalf("parts = %d, want %d", len(parts), len(want))
	}
	for i, size := range want {
		if len(parts[i]) != size {
			t.Fatalf("part %d holds %d lines, want %d", i, len(parts[i]), size)
		}
	}
}

func TestSplitOnTheByteCap(t *testing.T) {
	in := []string{
		strings.Repeat("a", 30),
		strings.Repeat("b", 30),
		strings.Repeat("c", 30),
	}

	parts, err := page.Split(in, 62, 100)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if len(parts) != 2 {
		t.Fatalf("parts = %d, want 2", len(parts))
	}
	if len(parts[0]) != 2 || len(parts[1]) != 1 {
		t.Fatalf("sizes = %d, %d, want 2, 1", len(parts[0]), len(parts[1]))
	}
}

func TestSplitGivesAnOversizedLineItsOwnPart(t *testing.T) {
	in := []string{"small", strings.Repeat("x", 500), "also small"}

	parts, err := page.Split(in, 100, 100)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if len(parts) != 3 {
		t.Fatalf("parts = %d, want 3", len(parts))
	}
	if len(parts[1]) != 1 || parts[1][0] != in[1] {
		t.Fatalf("part 2 = %v, want the long line alone", parts[1])
	}
}

func TestSplitPreservesEveryLineInOrder(t *testing.T) {
	in := lines(1000, "memory")

	parts, err := page.Split(in, 500, 37)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}

	var rejoined []string
	for _, part := range parts {
		if len(part) > 37 {
			t.Fatalf("a part holds %d lines, over the cap", len(part))
		}
		rejoined = append(rejoined, part...)
	}
	if strings.Join(rejoined, "\n") != strings.Join(in, "\n") {
		t.Fatalf("rejoined output differs from the input")
	}
}

func TestSplitOfNothing(t *testing.T) {
	parts, err := page.Split(nil, 100, 10)
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if len(parts) != 0 {
		t.Fatalf("parts = %d, want 0", len(parts))
	}
}

func TestSplitRejectsImpossibleCaps(t *testing.T) {
	tests := []struct {
		name     string
		maxBytes int
		maxLines int
	}{
		{"no bytes", 0, 10},
		{"no lines", 100, 0},
		{"negative bytes", -1, 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := page.Split([]string{"x"}, tt.maxBytes, tt.maxLines); !errors.Is(err, page.ErrBadCap) {
				t.Fatalf("err = %v, want ErrBadCap", err)
			}
		})
	}
}
