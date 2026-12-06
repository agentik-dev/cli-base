package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agentik-dev/cli-base/cli"
	"github.com/agentik-dev/cli-base/cliguard"
)

func TestMain(m *testing.M) {
	restore := cliguard.NeutralizeEnv()
	code := m.Run()
	restore()
	os.Exit(code)
}

func TestScaffoldedRepoBuildsVetsAndPassesTests(t *testing.T) {
	repoRoot := cliguard.RepoRoot(t)
	tmp := t.TempDir()
	targetDir := filepath.Join(tmp, "samplectl")

	var out, errOut bytes.Buffer
	app := newApp(&out, &errOut, func(string) string { return "" })
	code := app.Run([]string{
		"init", "samplectl",
		"--module", "example.com/samplectl",
		"--env-prefix", "SAMPLECTL",
		"--dir", targetDir,
		"--replace", repoRoot,
	})
	if code != cli.ExitOK {
		t.Fatalf("cli-new init failed (%d): %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Initialized samplectl") {
		t.Fatalf("unexpected stdout: %q", out.String())
	}

	// Refuses to clobber an existing module directory.
	var errOut2 bytes.Buffer
	app2 := newApp(&bytes.Buffer{}, &errOut2, func(string) string { return "" })
	if c2 := app2.Run([]string{"init", "samplectl", "--module", "example.com/samplectl", "--dir", targetDir}); c2 != cli.ExitUsage {
		t.Fatalf("re-init on existing dir returned %d, want %d", c2, cli.ExitUsage)
	}

	// Verify generated module passes go vet and go test (including cliguard + clitest).
	for _, sub := range [][]string{{"vet", "./..."}, {"test", "-count=1", "./..."}} {
		cmd := exec.Command("go", sub...)
		cmd.Dir = targetDir
		cmd.Env = append(os.Environ(), "GOWORK=off")
		combined, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("generated repo `go %s` failed: %v\n%s", strings.Join(sub, " "), err, string(combined))
		}
	}
}
