package prompt

import (
	"strings"
	"testing"

	"github.com/agentik-dev/cli-base/term"
)

func TestMenuLinesListedAndChoice(t *testing.T) {
	m := Menu{
		Question: "Where should state be stored?",
		Flag:     "--data-dir",
		Default:  0,
		Asides:   true,
		Options: []Option{
			{Text: "/srv/data-fast", Value: "/srv/data-fast", Aside: "NVMe, 1.4 TB free"},
			{Text: "/srv/data-bulk", Value: "/srv/data-bulk", Aside: "RAID, 10.2 TB free"},
		},
		Free: "custom path",
		Note: "Enter picks the highlighted volume.",
	}
	g := term.Glyphs.UTF8
	termLines := strings.Join(m.Lines(g, 80), "\n")
	if !strings.Contains(termLines, "? Where should state be stored?") || !strings.Contains(termLines, "1. /srv/data-fast") {
		t.Fatalf("Menu.Lines unexpected:\n%s", termLines)
	}
	listed := strings.Join(m.Listed(g, 80), "\n")
	if !strings.Contains(listed, "--data-dir /srv/data-fast") || !strings.Contains(listed, "(the default)") {
		t.Fatalf("Menu.Listed unexpected:\n%s", listed)
	}
	ch := m.Choice("nodectl init", func(a string) string { return "nodectl init " + a })
	if ch.Free == nil || ch.Free.Flag != "--data-dir" || len(ch.Options) != 2 || !ch.Options[0].Default {
		t.Fatalf("Menu.Choice = %+v", ch)
	}
	if idx, ok := m.Pick(""); !ok || idx != 0 {
		t.Fatalf("Pick empty = (%d, %v), want (0, true)", idx, ok)
	}
	if idx, ok := m.Pick("2"); !ok || idx != 1 {
		t.Fatalf("Pick 2 = (%d, %v), want (1, true)", idx, ok)
	}
	if _, ok := m.Pick("/custom"); ok {
		t.Fatalf("Pick free text should return ok=false")
	}
}

func TestSelectorAndReadKey(t *testing.T) {
	seq := func(bs ...byte) func() (byte, bool) {
		i := 0
		return func() (byte, bool) {
			if i >= len(bs) {
				return 0, false
			}
			b := bs[i]
			i++
			return b, true
		}
	}
	if k := ReadKey(0x1b, seq('[', 'B')); k.Kind != KeyDown {
		t.Fatalf("ReadKey down = %+v", k)
	}
	if k := ReadKey(0x1b, seq()); k.Kind != KeyLeave {
		t.Fatalf("ReadKey bare esc = %+v", k)
	}
	if k := ReadKey(0x03, seq()); k.Kind != KeyCtrlC {
		t.Fatalf("ReadKey ctrl-c = %+v", k)
	}
	utf := []byte("é")
	if k := ReadKey(utf[0], seq(utf[1:]...)); k.Kind != KeyRune || k.Rune != 'é' {
		t.Fatalf("ReadKey utf8 = %+v", k)
	}

	m := Menu{
		Question: "Choose mode",
		Flag:     "--mode",
		Options: []Option{
			{Text: "fast", Value: "fast"},
			{Text: "safe", Value: "safe"},
		},
	}
	sel := NewSelector(m)
	if ans, done, leave := sel.Key(Key{Kind: KeyDown}); done || leave || ans != "" {
		t.Fatalf("KeyDown unexpected (%q, %v, %v)", ans, done, leave)
	}
	if ans, done, leave := sel.Key(Key{Kind: KeyEnter}); !done || leave || ans != "2" {
		t.Fatalf("KeyEnter = (%q, %v, %v), want (\"2\", true, false)", ans, done, leave)
	}

	freeMenu := m
	freeMenu.Free = "custom mode"
	fsel := NewSelector(freeMenu)
	_, _, _ = fsel.Key(Key{Kind: KeyRune, Rune: 'x'})
	_, _, _ = fsel.Key(Key{Kind: KeyRune, Rune: 'y'})
	_, _, _ = fsel.Key(Key{Kind: KeyBack})
	lines := strings.Join(fsel.Lines(term.Glyphs.ASCII, 80), "\n")
	if !strings.Contains(lines, "> x") {
		t.Fatalf("Selector free text lines = %q", lines)
	}
	if ans, done, _ := fsel.Key(Key{Kind: KeyEnter}); !done || ans != "x" {
		t.Fatalf("Selector free text Enter = (%q, %v), want (\"x\", true)", ans, done)
	}
}

func TestUsedBarAndStepRow(t *testing.T) {
	g := term.Glyphs.ASCII
	if got := UsedBar(g, 0, 0); got != "" {
		t.Fatalf("UsedBar(0) = %q, want empty", got)
	}
	bar := UsedBar(g, 1000, 999)
	if len(bar) != UsedCells || !strings.HasPrefix(bar, "#") || !strings.HasSuffix(bar, "-") {
		t.Fatalf("UsedBar tiny usage = %q", bar)
	}
	row := StepRow(g, false, "verify", "checked archive", "1.2s", 80)
	if !strings.HasPrefix(row, "+ verify") || !strings.HasSuffix(row, "1.2s") {
		t.Fatalf("StepRow = %q", row)
	}
	col := Collapsed(g, "mode", "safe")
	if !strings.HasPrefix(col, "+ mode") || !strings.HasSuffix(col, "safe") {
		t.Fatalf("Collapsed = %q", col)
	}
}
