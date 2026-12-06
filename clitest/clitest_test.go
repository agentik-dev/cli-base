package clitest

import (
	"path/filepath"
	"testing"

	"github.com/agentik-dev/cli-base/live"
	"github.com/agentik-dev/cli-base/term"
)

func TestFakeTerminalAndAssertions(t *testing.T) {
	ft := FakeTerminal{
		Cols:    60,
		EndsVal: term.Ends{Stdout: true, Stdin: true},
		Env:     map[string]string{"COLORTERM": "truecolor"},
	}
	if term.TermWidth(ft) != 60 {
		t.Fatalf("TermWidth(ft) = %d, want 60", term.TermWidth(ft))
	}
	m, err := term.Choose(term.Flags{}, ft.IsTerminal(), ft.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	colored := term.PaintToken(m, term.TokenOK, "healthy")
	AssertColorCarriesNoFact(t, colored, "healthy")
	AssertPlainClean(t, "ok\tservice\thealthy\n")
	AssertSyncBalanced(t, live.SyncBegin+"frame-1\n"+live.SyncEnd+live.SyncBegin+"frame-2\n"+live.SyncEnd)

	dir := t.TempDir()
	t.Setenv("CLI_SURFACE_GOLDEN", "write")
	GoldenWidths(t, dir, "sample", []int{40, 80}, func(w int) []byte {
		return []byte("ok\n")
	})
	t.Setenv("CLI_SURFACE_GOLDEN", "")
	Golden(t, filepath.Join(dir, "sample.w40.golden"), []byte("ok\n"))
	Golden(t, filepath.Join(dir, "sample.w80.golden"), []byte("ok\n"))
}
