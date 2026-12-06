package render

import (
	"strings"
	"testing"

	"github.com/agentik-dev/cli-base/term"
)

func TestRenderWelcomeStatesWidthsAndColorParity(t *testing.T) {
	specs := []struct {
		name string
		spec WelcomeSpec
	}{
		{
			name: "none",
			spec: WelcomeSpec{
				Name:    "vaultctl",
				Version: "0.1.36",
				State:   term.Waiting,
				Summary: "No box set up on this computer yet. Three steps set one up:",
				Commands: []WelcomeCmd{
					{Command: "1. vaultctl discover", Gloss: "finds your box on this network"},
					{Command: "2. vaultctl install", Gloss: "sets it up from this computer"},
					{Command: "3. then status", Gloss: "install prints it with your box's name"},
				},
				Footers: []WelcomeFooter{
					{Label: "Next", Command: "vaultctl discover"},
					{Label: "Every command", Command: "vaultctl help"},
				},
				CommandOpenings: []string{"vaultctl "},
			},
		},
		{
			name: "one",
			spec: WelcomeSpec{
				Name:    "vaultctl",
				Version: "0.1.36",
				State:   term.OK,
				Summary: "Your box on this computer: ",
				Targets: []string{"lab-ops"},
				Commands: []WelcomeCmd{
					{Command: "vaultctl --context lab-ops status", Gloss: "how it is doing, and what is left to do"},
				},
				Footers: []WelcomeFooter{
					{Label: "Every command", Command: "vaultctl help"},
				},
				CommandOpenings: []string{"vaultctl "},
			},
		},
		{
			name: "three",
			spec: WelcomeSpec{
				Name:    "vaultctl",
				Version: "0.1.36",
				State:   term.OK,
				Summary: "Boxes on this computer: ",
				Targets: []string{"dsdev", "nas", "attic"},
				Commands: []WelcomeCmd{
					{Command: "vaultctl --context dsdev status", Gloss: "how it is doing, and what is left to do"},
				},
				Footers: []WelcomeFooter{
					{Label: "Every command", Command: "vaultctl help"},
				},
				CommandOpenings: []string{"vaultctl "},
			},
		},
		{
			name: "unread",
			spec: WelcomeSpec{
				Name:    "vaultctl",
				Version: "0.1.36",
				State:   term.Unknown,
				Summary: "The boxes set up on this computer could not be read.",
				Footers: []WelcomeFooter{
					{Label: "Next", Command: "vaultctl context list"},
					{Label: "Every command", Command: "vaultctl help"},
				},
				CommandOpenings: []string{"vaultctl "},
			},
		},
	}

	for _, tc := range specs {
		for _, width := range []int{60, 80, 100} {
			for _, ascii := range []bool{false, true} {
				noColorMode := term.Mode{Surface: term.Screen, ASCII: ascii}
				noColor := RenderWelcome(tc.spec, noColorMode, width)
				lines := strings.Split(strings.TrimSuffix(noColor, "\n"), "\n")
				if len(lines) > 12 {
					t.Errorf("%s w=%d ascii=%v: %d lines exceeds 12:\n%s", tc.name, width, ascii, len(lines), noColor)
				}
				for li, l := range lines {
					if m := term.Measure(l); m > width {
						t.Errorf("%s w=%d ascii=%v line %d width=%d > %d: %q", tc.name, width, ascii, li+1, m, width, l)
					}
				}
				if strings.Contains(noColor, "\033[") {
					t.Errorf("%s w=%d: NO_COLOR emitted ANSI escape", tc.name, width)
				}
				if ascii && strings.ContainsAny(noColor, "\u2500\u25cf\u00b7") {
					t.Errorf("%s w=%d: ASCII mode emitted UTF-8 mark:\n%s", tc.name, width, noColor)
				}
				for _, tier := range []term.ColorTier{term.Color16, term.Color256, term.ColorTrue} {
					cm := term.Mode{Surface: term.Screen, Color: true, Tier: tier, ASCII: ascii}
					colored := RenderWelcome(tc.spec, cm, width)
					if !strings.Contains(colored, "\033[") {
						t.Errorf("%s tier=%v: expected ANSI escapes", tc.name, tier)
					}
					if vis := term.Visible(colored); vis != noColor {
						t.Errorf("%s w=%d tier=%v ascii=%v Visible(color) != noColor:\ngot:\n%s\nwant:\n%s",
							tc.name, width, tier, ascii, vis, noColor)
					}
				}
			}
			plain := RenderWelcome(tc.spec, term.Mode{Surface: term.Plain}, width)
			if strings.Contains(plain, "\033[") || strings.Contains(plain, "\u2500") {
				t.Errorf("%s w=%d: Plain emitted rule or ANSI escape:\n%s", tc.name, width, plain)
			}
		}
	}

	// A long command never wraps across lines when its gloss does not fit.
	longName := strings.Repeat("n", 64)
	longSpec := WelcomeSpec{
		Name:    "vaultctl",
		Version: "0.1.36",
		State:   term.OK,
		Summary: "Your box on this computer: ",
		Targets: []string{longName},
		Commands: []WelcomeCmd{
			{Command: "vaultctl --context " + longName + " status", Gloss: "how it is doing"},
		},
	}
	vis := term.Visible(RenderWelcome(longSpec, term.Mode{Surface: term.Screen, Color: true, Tier: term.ColorTrue}, 80))
	if !strings.Contains(vis, "\n  vaultctl --context "+longName+" status\n") {
		t.Fatalf("expected long command standalone whole on its line, got:\n%s", vis)
	}
}

