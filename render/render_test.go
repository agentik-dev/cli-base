package render

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/agentik-dev/cli-base/term"
)

func TestTablePriorityShrinkAndPlainParity(t *testing.T) {
	cols := []Column{
		{Label: "SERVICE", Priority: 1, Least: 8, Cut: Whole},
		{Label: "STATE", Priority: 1, Least: 7, Cut: Head},
		{Label: "RESTARTS", Priority: 2, Least: 8, Align: Right, Cut: Whole},
		{Label: "DETAIL", Priority: 3, Least: 16, Cut: Wrap},
	}
	rows := []Row{
		{State: term.OK, Cells: []string{"idp-server", "healthy", "0", "forward-auth ready on 127.0.0.1:9091"}},
		{State: term.Unknown, Cells: []string{"backup", "unknown", "", "probe timed out after 2s"}},
	}

	// At 44 cols, lower-priority DETAIL drops beneath row without losing facts.
	narrow := strings.Join(Table("Services", cols, rows, term.Mode{Surface: term.Screen}, 44), "\n")
	if !strings.Contains(narrow, "DETAIL: forward-auth ready on") || !strings.Contains(narrow, "127.0.0.1:9091") {
		t.Fatalf("expected dropped DETAIL cell beneath row at 44 cols:\n%s", narrow)
	}

	// Colored Screen stripped == uncolored Screen byte-for-byte.
	uncolored := string(Static(Frame{Title: "Services", Columns: cols, Rows: rows}, term.Mode{Surface: term.Screen}, 80))
	for _, tier := range []term.ColorTier{term.Color16, term.Color256, term.ColorTrue} {
		colored := string(Static(Frame{Title: "Services", Columns: cols, Rows: rows}, term.Mode{Surface: term.Screen, Color: true, Tier: tier}, 80))
		if term.Visible(colored) != uncolored {
			t.Fatalf("tier %v Static stripped != uncolored:\ngot:\n%s\nwant:\n%s", tier, term.Visible(colored), uncolored)
		}
	}

	// Plain keeps every cell unwrapped with zero headers or rules.
	plain := string(Static(Frame{Title: "Services", Columns: cols, Rows: rows}, term.Mode{Surface: term.Plain}, 60))
	if strings.Contains(plain, "SERVICE") || strings.Contains(plain, "\033[") {
		t.Fatalf("Plain table emitted header or escape:\n%s", plain)
	}
}

func TestReadingAndEmptySection(t *testing.T) {
	dur := 350 * time.Millisecond
	rd := Reading{
		Header:  "nodectl status",
		Grade:   "degraded",
		Need:    Count(1),
		Unknown: Count(1),
		Pass:    Count(12),
		Elapsed: &dur,
		At:      "vault-01",
		Rows: []ReadingRow{
			{State: term.OK, Label: "proxy", Finding: "ready"},
			{State: term.Warn, Label: "tls", Finding: "certificate expires in 4 days", Fix: "sudo /usr/local/bin/renew-cert", AtRemote: true},
			{State: term.Unknown, Label: "backup", Finding: "probe did not answer"},
		},
		More: "12 checks passed; run nodectl status --all",
	}
	lines := rd.Lines(term.Mode{Surface: term.Screen}, 80)
	joined := strings.Join(lines, "\n")
	if strings.Contains(joined, "proxy") {
		t.Fatalf("expected OK row hidden in quiet reading:\n%s", joined)
	}
	if !strings.Contains(joined, "fix: sudo /usr/local/bin/renew-cert") || !strings.Contains(joined, "at   vault-01") {
		t.Fatalf("expected fix + at row in reading:\n%s", joined)
	}

	empty := strings.Join(EmptySection("services", "nodectl catalog", "https://example.org/docs#services", term.Mode{Surface: term.Plain}, 80), "\n")
	if !strings.Contains(empty, "none yet") || !strings.Contains(empty, "nodectl catalog") || !strings.Contains(empty, "https://example.org/docs#services") {
		t.Fatalf("unexpected EmptySection:\n%s", empty)
	}
}

