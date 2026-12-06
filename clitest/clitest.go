package clitest

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/agentik-dev/cli-base/live"
	"github.com/agentik-dev/cli-base/term"
)

// FakeTerminal implements term.Terminal for deterministic width, TTY, and
// environment matrix testing.
type FakeTerminal struct {
	Cols    int
	EndsVal term.Ends
	Env     map[string]string
}

// Columns returns t.Cols.
func (t FakeTerminal) Columns() int { return t.Cols }

// IsTerminal returns t.EndsVal.
func (t FakeTerminal) IsTerminal() term.Ends { return t.EndsVal }

// Getenv returns t.Env[key].
func (t FakeTerminal) Getenv(key string) string { return t.Env[key] }

// AssertColorCarriesNoFact verifies the style guide's core invariant: stripping
// ANSI SGR escapes from colored output yields the exact same bytes as uncolored
// output.
func AssertColorCarriesNoFact(tb testing.TB, colored, uncolored string) {
	tb.Helper()
	got := term.Visible(colored)
	if got != uncolored {
		tb.Errorf("color carried or altered visible text:\ncolored stripped:\n%s\nuncolored:\n%s", got, uncolored)
	}
}

// AssertPlainClean verifies that --plain output contains zero ANSI escape
// sequences, carriage returns, backspaces, or braille spinner runes.
func AssertPlainClean(tb testing.TB, plain string) {
	tb.Helper()
	if strings.Contains(plain, "\033") {
		tb.Errorf("plain output contains ESC sequence: %q", plain)
	}
	if strings.ContainsAny(plain, "\r\b") {
		tb.Errorf("plain output contains cursor-control byte (CR/BS): %q", plain)
	}
	for _, r := range plain {
		if r >= 0x2800 && r <= 0x28ff {
			tb.Errorf("plain output contains braille spinner rune U+%04X: %q", r, plain)
			break
		}
	}
}

// AssertSyncBalanced verifies that every DEC private mode 2026 synchronized
// update frame in rawLive opens and closes cleanly without nesting or trailing
// open state.
func AssertSyncBalanced(tb testing.TB, rawLive string) {
	tb.Helper()
	open := false
	s := rawLive
	for len(s) > 0 {
		switch {
		case strings.HasPrefix(s, live.SyncBegin):
			if open {
				tb.Fatalf("nested DEC 2026 SyncBegin without matching SyncEnd")
			}
			open = true
			s = s[len(live.SyncBegin):]
		case strings.HasPrefix(s, live.SyncEnd):
			if !open {
				tb.Fatalf("DEC 2026 SyncEnd without matching SyncBegin")
			}
			open = false
			s = s[len(live.SyncEnd):]
		default:
			s = s[1:]
		}
	}
	if open {
		tb.Fatalf("unclosed DEC 2026 SyncBegin at end of stream")
	}
}

// Golden compares got against the file at path, writing path only when
// CLI_SURFACE_GOLDEN == "write".
func Golden(tb testing.TB, path string, got []byte) {
	tb.Helper()
	if os.Getenv("CLI_SURFACE_GOLDEN") == "write" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			tb.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			tb.Fatalf("write golden %s: %v", path, err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("read golden %s (rerun with CLI_SURFACE_GOLDEN=write to update): %v", path, err)
	}
	if !bytes.Equal(got, want) {
		tb.Errorf("golden mismatch in %s:\ngot:\n%s\nwant:\n%s", path, string(got), string(want))
	}
}

// GoldenWidths runs renderAt across widths (defaulting to 40, 60, 80, 120 when
// empty) and compares each against `<dir>/<name>.w<width>.golden`.
func GoldenWidths(tb testing.TB, dir, name string, widths []int, renderAt func(width int) []byte) {
	tb.Helper()
	if len(widths) == 0 {
		widths = []int{40, 60, 80, 120}
	}
	for _, w := range widths {
		path := filepath.Join(dir, name+".w"+strconv.Itoa(w)+".golden")
		Golden(tb, path, renderAt(w))
	}
}
