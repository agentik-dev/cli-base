package cli

import (
	"bytes"
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestExitGrading(t *testing.T) {
	if got := Grade(false, false); got != ExitOK {
		t.Fatalf("Grade(false,false) = %d, want 0", got)
	}
	if got := Grade(false, true); got != ExitUnknown {
		t.Fatalf("Grade(false,true) = %d, want 3", got)
	}
	if got := Grade(true, true); got != ExitFail {
		t.Fatalf("Grade(true,true) = %d, want 1 (fail outranks unknown)", got)
	}
}

func TestKnobPrecedenceAndPathErrorUnwrap(t *testing.T) {
	k := Knob{
		Flag:    "config",
		Env:     "NODECTL_CONFIG",
		Default: "~/etc/nodectl.json",
		What:    "config file",
		Tool:    "nodectl",
	}
	env := func(key string) string {
		switch key {
		case "HOME":
			return "/tmp/fakehome"
		case "NODECTL_CONFIG":
			return "~/env/nodectl.json"
		}
		return ""
	}
	def := k.ResolveEnv("", false, func(key string) string {
		if key == "HOME" {
			return "/tmp/fakehome"
		}
		return ""
	})
	if def.Value != "/tmp/fakehome/etc/nodectl.json" || def.Source != "default" {
		t.Fatalf("default resolve = %+v", def)
	}
	fromEnv := k.ResolveEnv("", false, env)
	if fromEnv.Value != "/tmp/fakehome/env/nodectl.json" || fromEnv.Source != "NODECTL_CONFIG" {
		t.Fatalf("env resolve = %+v", fromEnv)
	}
	fromFlag := k.ResolveEnv("/explicit/nodectl.json", true, env)
	if fromFlag.Value != "/explicit/nodectl.json" || fromFlag.Source != "--config" {
		t.Fatalf("flag resolve = %+v", fromFlag)
	}

	missing := Setting{Knob: k, Value: filepath.Join(t.TempDir(), "missing.json"), Source: "--config"}
	err := missing.RequireFile("verify")
	var pe *fs.PathError
	if err == nil || !errors.As(err, &pe) {
		t.Fatalf("RequireFile missing should unwrap *fs.PathError, got %v", err)
	}
	if strings.Contains(err.Error(), "\u2014") {
		t.Fatalf("refusal must contain zero em-dashes: %q", err.Error())
	}
}

func TestConfirmWriteAndNoTTYRefusal(t *testing.T) {
	var prompt bytes.Buffer
	if err := ConfirmWriteFrom(strings.NewReader("prod-east\n"), &prompt, false, "prod-east"); !errors.Is(err, ErrNoTerminal) {
		t.Fatalf("non-TTY ConfirmWriteFrom = %v, want ErrNoTerminal", err)
	}
	if err := ConfirmWriteFrom(strings.NewReader("wrong\n"), &prompt, true, "prod-east"); err == nil {
		t.Fatalf("mismatched target should fail")
	}
	prompt.Reset()
	if err := ConfirmWriteFrom(strings.NewReader("prod-east\n"), &prompt, true, "prod-east"); err != nil {
		t.Fatalf("matching target failed: %v", err)
	}
	ref := NoTTYRefusal("apply", "prod-east")
	if !strings.Contains(ref, "no -y or --yes") || strings.Contains(ref, "\u2014") {
		t.Fatalf("NoTTYRefusal unexpected: %q", ref)
	}
}

func TestAppDispatchHelpVersionAndJSONParity(t *testing.T) {
	var out, errOut bytes.Buffer
	app := &App{
		Name:      "nodectl",
		Summary:   "Manage cluster nodes",
		EnvPrefix: "NODECTL",
		Stdout:    &out,
		Stderr:    &errOut,
		Getenv:    func(string) string { return "" },
		Verbs: map[string]VerbSpec{
			"status": {
				Summary: "Check node health",
				Run: func(ctx *Context, args []string) int {
					if ctx.JSON {
						return ctx.EmitJSON(map[string]any{"schema": 1, "healthy": false}, ExitUnknown)
					}
					ctx.Stdout.Write([]byte("? node  unknown\n"))
					return ExitUnknown
				},
			},
		},
	}

	if code := app.Run([]string{"--help"}); code != ExitOK || !strings.Contains(out.String(), "Commands:") {
		t.Fatalf("--help code=%d out=%q", code, out.String())
	}
	out.Reset()
	if code := app.Run([]string{"version", "--json"}); code != ExitOK || !strings.Contains(out.String(), `"name": "nodectl"`) {
		t.Fatalf("version --json code=%d out=%q", code, out.String())
	}
	out.Reset()
	if code := app.Run([]string{"status", "--json"}); code != ExitUnknown || !strings.Contains(out.String(), `"healthy": false`) {
		t.Fatalf("status --json should preserve ExitUnknown (3), got %d out=%q", code, out.String())
	}
	out.Reset()
	errOut.Reset()
	if code := app.Run([]string{"--json", "--plain", "status"}); code != ExitUsage {
		t.Fatalf("--json --plain conflict code=%d, want %d", code, ExitUsage)
	}
	out.Reset()
	errOut.Reset()
	if code := app.Run([]string{"nosuchverb"}); code != ExitUsage || !strings.Contains(errOut.String(), "unknown command") {
		t.Fatalf("unknown verb code=%d err=%q", code, errOut.String())
	}
}

// runBuiltin runs args on an App whose one verb, "status", fails the test when
// it runs, and returns the exit code and both streams.
func runBuiltin(t *testing.T, exits Exits, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	app := &App{
		Name:   "demo",
		Exits:  exits,
		Stdout: &out,
		Stderr: &errOut,
		Getenv: func(string) string { return "" },
		Verbs: map[string]VerbSpec{
			"status": {
				Summary: "Check node health",
				Run: func(*Context, []string) int {
					t.Errorf("%q ran the status verb", args)
					return ExitFail
				},
			},
		},
	}
	code = app.Run(args)
	return code, out.String(), errOut.String()
}

// Statement 1.2: a usage error exits 2, from the built-in verbs too.
func TestBuiltinVerbsRefuseArgumentsTheyDoNotRead(t *testing.T) {
	cases := []struct {
		args []string
		verb string
		arg  string
	}{
		{[]string{"version", "--nope"}, "version", "--nope"},
		{[]string{"version", "extra"}, "version", "extra"},
		{[]string{"version", "extra", "more"}, "version", "extra"},
		{[]string{"version", "--json", "extra"}, "version", "extra"},
		{[]string{"--json", "version", "--nope"}, "version", "--nope"},
		{[]string{"version", "--nope", "--help"}, "version", "--nope"},
		{[]string{"--version", "version", "extra"}, "version", "extra"},
		{[]string{"version", "--", "--json"}, "version", "--"},
		{[]string{"help", "status", "extra"}, "help", "extra"},
		{[]string{"help", "status", "--nope"}, "help", "--nope"},
		{[]string{"help", "version", "extra"}, "help", "extra"},
		{[]string{"help", "status", "extra", "--help"}, "help", "extra"},
	}
	tables := []struct {
		name  string
		exits Exits
		want  int
	}{
		{"default exits", Exits{}, ExitUsage},
		{"usage 64", Exits{Usage: 64}, 64},
	}
	for _, table := range tables {
		for _, c := range cases {
			t.Run(table.name+"/"+strings.Join(c.args, " "), func(t *testing.T) {
				code, stdout, stderr := runBuiltin(t, table.exits, c.args...)
				if code != table.want {
					t.Errorf("exit code = %d, want %d", code, table.want)
				}
				if stdout != "" {
					t.Errorf("stdout = %q, want it empty", stdout)
				}
				want := "demo " + c.verb + ": unexpected argument \"" + c.arg + "\"\nRun 'demo help' for usage.\n"
				if stderr != want {
					t.Errorf("stderr = %q, want %q", stderr, want)
				}
			})
		}
	}
}

// Statement 1.3: help and version answer without running a verb's handler.
func TestBuiltinVerbsAnswerTheCallsTheyRead(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"version"}, "demo dev ("},
		{[]string{"--version"}, "demo dev ("},
		{[]string{"version", "--plain"}, "demo dev ("},
		{[]string{"version", "--json"}, `"schema": "demo-version/v1"`},
		{[]string{"version", "--help"}, "demo version [flags]"},
		{[]string{"help"}, "Global Flags:"},
		{[]string{"help", "--help"}, "Global Flags:"},
		{[]string{"help", "status"}, "demo status: Check node health"},
		{[]string{"help", "version"}, "demo version [flags]"},
	}
	for _, c := range cases {
		t.Run(strings.Join(c.args, " "), func(t *testing.T) {
			code, stdout, stderr := runBuiltin(t, Exits{Usage: 64}, c.args...)
			if code != ExitOK || stderr != "" || !strings.Contains(stdout, c.want) {
				t.Errorf("code = %d, stdout = %q, stderr = %q, want 0 and stdout holding %q", code, stdout, stderr, c.want)
			}
		})
	}
}