func TestTreeAndStripUnknownStillness(t *testing.T) {
	nodes := []TreeNode{
		{
			State:  term.Done,
			Label:  "Wave 1",
			Closed: true,
			Children: []TreeNode{
				{State: term.Done, Label: "quiesce proxy", Duration: "1.1s", Closed: true},
			},
		},
		{
			State: term.Unknown,
			Label: "Wave 2: backup probe",
			Live:  true, // must NOT spin or shimmer because State == Unknown
		},
	}
	m := term.Mode{Surface: term.Screen, Redraw: true, Color: true, Tier: term.ColorTrue}
	got0 := strings.Join(RenderTree(nodes, m, 80, 0), "\n")
	got5 := strings.Join(RenderTree(nodes, m, 80, 5), "\n")
	if got0 != got5 {
		t.Fatalf("Unknown tree node changed across frames:\n%q\nvs\n%q", got0, got5)
	}

	items := []StripItem{
		{State: term.Done, Label: "preflight"},
		{State: term.Done, Label: "upload"},
		{State: term.Warn, Label: "confirm"},
		{State: term.Transition, Label: "restart", Live: true},
	}
	narrowStrip := term.Visible(Strip(items, m, 24, 2))
	if !strings.Contains(narrowStrip, "restart") {
		t.Fatalf("expected active step label preserved on narrow strip: %q", narrowStrip)
	}
}

func TestRefusalCatalogAndCopySafeCard(t *testing.T) {
	// Ensure no field on Refusal is named Recovery.
	ty := reflect.TypeOf(Refusal{})
	for i := 0; i < ty.NumField(); i++ {
		if ty.Field(i).Name == "Recovery" {
			t.Fatal("Refusal must not have a field named Recovery")
		}
	}

	cat := RefusalCatalog{
		Headlines:       map[string]Heading{"node_unreachable": {"target", "not answering"}},
		LineHeads:       map[string]string{"node_unreachable": "the target stopped answering"},
		StepLabels:      map[string]string{"push": "upload"},
		CommandOpenings: []string{"nodectl ", "sudo "},
		DefaultStepStop: "the workflow stopped",
	}

	ref := Refusal{
		Code:   "node_unreachable",
		Thing:  "vault-01",
		Chosen: true,
		Why:    "dial tcp 192.0.2.20:443: i/o timeout",
		Rows:   []Fact{{Label: "changed", Value: "nothing changed"}},
		Next:   "nodectl --target vault-01 ping",
		Then:   []string{"nodectl --target vault-01 converge"},
		At:     "vault-01",
		Log:    "~/.local/state/nodectl/run-01.jsonl",
	}

	card := ref.CardWith(term.Mode{Surface: term.Screen, Color: true, Tier: term.ColorTrue}, 80, cat)
	var visLines []string
	for _, l := range card {
		visLines = append(visLines, term.Visible(l))
	}
	if visLines[0] != "\u2717 target      \"vault-01\" not answering" {
		t.Fatalf("unexpected card headline: %q", visLines[0])
	}
	// Runnable commands must sit standalone at 4-space indent with zero left rail.
	foundCmd := false
	for _, l := range visLines {
		if l == "    nodectl --target vault-01 ping" {
			foundCmd = true
		}
	}
	if !foundCmd {
		t.Fatalf("expected standalone copy-safe command line in card:\n%s", strings.Join(visLines, "\n"))
	}

	oneLine := ref.LineWith(term.Glyphs.UTF8, cat)
	if !strings.HasPrefix(oneLine, "the target stopped answering (node_unreachable): dial tcp") {
		t.Fatalf("unexpected LineWith: %q", oneLine)
	}
}

func TestClockWordsAndPast(t *testing.T) {
	c := Clock{Elapsed: 121 * time.Second, Due: 120 * time.Second}
	if !c.Past() || c.Words() != "2m1s of 2m" {
		t.Fatalf("Clock past due = (%v, %q), want (true, \"2m1s of 2m\")", c.Past(), c.Words())
	}
	if StepDur(3800*time.Millisecond) != "3.8s" || StepDur(64*time.Second) != "1m4s" {
		t.Fatalf("StepDur unexpected: %q, %q", StepDur(3800*time.Millisecond), StepDur(64*time.Second))
	}
}
