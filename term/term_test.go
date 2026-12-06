package term

import (
	"reflect"
	"strings"
	"testing"
)

func mapEnv(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestChooseAndChooseWith(t *testing.T) {
	if _, err := Choose(Flags{JSON: true, Plain: true}, Ends{Stdout: true}, nil); err == nil {
		t.Fatal("expected error for --json + --plain")
	}

	m, err := Choose(Flags{}, Ends{Stdout: true, Stdin: true}, mapEnv(map[string]string{
		"COLORTERM": "truecolor",
		"TERM":      "xterm-256color",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if m.Surface != Screen || !m.Redraw || !m.Prompt || !m.Color || m.EffectiveTier() != ColorTrue || m.ASCII {
		t.Fatalf("unexpected screen mode: %+v", m)
	}

	// Custom AccessibleEnv disables Redraw while keeping Color and Prompt.
	mAcc, err := ChooseWith(Flags{}, Ends{Stdout: true, Stdin: true}, mapEnv(map[string]string{
		"COLORTERM":         "24bit",
		"CUSTOM_ACCESSIBLE": "1",
	}), ChooseOpts{AccessibleEnv: "CUSTOM_ACCESSIBLE"})
	if err != nil {
		t.Fatal(err)
	}
	if mAcc.Redraw || !mAcc.Color || !mAcc.Prompt {
		t.Fatalf("expected custom accessible to drop redraw only, got %+v", mAcc)
	}

	// NO_COLOR drops Color only, keeping Redraw on a UTF-8 TTY.
	mNoColor, err := Choose(Flags{}, Ends{Stdout: true, Stdin: true}, mapEnv(map[string]string{
		"COLORTERM": "truecolor",
		"NO_COLOR":  "1",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if mNoColor.Color || mNoColor.EffectiveTier() != ColorNone || !mNoColor.Redraw {
		t.Fatalf("NO_COLOR mode unexpected: %+v", mNoColor)
	}

	// TERM=dumb forces ColorNone, !Redraw, and ASCII.
	mDumb, err := Choose(Flags{}, Ends{Stdout: true, Stdin: true}, mapEnv(map[string]string{"TERM": "dumb"}))
	if err != nil {
		t.Fatal(err)
	}
	if mDumb.Color || mDumb.Redraw || !mDumb.ASCII {
		t.Fatalf("TERM=dumb mode unexpected: %+v", mDumb)
	}

	// C locale selects ASCII glyph set.
	mLocale, err := Choose(Flags{}, Ends{Stdout: true}, mapEnv(map[string]string{"LC_ALL": "C"}))
	if err != nil {
		t.Fatal(err)
	}
	if !mLocale.ASCII {
		t.Fatalf("expected C locale to select ASCII glyphs")
	}
}

func TestPaletteAndUnknownDistinctness(t *testing.T) {
	for _, tier := range []ColorTier{Color16, Color256, ColorTrue} {
		p := tier.Palette()
		if p.Unknown == "" || p.Unknown == p.OK || p.Unknown == p.Warn || p.Unknown == p.Broken {
			t.Errorf("tier %v Unknown SGR %q is not distinct from OK/Warn/Broken", tier, p.Unknown)
		}
		m := Mode{Surface: Screen, Color: true, Tier: tier}
		painted := PaintToken(m, TokenUnknown, "? unknown")
		if Visible(painted) != "? unknown" {
			t.Errorf("Visible(PaintToken) = %q", Visible(painted))
		}
	}
	if got := PaintToken(Mode{Surface: Screen}, TokenOK, "ok"); strings.Contains(got, "\033") {
		t.Errorf("ColorNone emitted escape: %q", got)
	}
}

func TestShimmerInvariants(t *testing.T) {
	inputs := []string{
		"Converging services on vault-01",
		"cafe\u0301 combining marks",
		"日本語 wide runes and ASCII",
	}
	for _, tier := range []ColorTier{ColorNone, Color16, Color256, ColorTrue} {
		m := Mode{Surface: Screen, Redraw: true, Color: tier != ColorNone, Tier: tier}
		for _, s := range inputs {
			for frame := 0; frame < 20; frame++ {
				got := Shimmer(s, frame, m)
				if Visible(got) != s {
					t.Fatalf("tier=%v frame=%d Visible(Shimmer(%q)) = %q", tier, frame, s, Visible(got))
				}
				if Measure(got) != Measure(s) {
					t.Fatalf("tier=%v frame=%d Measure(Shimmer(%q)) = %d, want %d", tier, frame, s, Measure(got), Measure(s))
				}
				if tier == ColorNone && got != s {
					t.Fatalf("ColorNone modified text: %q", got)
				}
			}
		}
	}
}

func TestMeasureCutAndWidth(t *testing.T) {
	colored := Bold + Green + "日本語" + Reset
	if Measure(colored) != 6 {
		t.Fatalf("Measure(colored wide) = %d, want 6", Measure(colored))
	}
	h, tail := CutAt(colored, 4)
	if Visible(h+tail) != "日本" || !strings.HasSuffix(h+tail, Reset) {
		t.Fatalf("CutAt(4) = %q + %q", h, tail)
	}
	if w := Width("120", func() int { return 80 }); w != 120 {
		t.Fatalf("Width(120) = %d", w)
	}
	if w := Width("20", func() int { return 0 }); w != DefaultWidth {
		t.Fatalf("Width(20) = %d, want %d", w, DefaultWidth)
	}
}

func TestWrapLinesWithCustomOpenings(t *testing.T) {
	opts := WrapOpts{CommandOpenings: []string{"nodectl ", "sudo "}}
	cmdLine := "  next: nodectl --target vault-01 converge --selector edge --wait"
	got := WrapLinesWith(cmdLine, 40, opts)
	if len(got) != 1 || got[0] != cmdLine {
		t.Fatalf("expected command line kept whole, got %q", got)
	}

	why := "the directory holds files this service did not create, so it cannot be overwritten"
	painted := Paint(true, Dim, "  "+why)
	wrapped := WrapLines(painted, MinWidth)
	plain := WrapLines("  "+why, MinWidth)
	var vis []string
	for _, l := range wrapped {
		vis = append(vis, Visible(l))
	}
	if !reflect.DeepEqual(vis, plain) {
		t.Fatalf("painted wrap %q != plain wrap %q", vis, plain)
	}
}
