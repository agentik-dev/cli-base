package cliguard

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSelfGuardsOnCLIBaseRepo(t *testing.T) {
	root := RepoRoot(t)
	StdlibOnly(t, filepath.Join(root, "go.mod"))
	GofmtClean(t, root)
	NoRetiredGlyphs(t, root)
	MarksRoute(t, MarksRouteOpts{
		Root: root,
		AllowedMarkFiles: map[string]bool{
			"term/marks.go": true,
		},
		CommandDirs: []string{"cmd"},
	}, root)
	HermeticEnv(t, HermeticEnvOpts{
		Root: root,
		Dirs: []string{"buildinfo", "term", "render", "prompt", "live", "cli", "clitest", "cmd"},
		AllowedEnv: map[string]string{
			"HOME":               "cli.Knob expands ~/ defaults when getenv(HOME) is empty",
			"CLI_SURFACE_GOLDEN": "clitest.Golden writes golden snapshots only when CLI_SURFACE_GOLDEN=write",
			"NO_COLOR":           "cmd/clidemo demoEnv forwards NO_COLOR to term.Choose",
			"TERM":               "cmd/clidemo demoEnv forwards TERM to term.Choose",
			"COLORTERM":          "cmd/clidemo demoEnv forwards COLORTERM to term.Choose",
			"COLUMNS":            "cmd/clidemo demoEnv forwards COLUMNS to resolveWidth",
			"CI":                 "cmd/clidemo demoEnv forwards CI to term.Choose",
			"CLI_ACCESSIBLE":     "cmd/clidemo demoEnv forwards CLI_ACCESSIBLE to term.Choose",
			"LC_ALL":             "cmd/clidemo demoEnv forwards LC_ALL to term.Choose",
			"LC_CTYPE":           "cmd/clidemo demoEnv forwards LC_CTYPE to term.Choose",
			"LANG":               "cmd/clidemo demoEnv forwards LANG to term.Choose",
		},
	})
}

func TestNeutralizeEnvRestoresPriorState(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("CUSTOM_TEST_VAR", "before")
	restore := NeutralizeEnv("CUSTOM_TEST_VAR")
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		t.Fatalf("expected NO_COLOR unset during NeutralizeEnv")
	}
	if _, ok := os.LookupEnv("CUSTOM_TEST_VAR"); ok {
		t.Fatalf("expected CUSTOM_TEST_VAR unset during NeutralizeEnv")
	}
	restore()
	if got := os.Getenv("NO_COLOR"); got != "1" {
		t.Fatalf("expected NO_COLOR restored to 1, got %q", got)
	}
	if got := os.Getenv("CUSTOM_TEST_VAR"); got != "before" {
		t.Fatalf("expected CUSTOM_TEST_VAR restored to before, got %q", got)
	}
}
