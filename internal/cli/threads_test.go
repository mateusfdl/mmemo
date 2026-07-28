package cli_test

import (
	"testing"
)

func TestTrackAndCloseACommitment(t *testing.T) {
	dir := initialized(t)

	opened := exec(t, dir, "track", "ship the benchmark suite")
	if opened.code != 0 || opened.out != "Tracking T0000: ship the benchmark suite\n" {
		t.Fatalf("code = %d, stdout = %q", opened.code, opened.out)
	}

	closed := exec(t, dir, "close", "T0000")
	want := "Closed T0000: ship the benchmark suite\n" +
		"Record what came of it: mmemo note \"<the outcome>\"\n"
	if closed.code != 0 || closed.out != want {
		t.Fatalf("code = %d, stdout = %q, want %q", closed.code, closed.out, want)
	}
}

func TestPinAndUnpinAFact(t *testing.T) {
	dir := initialized(t)

	pinned := exec(t, dir, "pin", "the user is Matheus")
	if pinned.code != 0 || pinned.out != "Pinned P0000: the user is Matheus\n" {
		t.Fatalf("code = %d, stdout = %q", pinned.code, pinned.out)
	}

	dropped := exec(t, dir, "unpin", "P0000")
	if dropped.code != 0 || dropped.out != "Unpinned P0000: the user is Matheus\n" {
		t.Fatalf("code = %d, stdout = %q", dropped.code, dropped.out)
	}
}

func TestThreadCommandsRejectBadReferences(t *testing.T) {
	dir := initialized(t)
	if got := exec(t, dir, "track", "a commitment"); got.code != 0 {
		t.Fatalf("track: %q", got.err)
	}

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"close needs a reference", []string{"close"}, 2},
		{"close rejects a pin reference", []string{"close", "P0000"}, 1},
		{"close rejects nonsense", []string{"close", "banana"}, 1},
		{"close rejects an unknown id", []string{"close", "T9"}, 1},
		{"unpin rejects a thread reference", []string{"unpin", "T0000"}, 1},
		{"track needs text", []string{"track"}, 2},
		{"pin needs text", []string{"pin"}, 2},
		{"track rejects empty text", []string{"track", "  "}, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := exec(t, dir, tt.args...)
			if got.code != tt.wantCode {
				t.Fatalf("code = %d, want %d (stderr %q)", got.code, tt.wantCode, got.err)
			}
		})
	}
}
