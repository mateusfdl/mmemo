package rec_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/mateusfdl/mmemo/internal/rec"
)

func TestEncodeProducesExactLayout(t *testing.T) {
	got, err := rec.Encode(rec.Record{ID: 0, Date: "2026-07-28", Text: "hello"}, rec.Genesis)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	want := "#00000000 2026-07-28 0 74a67ab17e087f41 " + "hello" + strings.Repeat(" ", 275) + "\n"
	if string(got) != want {
		t.Fatalf("layout mismatch\ngot  %q\nwant %q", string(got), want)
	}
	if len(got) != rec.Len {
		t.Fatalf("length = %d, want %d", len(got), rec.Len)
	}
}

func TestChainHashGoldens(t *testing.T) {
	records := []rec.Record{
		{ID: 0, Date: "2026-07-28", Salient: false, Text: "hello"},
		{ID: 1, Date: "2026-07-28", Salient: true, Text: "salient one"},
		{ID: 2, Date: "2026-07-29", Salient: false, Text: "third memory"},
	}
	want := []string{"74a67ab17e087f41", "9cad4608656d8016", "4647d466294277be"}

	prev := rec.Genesis
	for i, r := range records {
		buf, err := rec.Encode(r, prev)
		if err != nil {
			t.Fatalf("Encode #%d: %v", i, err)
		}
		decoded, err := rec.Decode(buf)
		if err != nil {
			t.Fatalf("Decode #%d: %v", i, err)
		}
		if decoded.Hash != want[i] {
			t.Fatalf("hash #%d = %q, want %q", i, decoded.Hash, want[i])
		}
		prev = decoded.Hash
	}
}

