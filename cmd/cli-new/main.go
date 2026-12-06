// Command cli-new scaffolds a brand-new Go CLI repository built on
// github.com/agentik-dev/cli-base with universal surface flags, offline help,
// version stamping, confirmation-gated writes, and cliguard/clitest tests.
package main

import (
	"flag"
	"fmt"
	"go/format"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/agentik-dev/cli-base/buildinfo"
	"github.com/agentik-dev/cli-base/cli"
)

var validNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func main() {
	os.Exit(newApp(os.Stdout, os.Stderr, os.Getenv).Run(os.Args[1:]))
}

func newApp(stdout, stderr io.Writer, getenv func(string) string) *cli.App {
	return &cli.App{
		Name:      "cli-new",
		Summary:   "Scaffold a new Go CLI built on github.com/agentik-dev/cli-base",
		EnvPrefix: "CLI_NEW",
		Stdout:    stdout,
		Stderr:    stderr,
		Getenv:    getenv,
		VerbOrder: []string{"init"},
		Verbs: map[string]cli.VerbSpec{
			"init": {
				Summary: "Create a new CLI module directory with starter verbs and tests",
				Usage:   "Usage:\n  cli-new init <name> --module <go-module-path> [--env-prefix <PFX>] [--dir <target-dir>] [--replace <local-cli-base-path>]",
				Local:   true,
				Run:     runInit,
			},
		},
	}
}

type initOpts struct {
	name      string
	module    string
	envPrefix string
	dir       string
	replace   string
}

func runInit(ctx *cli.Context, args []string) int {
	var opts initOpts
	// Allow positional <name> either before or after flags.
	var flagArgs []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			flagArgs = append(flagArgs, a)
			if !strings.Contains(a, "=") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				flagArgs = append(flagArgs, args[i])
			}
			continue
		}
		if opts.name == "" {
			opts.name = a
		} else {
			fmt.Fprintf(ctx.Stderr, "cli-new init: unexpected argument %q\n", a)
			return cli.ExitUsage
		}
	}

	rest, err := cli.ParseFlags("init", func(fs *flag.FlagSet) {
		fs.StringVar(&opts.module, "module", "", "Go module path (required)")
		fs.StringVar(&opts.envPrefix, "env-prefix", "", "Environment variable prefix (default: uppercased <name>)")
		fs.StringVar(&opts.dir, "dir", "", "Target directory (default: ./<name>)")
		fs.StringVar(&opts.replace, "replace", "", "Optional local cli-base directory for go.mod replace directive")
	}, flagArgs)
	if err != nil {
		fmt.Fprintf(ctx.Stderr, "cli-new init: %v\n", err)
		return cli.ExitUsage
	}
	if opts.name == "" && len(rest) > 0 {
		opts.name = rest[0]
		rest = rest[1:]
	}
	if len(rest) > 0 {
		fmt.Fprintf(ctx.Stderr, "cli-new init: unexpected arguments %v\n", rest)
		return cli.ExitUsage
	}
	if !validNameRe.MatchString(opts.name) {
		fmt.Fprintf(ctx.Stderr, "cli-new init: <name> %q must match %s (e.g. nodectl)\n", opts.name, validNameRe.String())
		return cli.ExitUsage
	}
	if strings.TrimSpace(opts.module) == "" {
		fmt.Fprintf(ctx.Stderr, "cli-new init: --module is required (e.g. --module github.com/example/%s)\n", opts.name)
		return cli.ExitUsage
	}
	if opts.envPrefix == "" {
		opts.envPrefix = strings.ToUpper(strings.ReplaceAll(opts.name, "-", "_"))
	}
	opts.envPrefix = strings.TrimSuffix(strings.ToUpper(opts.envPrefix), "_")
	if opts.dir == "" {
		opts.dir = opts.name
	}

	if _, err := os.Stat(filepath.Join(opts.dir, "go.mod")); err == nil {
		fmt.Fprintf(ctx.Stderr, "cli-new init: refused: %s already contains go.mod; choose an empty --dir\n", opts.dir)
		return cli.ExitUsage
	}

	if err := scaffold(opts); err != nil {
		fmt.Fprintf(ctx.Stderr, "cli-new init: %v\n", err)
		return cli.ExitFail
	}

	if ctx.JSON {
		return ctx.EmitJSON(map[string]any{
			"schema":     "cli-new-init/v1",
			"name":       opts.name,
			"module":     opts.module,
			"env_prefix": opts.envPrefix,
			"dir":        opts.dir,
			"cli_base":   buildinfo.Version,
		}, cli.ExitOK)
	}
	fmt.Fprintf(ctx.Stdout, "Initialized %s (%s) in %s\nNext:\n  make -C %s check\n", opts.name, opts.module, opts.dir, opts.dir)
	return cli.ExitOK
}

