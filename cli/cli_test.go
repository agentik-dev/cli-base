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