func TestRenderHelpIndexAndStyleHelpPageInvariants(t *testing.T) {
	idxSpec := HelpIndexSpec{
		Name:       "vaultctl",
		Tagline:    "the client for the vaultd agent",
		Version:    "0.1.36",
		StartTitle: "start here: first setup from this workstation",
		StartWalk: []WelcomeCmd{
			{Command: "vaultctl versions", Gloss: "which releases this client can install"},
			{Command: "vaultctl discover", Gloss: "targets on this computer's networks"},
			{Command: "vaultctl --context <name> status", Gloss: "where the target stands, and what to do"},
		},
		Groups: []HelpGroupSummary{
			{Name: "start", Summary: "versions, discover, install, upgrade, uninstall"},
			{Name: "inspect", Summary: "status, health, hardware, jobs, job, events, watch"},
			{Name: "flags", Summary: "the global flags and the exit codes"},
			{Name: "all", Summary: "every command's full text"},
		},
		CommandUsage: WelcomeCmd{
			Command: "vaultctl <command> --help",
			Gloss:   "one command's own usage",
		},
	}

	for _, width := range []int{60, 80, 100} {
		plain := RenderHelpIndex(idxSpec, term.Mode{Surface: term.Plain}, width)
		if strings.Contains(plain, "\033[") || strings.Contains(plain, "\u2500") {
			t.Fatalf("Plain RenderHelpIndex emitted chrome at w=%d:\n%s", width, plain)
		}
		for _, ascii := range []bool{false, true} {
			noColor := RenderHelpIndex(idxSpec, term.Mode{Surface: term.Screen, ASCII: ascii}, width)
			for li, l := range strings.Split(strings.TrimSuffix(noColor, "\n"), "\n") {
				if m := term.Measure(l); m > width {
					t.Errorf("index w=%d ascii=%v line %d width=%d > %d: %q", width, ascii, li+1, m, width, l)
				}
			}
			for _, tier := range []term.ColorTier{term.Color16, term.Color256, term.ColorTrue} {
				colored := RenderHelpIndex(idxSpec, term.Mode{Surface: term.Screen, Color: true, Tier: tier, ASCII: ascii}, width)
				if term.Visible(colored) != noColor {
					t.Errorf("index w=%d tier=%v ascii=%v Visible(color) != noColor:\ngot:\n%s\nwant:\n%s",
						width, tier, ascii, term.Visible(colored), noColor)
				}
			}
		}
	}

	samplePage := `vaultctl: the client for the vaultd agent

usage: vaultctl [--context N | --socket P] [--json] <command> [args]
       vaultctl <command> --help    that command's own usage.

inspect: what the target is doing now
  status [--all]    the server's state and each finding that needs you.
                    --all lists every check, those that pass among them.
                    exit 0 ok · 1 degraded or broken · 2 decode failure · 3
                    unread target.
                    The runnable spelling:
                      sudo /usr/local/bin/vaultctl status --all
                    contexts enrolled on this computer: lab-ops, dsdev
                    (` + "`vaultctl context list`" + ` says where each one points)
  seat enroll --client "<paste-line>" [--role read-only|operator]
                    [--replace]
                    admit a client's paste-line into the roster.

global:
  --context N       a named target, from ~/.config/vaultctl/contexts/N.json.
  $VAULTCTL_CONTEXT default context when no explicit address is given.

exit codes: for every command whose own line does not say otherwise
  0    answered, and the verdict passed.
  1    a verdict that did not pass.
  2    the client refused before the call.
  3    a named context could not be used.

vaultctl <command> --help for one command's full text
`

	if got := StyleHelpPage(samplePage, "0.1.36", term.Mode{Surface: term.Plain}, 80); got != samplePage {
		t.Fatalf("StyleHelpPage on Plain modified input:\ngot:\n%s\nwant:\n%s", got, samplePage)
	}

	for _, width := range []int{60, 80, 100} {
		for _, ascii := range []bool{false, true} {
			noColor := StyleHelpPage(samplePage, "0.1.36", term.Mode{Surface: term.Screen, ASCII: ascii}, width)
			if strings.Contains(noColor, "\033[") {
				t.Errorf("StyleHelpPage NO_COLOR emitted escape at w=%d", width)
			}
			if ascii && strings.ContainsAny(noColor, "\u2500\u00b7") {
				t.Errorf("StyleHelpPage ASCII emitted UTF-8 glyph at w=%d:\n%s", width, noColor)
			}
			for _, tier := range []term.ColorTier{term.Color16, term.Color256, term.ColorTrue} {
				colored := StyleHelpPage(samplePage, "0.1.36", term.Mode{Surface: term.Screen, Color: true, Tier: tier, ASCII: ascii}, width)
				if !strings.Contains(colored, "\033[") {
					t.Errorf("StyleHelpPage tier=%v missing ANSI escapes", tier)
				}
				if vis := term.Visible(colored); vis != noColor {
					t.Errorf("StyleHelpPage w=%d tier=%v ascii=%v Visible(color) != noColor:\ngot:\n%s\nwant:\n%s",
						width, tier, ascii, vis, noColor)
				}
			}
		}
	}
}
