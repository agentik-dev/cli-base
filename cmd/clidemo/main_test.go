package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/agentik-dev/cli-base/cliguard"
	"github.com/agentik-dev/cli-base/live"
	"github.com/agentik-dev/cli-base/term"
)

func TestMain(m *testing.M) {
	restore := cliguard.NeutralizeEnv()
	code := m.Run()
	restore()
	os.Exit(code)
}

func mapEnv(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

func runDemo(t *testing.T, args ...string) string {
	t.Helper()
	return runDemoEnv(t, map[string]string{"COLORTERM": "truecolor", "TERM": "xterm-256color"}, false, args...)
}

func runDemoEnv(t *testing.T, env map[string]string, tty bool, args ...string) string {
	t.Helper()
	var errBuf bytes.Buffer
	cfg, err := parseFlags(args, &errBuf)
	if err != nil {
		t.Fatalf("parseFlags(%v): %v\n%s", args, err, errBuf.String())
	}
	var out bytes.Buffer
	if err := run(context.Background(), cfg, tty, false, mapEnv(env), func() int { return 80 }, &out); err != nil {
		t.Fatalf("run(%v): %v", args, err)
	}
	return out.String()
}

func TestAllScenesAndAliases(t *testing.T) {
	cases := []struct {
		scene string
		want  []string
	}{
		{"all", []string{"Front-Door Welcome & Layered Help", "Motion & Shimmer Lab", "Status & Conformance Dashboard", "Live Install Walk", "Reboot Step Tree", "Refusal & Recovery Card", "Color-Tier & Degradation Matrix"}},
		{"help", []string{"Front-Door Welcome & Layered Help", "Your target on this computer: lab-ops", "vaultctl help inspect", "vaultctl <command> --help"}},
		{"welcome", []string{"Front-Door Welcome & Layered Help", "vaultctl --context lab-ops status"}},
		{"motion", []string{"Motion & Shimmer Lab", "Stale Read Freeze", "Bounded vs Unbounded Progress", "DEC 2026 sync frames="}},
		{"shimmer", []string{"Motion & Shimmer Lab", "Shimmer Wave Across Color Tiers"}},
		{"live", []string{"Motion & Shimmer Lab", "Active Live Region"}},
		{"status", []string{"Status & Conformance Dashboard", "Conformance", "idp-server", "dash.example.org"}},
		{"tables", []string{"Status & Conformance Dashboard", "SERVICE", "STATE", "RESTARTS"}},
		{"install", []string{"Live Install Walk", "Step-Progress Strip", "Interactive Selector Preview"}},
		{"bubbles", []string{"Live Install Walk", "runtime", "activate"}},
		{"reboot", []string{"Reboot Step Tree", "Wave 1: quiesce edge and proxy", "Wave 2: restart stateful services", "Wave 3: remote backup target"}},
		{"trees", []string{"Reboot Step Tree", "restart idp-db", "wait for idp-server readiness"}},
		{"refusal", []string{"Refusal & Recovery Card", "observed_crash_looping", "One-Line Survey / Log Form"}},
		{"degrade", []string{"Color-Tier & Degradation Matrix", "Semantic Palette by ColorTier", "Width-Aware Strip Collapse"}},
		{"palette", []string{"Color-Tier & Degradation Matrix", "Glyph Sets"}},
	}
	for _, tc := range cases {
		t.Run(tc.scene, func(t *testing.T) {
			out := runDemo(t, "--static", "--scene="+tc.scene, "--tier=truecolor", "--width=80", "--ticks=6")
			vis := term.Visible(out)
			if strings.Contains(out, "\033[?1049h") {
				t.Fatalf("scene %q emitted forbidden alternate-screen escape", tc.scene)
			}
			for _, w := range tc.want {
				if !strings.Contains(vis, w) {
					t.Errorf("scene %q missing %q in visible output:\n%s", tc.scene, w, vis)
				}
			}
		})
	}
}

func TestColorTierPlainASCIIAndLiveSync(t *testing.T) {
	tcOut := runDemo(t, "--static", "--scene=all", "--tier=truecolor", "--width=80")
	if !strings.Contains(tcOut, "\033[38;2;") {
		t.Fatalf("truecolor missing 24-bit RGB escape")
	}
	c256 := runDemo(t, "--static", "--scene=all", "--tier=256", "--width=80")
	if !strings.Contains(c256, "\033[38;5;") || strings.Contains(c256, "\033[38;2;") {
		t.Fatalf("256-color escapes unexpected")
	}
	plain := runDemo(t, "--plain", "--scene=all", "--width=80")
	if strings.Contains(plain, "\033[") {
		t.Fatalf("--plain contained ANSI escapes")
	}
	ascii := runDemo(t, "--static", "--ascii", "--tier=none", "--scene=all", "--width=80")
	if strings.Contains(ascii, "\033[") {
		t.Fatalf("--ascii --tier=none contained ANSI escapes")
	}
	for _, want := range []string{"|-", "`-", "| fix", "[+ + +"} {
		if !strings.Contains(ascii, want) {
			t.Errorf("--ascii missing %q", want)
		}
	}

	for _, sc := range []string{"motion", "install", "reboot"} {
		raw := runDemo(t, "--live", "--fast", "--ticks=4", "--scene="+sc, "--tier=truecolor", "--width=80")
		opens, closes := strings.Count(raw, live.SyncBegin), strings.Count(raw, live.SyncEnd)
		if opens == 0 || opens != closes {
			t.Errorf("live %s unbalanced DEC 2026 sync: %d/%d", sc, opens, closes)
		}
		hides, shows := strings.Count(raw, live.HideCursor), strings.Count(raw, live.ShowCursor)
		if hides == 0 || hides != shows {
			t.Errorf("live %s unbalanced cursor hide/show: %d/%d", sc, hides, shows)
		}
	}
}

func TestRefusalCardCopySafety(t *testing.T) {
	cmds := []string{
		"nodectl --target prod-east logs idp-server -n 100",
		"nodectl --target prod-east converge",
		`nodectl --target prod-east drain service --selector idp-server --reason "fix idp config"`,
	}
	out := term.Visible(runDemo(t, "--static", "--scene=refusal", "--width=80", "--tier=truecolor"))
	lines := strings.Split(out, "\n")
	for _, wantCmd := range cmds {
		found := false
		for _, line := range lines {
			if line == "    "+wantCmd {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("copy-safe command line %q not found standalone:\n%s", "    "+wantCmd, out)
		}
	}
}