func scaffold(opts initOpts) error {
	replaceLine := ""
	if opts.replace != "" {
		abs, err := filepath.Abs(opts.replace)
		if err != nil {
			return fmt.Errorf("resolve --replace %q: %w", opts.replace, err)
		}
		replaceLine = "\nreplace github.com/agentik-dev/cli-base => " + filepath.ToSlash(abs) + "\n"
	}

	mainSrc, err := format.Source([]byte(renderMainGo(opts)))
	if err != nil {
		return fmt.Errorf("format generated main.go: %w", err)
	}
	testSrc, err := format.Source([]byte(renderMainTestGo(opts)))
	if err != nil {
		return fmt.Errorf("format generated main_test.go: %w", err)
	}

	files := map[string][]byte{
		"go.mod": []byte(fmt.Sprintf(
			"module %s\n\ngo 1.27.4\n\nrequire github.com/agentik-dev/cli-base v0.1.0\n%s",
			opts.module, replaceLine,
		)),
		"VERSION":    []byte("0.1.0\n"),
		".gitignore": []byte("/dist/\n*.test\n*.out\n"),
		"Makefile":   []byte(renderMakefile(opts)),
		"README.md":  []byte(renderReadme(opts)),
		filepath.Join("cmd", opts.name, "main.go"):      mainSrc,
		filepath.Join("cmd", opts.name, "main_test.go"): testSrc,
	}

	for rel, content := range files {
		full := filepath.Join(opts.dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, content, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func renderMakefile(opts initOpts) string {
	return fmt.Sprintf(`SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c

NAME := %s
MODULE := %s
VERSION := $(shell tr -d '[:space:]' < VERSION)
COMMIT := $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
BUILT := $(shell date -u +%%Y-%%m-%%dT%%H:%%M:%%SZ)
LDFLAGS := -s -w \
	-X github.com/agentik-dev/cli-base/buildinfo.Version=$(VERSION) \
	-X github.com/agentik-dev/cli-base/buildinfo.Commit=$(COMMIT) \
	-X github.com/agentik-dev/cli-base/buildinfo.Built=$(BUILT)
GOFMT_DIRS := cmd

.PHONY: build install fmt vet test check

build:
	@mkdir -p dist
	GOWORK=off go build -trimpath -ldflags "$(LDFLAGS)" -o dist/$(NAME) ./cmd/$(NAME)

install:
	GOWORK=off go install -trimpath -ldflags "$(LDFLAGS)" ./cmd/$(NAME)

fmt:
	@bad=$$(gofmt -l $(GOFMT_DIRS)); if [[ -n "$$bad" ]]; then echo "gofmt needed:"; echo "$$bad"; exit 1; fi

vet:
	GOWORK=off go vet ./...
	GOOS=linux GOARCH=amd64 GOWORK=off go vet ./...
	GOOS=linux GOARCH=arm64 GOWORK=off go vet ./...

test:
	GOWORK=off go test -count=1 ./...

check: fmt vet test
`, opts.name, opts.module)
}

func renderReadme(opts initOpts) string {
	return fmt.Sprintf(`# %s

Command-line interface built on [cli-base](https://github.com/agentik-dev/cli-base).

`+"```sh"+`
make check && make build
./dist/%s status
`+"```"+`

Use it when operating %s from interactive terminals, scripts, or CI pipelines.

## Configuration

| Flag | Environment | Default | Purpose |
| :--- | :--- | :--- | :--- |
| `+"`--config`"+` | `+"`%s_CONFIG`"+` | `+"`~/.config/%s/config.json`"+` | Path to configuration file |
| `+"`--target`"+` | `+"`%s_TARGET`"+` | `+"`local`"+` | Target identifier |
| `+"`--accessible`"+` | `+"`%s_ACCESSIBLE`"+` | unset | Disable live redraws and spinners |
`, opts.name, opts.name, opts.name, opts.envPrefix, opts.name, opts.envPrefix, opts.envPrefix)
}

func renderMainGo(opts initOpts) string {
	return fmt.Sprintf(`package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/agentik-dev/cli-base/cli"
	"github.com/agentik-dev/cli-base/render"
	"github.com/agentik-dev/cli-base/term"
)

var (
	configKnob = cli.Knob{
		Flag:    "config",
		Env:     "%s_CONFIG",
		Default: "~/.config/%s/config.json",
		What:    "config file",
		Tool:    "%s",
	}
	targetKnob = cli.Knob{
		Flag:    "target",
		Env:     "%s_TARGET",
		Default: "local",
		What:    "target",
		Tool:    "%s",
		IsName:  true,
	}
)

func main() {
	os.Exit(newApp(os.Stdout, os.Stderr, nil, os.Getenv).Run(os.Args[1:]))
}

func newApp(stdout, stderr io.Writer, tm term.Terminal, getenv func(string) string) *cli.App {
	return &cli.App{
		Name:      "%s",
		Summary:   "Operate %s resources with conformant human, plain, and JSON output",
		EnvPrefix: "%s",
		Terminal:  tm,
		Stdout:    stdout,
		Stderr:    stderr,
		Getenv:    getenv,
		VerbOrder: []string{"status", "verify", "apply"},
		Verbs: map[string]cli.VerbSpec{
			"status": {
				Summary: "Inspect current conformance and health",
				Usage:   "Flags:\n  --target <name>   Target name (or %s_TARGET)\n  --config <path>   Config file path (or %s_CONFIG)",
				Run:     runStatus,
			},
			"verify": {
				Summary: "Validate local configuration",
				Usage:   "Flags:\n  --config <path>   Config file path (or %s_CONFIG)",
				Local:   true,
				Run:     runVerify,
			},
			"apply": {
				Summary: "Apply pending changes after interactive confirmation",
				Usage:   "Flags:\n  --target <name>   Target name to confirm and update",
				Run:     runApply,
			},
		},
	}
}

func parseCommonFlags(verb string, args []string, getenv func(string) string) (cfgSetting, tgtSetting cli.Setting, err error) {
	var cfgVal, tgtVal string
	var cfgSet, tgtSet bool
	_, err = cli.ParseFlags(verb, func(fs *flag.FlagSet) {
		fs.Func("config", "config path", func(v string) error {
			cfgVal, cfgSet = v, true
			return nil
		})
		fs.Func("target", "target name", func(v string) error {
			tgtVal, tgtSet = v, true
			return nil
		})
	}, args)
	if err != nil {
		return cli.Setting{}, cli.Setting{}, err
	}
	return configKnob.ResolveEnv(cfgVal, cfgSet, getenv), targetKnob.ResolveEnv(tgtVal, tgtSet, getenv), nil
}

func runStatus(ctx *cli.Context, args []string) int {
	cfg, tgt, err := parseCommonFlags("status", args, ctx.Getenv)
	if err != nil {
		fmt.Fprintf(ctx.Stderr, "%s status: %%v\n", err)
		return cli.ExitUsage
	}
	if ctx.JSON {
		return ctx.EmitJSON(map[string]any{
			"schema": "%s-status/v1",
			"target": tgt.Value,
			"config": cfg.Value,
			"grade":  "healthy",
			"checks": []map[string]any{
				{"name": "agent", "state": "ok", "detail": "ready"},
			},
		}, cli.ExitOK)
	}
	elapsed := 12 * time.Millisecond
	g := term.Glyphs.For(ctx.Mode)
	rd := render.Reading{
		Header:  "%s status " + g.Progress + " " + tgt.Value,
		Grade:   "healthy",
		Pass:    render.Count(1),
		Elapsed: &elapsed,
	}
	for _, line := range rd.Lines(ctx.Mode, ctx.Width) {
		fmt.Fprintln(ctx.Stdout, line)
	}
	cols := []render.Column{
		{Label: "CHECK", Priority: 1, Least: 8, Cut: render.Whole},
		{Label: "STATE", Priority: 1, Least: 7, Cut: render.Head},
		{Label: "DETAIL", Priority: 2, Least: 12, Cut: render.Wrap},
	}
	rows := []render.Row{
		{State: term.OK, Cells: []string{"agent", "healthy", "config " + cfg.Source}},
	}
	for _, line := range render.Table("", cols, rows, ctx.Mode, ctx.Width) {
		fmt.Fprintln(ctx.Stdout, line)
	}
	return cli.ExitOK
}

func runVerify(ctx *cli.Context, args []string) int {
	cfg, _, err := parseCommonFlags("verify", args, ctx.Getenv)
	if err != nil {
		fmt.Fprintf(ctx.Stderr, "%s verify: %%v\n", err)
		return cli.ExitUsage
	}
	if err := cfg.RequireFile("verify"); err != nil {
		ref := render.Refusal{
			What:            "verify refused",
			Why:             err.Error(),
			Next:            "%s verify --config <path>",
			NextCommand:     true,
			CommandOpenings: []string{"%s "},
		}
		if ctx.JSON {
			return ctx.EmitJSON(map[string]any{
				"schema": "%s-verify/v1",
				"valid":  false,
				"error":  err.Error(),
			}, cli.ExitFail)
		}
		for _, line := range ref.Card(ctx.Mode, ctx.Width) {
			fmt.Fprintln(ctx.Stderr, line)
		}
		return cli.ExitFail
	}
	if ctx.JSON {
		return ctx.EmitJSON(map[string]any{
			"schema": "%s-verify/v1",
			"valid":  true,
			"config": cfg.Value,
		}, cli.ExitOK)
	}
	g := term.Glyphs.For(ctx.Mode)
	fmt.Fprintf(ctx.Stdout, "%%s %%s valid\n", term.PaintToken(ctx.Mode, term.TokenOK, g.Done), cfg.Value)
	return cli.ExitOK
}

func runApply(ctx *cli.Context, args []string) int {
	_, tgt, err := parseCommonFlags("apply", args, ctx.Getenv)
	if err != nil {
		fmt.Fprintf(ctx.Stderr, "%s apply: %%v\n", err)
		return cli.ExitUsage
	}
	if err := cli.ConfirmWriteTTY(tgt.Value); err != nil {
		fmt.Fprintln(ctx.Stderr, cli.NoTTYRefusal("apply", tgt.Value))
		return cli.ExitUsage
	}
	g := term.Glyphs.For(ctx.Mode)
	fmt.Fprintf(ctx.Stdout, "%%s applied changes to %%s\n", term.PaintToken(ctx.Mode, term.TokenOK, g.Done), tgt.Value)
	return cli.ExitOK
}
`,
		opts.envPrefix, opts.name, opts.name,
		opts.envPrefix, opts.name,
		opts.name, opts.name, opts.envPrefix,
		opts.envPrefix, opts.envPrefix,
		opts.envPrefix,
		opts.name,
		opts.name,
		opts.name,
		opts.name,
		opts.name, opts.name,
		opts.name,
		opts.name,
		opts.name,
	)
}

func renderMainTestGo(opts initOpts) string {
	return fmt.Sprintf(`package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agentik-dev/cli-base/cli"
	"github.com/agentik-dev/cli-base/cliguard"
	"github.com/agentik-dev/cli-base/clitest"
	"github.com/agentik-dev/cli-base/term"
)

func TestMain(m *testing.M) {
	restore := cliguard.NeutralizeEnv("%s_CONFIG", "%s_TARGET", "%s_ACCESSIBLE")
	code := m.Run()
	restore()
	os.Exit(code)
}

func TestStyleAndRepoGuards(t *testing.T) {
	root := cliguard.RepoRoot(t)
	cliguard.DirectRequires(t, filepath.Join(root, "go.mod"), "github.com/agentik-dev/cli-base")
	cliguard.GofmtClean(t, root)
	cliguard.GofmtDirs(t, root, filepath.Join(root, "Makefile"), "GOFMT_DIRS")
	cliguard.NoRetiredGlyphs(t, root)
	cliguard.MarksRoute(t, cliguard.MarksRouteOpts{
		Root:        root,
		CommandDirs: []string{"cmd"},
	}, root)
	cliguard.KnobRows(t, root, "%s", filepath.Join(root, "README.md"), func() []string {
		return []string{"config", "target", "accessible"}
	})
}

func TestSurfaceParityAndConfirmRefusal(t *testing.T) {
	prevOpen := cli.OpenTTY
	cli.OpenTTY = func() (*os.File, error) { return nil, errors.New("no tty in test") }
	defer func() { cli.OpenTTY = prevOpen }()

	runWith := func(ft clitest.FakeTerminal, args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		app := newApp(&out, &errOut, ft, ft.Getenv)
		code := app.Run(args)
		return code, out.String(), errOut.String()
	}

	colorTerm := clitest.FakeTerminal{
		Cols:    80,
		EndsVal: term.Ends{Stdout: true, Stdin: true},
		Env:     map[string]string{"COLORTERM": "truecolor"},
	}
	noColorTerm := clitest.FakeTerminal{
		Cols:    80,
		EndsVal: term.Ends{Stdout: true, Stdin: true},
		Env:     map[string]string{"NO_COLOR": "1"},
	}

	cCode, cOut, _ := runWith(colorTerm, "status")
	uCode, uOut, _ := runWith(noColorTerm, "status")
	if cCode != cli.ExitOK || uCode != cli.ExitOK {
		t.Fatalf("status codes = %%d / %%d, want 0", cCode, uCode)
	}
	clitest.AssertColorCarriesNoFact(t, cOut, uOut)

	pCode, pOut, _ := runWith(colorTerm, "status", "--plain")
	if pCode != cli.ExitOK {
		t.Fatalf("status --plain code = %%d", pCode)
	}
	clitest.AssertPlainClean(t, pOut)

	jCode, jOut, _ := runWith(colorTerm, "version", "--json")
	if jCode != cli.ExitOK || !strings.Contains(jOut, %q) {
		t.Fatalf("version --json code=%%d out=%%q", jCode, jOut)
	}

	aCode, _, aErr := runWith(colorTerm, "apply", "--target", "prod-east")
	if aCode != cli.ExitUsage || !strings.Contains(aErr, "no -y or --yes") {
		t.Fatalf("apply without /dev/tty = %%d err=%%q", aCode, aErr)
	}
}
`,
		opts.envPrefix, opts.envPrefix, opts.envPrefix,
		opts.envPrefix,
		`"name": "`+opts.name+`"`,
	)
}