func TestChainHashDependsOnPredecessor(t *testing.T) {
	r := rec.Record{ID: 0, Date: "2026-07-28", Text: "hello"}
	a, err := rec.Encode(r, rec.Genesis)
	if err != nil {
		t.Fatalf("Encode genesis: %v", err)
	}
	b, err := rec.Encode(r, "74a67ab17e087f41")
	if err != nil {
		t.Fatalf("Encode other prev: %v", err)
	}
	first, err := rec.Decode(a)
	if err != nil {
		t.Fatalf("Decode a: %v", err)
	}
	second, err := rec.Decode(b)
	if err != nil {
		t.Fatalf("Decode b: %v", err)
	}
	if first.Hash == second.Hash {
		t.Fatalf("same hash %q for different predecessors", first.Hash)
	}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	tests := []struct {
		name string
		in   rec.Record
		want rec.Record
	}{
		{
			name: "plain",
			in:   rec.Record{ID: 0, Date: "2026-07-28", Text: "hello"},
			want: rec.Record{ID: 0, Date: "2026-07-28", Salient: false, Text: "hello"},
		},
		{
			name: "salient",
			in:   rec.Record{ID: 7, Date: "2026-01-01", Salient: true, Text: "core fact"},
			want: rec.Record{ID: 7, Date: "2026-01-01", Salient: true, Text: "core fact"},
		},
		{
			name: "max id",
			in:   rec.Record{ID: 99999999, Date: "2099-12-31", Text: "last"},
			want: rec.Record{ID: 99999999, Date: "2099-12-31", Text: "last"},
		},
		{
			name: "surrounding whitespace trimmed",
			in:   rec.Record{ID: 3, Date: "2026-07-28", Text: "  padded  "},
			want: rec.Record{ID: 3, Date: "2026-07-28", Text: "padded"},
		},
		{
			name: "interior double space kept",
			in:   rec.Record{ID: 4, Date: "2026-07-28", Text: "a  b"},
			want: rec.Record{ID: 4, Date: "2026-07-28", Text: "a  b"},
		},
		{
			name: "unicode",
			in:   rec.Record{ID: 5, Date: "2026-07-28", Text: "café naïve ação"},
			want: rec.Record{ID: 5, Date: "2026-07-28", Text: "café naïve ação"},
		},
		{
			name: "exactly 280 bytes",
			in:   rec.Record{ID: 6, Date: "2026-07-28", Text: strings.Repeat("é", 140)},
			want: rec.Record{ID: 6, Date: "2026-07-28", Text: strings.Repeat("é", 140)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf, err := rec.Encode(tt.in, rec.Genesis)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			got, err := rec.Decode(buf)
			if err != nil {
				t.Fatalf("Decode: %v", err)
			}
			tt.want.Hash = got.Hash
			if got != tt.want {
				t.Fatalf("round trip = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestUnicodeAtByteBoundary(t *testing.T) {
	buf, err := rec.Encode(rec.Record{ID: 0, Date: "2026-07-28", Text: strings.Repeat("é", 140)}, rec.Genesis)
	if err != nil {
		t.Fatalf("Encode 280 bytes: %v", err)
	}
	got, err := rec.Decode(buf)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got.Hash != "7e2aaee9867e7e32" {
		t.Fatalf("hash = %q, want %q", got.Hash, "7e2aaee9867e7e32")
	}

	_, err = rec.Encode(rec.Record{ID: 0, Date: "2026-07-28", Text: strings.Repeat("é", 141)}, rec.Genesis)
	if !errors.Is(err, rec.ErrTextTooLong) {
		t.Fatalf("281 bytes: err = %v, want ErrTextTooLong", err)
	}
}

func TestEncodeRejects(t *testing.T) {
	tests := []struct {
		name string
		in   rec.Record
		prev string
		want error
	}{
		{"empty text", rec.Record{ID: 0, Date: "2026-07-28", Text: ""}, rec.Genesis, rec.ErrTextEmpty},
		{"whitespace only", rec.Record{ID: 0, Date: "2026-07-28", Text: "   "}, rec.Genesis, rec.ErrTextEmpty},
		{"text too long", rec.Record{ID: 0, Date: "2026-07-28", Text: strings.Repeat("x", 281)}, rec.Genesis, rec.ErrTextTooLong},
		{"newline", rec.Record{ID: 0, Date: "2026-07-28", Text: "a\nb"}, rec.Genesis, rec.ErrTextMultiline},
		{"carriage return", rec.Record{ID: 0, Date: "2026-07-28", Text: "a\rb"}, rec.Genesis, rec.ErrTextMultiline},
		{"invalid utf8", rec.Record{ID: 0, Date: "2026-07-28", Text: "a\xffb"}, rec.Genesis, rec.ErrTextNotUTF8},
		{"negative id", rec.Record{ID: -1, Date: "2026-07-28", Text: "x"}, rec.Genesis, rec.ErrIDOutOfRange},
		{"id overflow", rec.Record{ID: 100000000, Date: "2026-07-28", Text: "x"}, rec.Genesis, rec.ErrIDOutOfRange},
		{"malformed date", rec.Record{ID: 0, Date: "28-07-2026", Text: "x"}, rec.Genesis, rec.ErrBadDate},
		{"impossible date", rec.Record{ID: 0, Date: "2026-02-30", Text: "x"}, rec.Genesis, rec.ErrBadDate},
		{"short prev hash", rec.Record{ID: 0, Date: "2026-07-28", Text: "x"}, "abc", rec.ErrBadHash},
		{"uppercase prev hash", rec.Record{ID: 0, Date: "2026-07-28", Text: "x"}, "74A67AB17E087F41", rec.ErrBadHash},
		{"non hex prev hash", rec.Record{ID: 0, Date: "2026-07-28", Text: "x"}, "zzzzzzzzzzzzzzzz", rec.ErrBadHash},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := rec.Encode(tt.in, tt.prev)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestDecodeRejectsCorruption(t *testing.T) {
	valid, err := rec.Encode(rec.Record{ID: 42, Date: "2026-07-28", Text: "hello"}, rec.Genesis)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	corrupt := func(mutate func([]byte)) []byte {
		b := make([]byte, rec.Len)
		copy(b, valid)
		mutate(b)
		return b
	}

	tests := []struct {
		name string
		in   []byte
	}{
		{"too short", valid[:rec.Len-1]},
		{"too long", append(append([]byte{}, valid...), 'x')},
		{"missing leading marker", corrupt(func(b []byte) { b[0] = '@' })},
		{"missing trailing newline", corrupt(func(b []byte) { b[rec.Len-1] = ' ' })},
		{"separator after id", corrupt(func(b []byte) { b[9] = 'x' })},
		{"separator after date", corrupt(func(b []byte) { b[20] = 'x' })},
		{"separator after salience", corrupt(func(b []byte) { b[22] = 'x' })},
		{"separator after hash", corrupt(func(b []byte) { b[39] = 'x' })},
		{"non numeric id", corrupt(func(b []byte) { b[3] = 'z' })},
		{"bad date", corrupt(func(b []byte) { b[10] = 'z' })},
		{"bad salience", corrupt(func(b []byte) { b[21] = '2' })},
		{"bad hash char", corrupt(func(b []byte) { b[23] = 'z' })},
		{"blank text", corrupt(func(b []byte) { copy(b[40:320], strings.Repeat(" ", 280)) })},
		{"invalid utf8 text", corrupt(func(b []byte) { b[40] = 0xff })},
		{"newline inside text", corrupt(func(b []byte) { b[41] = '\n' })},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := rec.Decode(tt.in)
			if !errors.Is(err, rec.ErrCorruptRecord) {
				t.Fatalf("err = %v, want ErrCorruptRecord", err)
			}
		})
	}
}

func TestVerifyDetectsEveryMutatedField(t *testing.T) {
	buf, err := rec.Encode(rec.Record{ID: 42, Date: "2026-07-28", Salient: true, Text: "hello"}, rec.Genesis)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	original, err := rec.Decode(buf)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if err := rec.Verify(original, rec.Genesis); err != nil {
		t.Fatalf("Verify untouched: %v", err)
	}

	tests := []struct {
		name   string
		mutate func(r *rec.Record)
		prev   string
	}{
		{"id", func(r *rec.Record) { r.ID = 43 }, rec.Genesis},
		{"date", func(r *rec.Record) { r.Date = "2026-07-29" }, rec.Genesis},
		{"salience", func(r *rec.Record) { r.Salient = false }, rec.Genesis},
		{"text", func(r *rec.Record) { r.Text = "hellp" }, rec.Genesis},
		{"predecessor", func(r *rec.Record) {}, "74a67ab17e087f41"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutated := original
			tt.mutate(&mutated)
			if err := rec.Verify(mutated, tt.prev); !errors.Is(err, rec.ErrChainMismatch) {
				t.Fatalf("err = %v, want ErrChainMismatch", err)
			}
		})
	}
}

func TestSalienceIsEncodedInTheRecord(t *testing.T) {
	plain, err := rec.Encode(rec.Record{ID: 0, Date: "2026-07-28", Text: "x"}, rec.Genesis)
	if err != nil {
		t.Fatalf("Encode plain: %v", err)
	}
	salient, err := rec.Encode(rec.Record{ID: 0, Date: "2026-07-28", Salient: true, Text: "x"}, rec.Genesis)
	if err != nil {
		t.Fatalf("Encode salient: %v", err)
	}
	if plain[21] != '0' {
		t.Fatalf("plain salience byte = %q, want %q", plain[21], byte('0'))
	}
	if salient[21] != '1' {
		t.Fatalf("salient salience byte = %q, want %q", salient[21], byte('1'))
	}
}
