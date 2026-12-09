// Package acceptance runs cli-base's Gherkin acceptance tests under features/
// with godog. It is its own module so that the library's module stays on the
// Go standard library alone.
package acceptance

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/cucumber/godog"

	"github.com/agentik-dev/cli-base/cli"
	"github.com/agentik-dev/cli-base/clitest"
	"github.com/agentik-dev/cli-base/render"
	"github.com/agentik-dev/cli-base/term"
)

// The report is the Cucumber JSON file the ledger tool's `trace --results`
// and `milestone accept --results` read; `make acceptance` names it.
var report = flag.String("report", "", "write the Cucumber JSON report to this path")

// TestFeatures runs every .feature file under the repository's features/
// folder. It runs from the repository root so that each feature's uri in the
// report is the repo-relative path (features/<name>.feature) the trace reads.
func TestFeatures(t *testing.T) {
	t.Chdir("..")
	format := "pretty"
	if *report != "" {
		format += ",cucumber:" + *report
	}
	suite := godog.TestSuite{
		Name:                "cli-base",
		ScenarioInitializer: initializeScenario,
		Options: &godog.Options{
			Format:   format,
			Paths:    []string{"features"},
			Strict:   true,
			NoColors: true,
			TestingT: t,
		},
	}
	if status := suite.Run(); status != 0 {
		t.Fatalf("godog exited %d", status)
	}
}

// world is one scenario's state: the App under test, its fake terminal, the
// status verb's findings, and what the last runs wrote and returned.
type world struct {
	app     *cli.App
	env     map[string]string
	fail    bool
	unknown bool
	ran     []string

	code       int
	stdout     string
	stderr     string
	prevStdout string
	emitted    int
}

func initializeScenario(sc *godog.ScenarioContext) {
	w := &world{}
	sc.Step(`^an App named "([^"]*)" with the verbs "status", "flags" and "paint"$`, w.anApp)
	sc.Step(`^the status verb finds fail (true|false) and unknown (true|false)$`, w.statusFinds)
	sc.Step(`^the App's exit table is all zeros$`, w.zeroExits)
	sc.Step(`^the terminal's TERM is "([^"]*)" and its COLORTERM is "([^"]*)"$`, w.terminal)
	sc.Step(`^NO_COLOR is set to "([^"]*)"$`, w.noColor)
	sc.Step(`^I run "([^"]*)"$`, w.run)
	sc.Step(`^the exit code is (\d+)$`, w.exitCode)
	sc.Step(`^stdout holds "(.*)"$`, w.stdoutHolds)
	sc.Step(`^stderr holds "(.*)"$`, w.stderrHolds)
	sc.Step(`^no verb ran$`, w.noVerbRan)
	sc.Step(`^stdout is one JSON document$`, w.stdoutIsJSON)
	sc.Step(`^EmitJSON writes (an object|a value with no encoding|an object to a closed writer) with code (\d+)$`, w.emitJSON)
	sc.Step(`^EmitJSON returns (\d+)$`, w.emitReturns)
	sc.Step(`^stdout carries an SGR escape sequence$`, w.carriesSGR)
	sc.Step(`^stdout carries no SGR escape sequence$`, w.carriesNoSGR)
	sc.Step(`^stdout is the previous run's stdout with its SGR removed$`, w.sameText)
}

func (w *world) anApp(name string) error {
	w.env = map[string]string{"TERM": "xterm-256color", "LANG": "en_US.UTF-8"}
	w.app = &cli.App{
		Name:      name,
		Summary:   "an App the acceptance tests drive",
		VerbOrder: []string{"status", "flags", "paint"},
		Verbs: map[string]cli.VerbSpec{
			"status": {Summary: "Grade what the probe found", Local: true, Run: w.statusVerb},
			"flags":  {Summary: "Parse a verb-local flag", Local: true, Run: w.flagsVerb},
			"paint":  {Summary: "Render marks, a rule and a muted line", Local: true, Run: w.paintVerb},
		},
	}
	return nil
}

func (w *world) statusVerb(ctx *cli.Context, _ []string) int {
	w.ran = append(w.ran, "status")
	code := w.app.Exits.Grade(w.fail, w.unknown)
	if ctx.JSON {
		return ctx.EmitJSON(map[string]bool{"fail": w.fail, "unknown": w.unknown}, code)
	}
	fmt.Fprintf(ctx.Stdout, "status: fail %t, unknown %t\n", w.fail, w.unknown)
	return code
}

func (w *world) flagsVerb(ctx *cli.Context, args []string) int {
	w.ran = append(w.ran, "flags")
	if _, err := cli.ParseFlags("flags", func(fs *flag.FlagSet) { fs.Int("depth", 1, "") }, args); err != nil {
		fmt.Fprintf(ctx.Stderr, "%s flags: %v\n", ctx.AppName, err)
		return cli.ExitUsage
	}
	return cli.ExitOK
}

func (w *world) paintVerb(ctx *cli.Context, _ []string) int {
	w.ran = append(w.ran, "paint")
	m := ctx.Mode
	fmt.Fprintln(ctx.Stdout, render.Rule(m, ctx.Width, "Summary"))
	fmt.Fprintln(ctx.Stdout, render.Badge(m, term.OK, "api ready"))
	fmt.Fprintln(ctx.Stdout, render.Badge(m, term.Unknown, "cache unreachable"))
	fmt.Fprintln(ctx.Stdout, render.Badge(m, term.Broken, "disk full"))
	fmt.Fprintln(ctx.Stdout, term.PaintToken(m, term.TokenMuted, "3 checks, 1 unknown"))
	return cli.ExitOK
}

func (w *world) statusFinds(fail, unknown string) error {
	w.fail, w.unknown = fail == "true", unknown == "true"
	return nil
}

func (w *world) zeroExits() error {
	w.app.Exits = cli.Exits{}
	return nil
}

func (w *world) terminal(termName, colorterm string) error {
	w.env["TERM"] = termName
	w.env["COLORTERM"] = colorterm
	return nil
}

func (w *world) noColor(v string) error {
	w.env["NO_COLOR"] = v
	return nil
}

func (w *world) run(command string) error {
	fields := strings.Fields(command)
	if len(fields) == 0 || fields[0] != w.app.Name {
		return fmt.Errorf("command %q does not start with %q", command, w.app.Name)
	}
	fake := clitest.FakeTerminal{Cols: 80, EndsVal: term.Ends{Stdout: true, Stdin: true}, Env: w.env}
	var out, errOut bytes.Buffer
	w.app.Terminal = fake
	w.app.Getenv = fake.Getenv
	w.app.Stdout = &out
	w.app.Stderr = &errOut
	w.ran = nil
	w.prevStdout = w.stdout
	w.code = w.app.Run(fields[1:])
	w.stdout, w.stderr = out.String(), errOut.String()
	return nil
}

func (w *world) exitCode(want int) error {
	if w.code != want {
		return fmt.Errorf("exit code %d, want %d\nstdout:\n%s\nstderr:\n%s", w.code, want, w.stdout, w.stderr)
	}
	return nil
}

func (w *world) stdoutHolds(text string) error {
	if !strings.Contains(w.stdout, text) {
		return fmt.Errorf("stdout lacks %q:\n%s", text, w.stdout)
	}
	return nil
}

func (w *world) stderrHolds(text string) error {
	if !strings.Contains(w.stderr, text) {
		return fmt.Errorf("stderr lacks %q:\n%s", text, w.stderr)
	}
	return nil
}

func (w *world) noVerbRan() error {
	if len(w.ran) != 0 {
		return fmt.Errorf("verbs ran: %v", w.ran)
	}
	return nil
}

func (w *world) stdoutIsJSON() error {
	dec := json.NewDecoder(strings.NewReader(w.stdout))
	var v any
	if err := dec.Decode(&v); err != nil {
		return fmt.Errorf("stdout is no JSON document: %v\n%s", err, w.stdout)
	}
	if dec.More() {
		return fmt.Errorf("stdout holds more than one JSON document:\n%s", w.stdout)
	}
	return nil
}

type closedWriter struct{}

func (closedWriter) Write([]byte) (int, error) { return 0, errors.New("write on a closed writer") }

func (w *world) emitJSON(document, code string) error {
	n, err := strconv.Atoi(code)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	switch document {
	case "an object":
		w.emitted = cli.EmitJSON(&buf, map[string]string{"state": "ok"}, n)
	case "a value with no encoding":
		w.emitted = cli.EmitJSON(&buf, make(chan int), n)
	case "an object to a closed writer":
		w.emitted = cli.EmitJSON(closedWriter{}, map[string]string{"state": "ok"}, n)
	}
	return nil
}

func (w *world) emitReturns(want int) error {
	if w.emitted != want {
		return fmt.Errorf("EmitJSON returned %d, want %d", w.emitted, want)
	}
	return nil
}

func (w *world) carriesSGR() error {
	if !strings.Contains(w.stdout, "\x1b[") {
		return fmt.Errorf("stdout carries no SGR escape sequence:\n%q", w.stdout)
	}
	return nil
}

func (w *world) carriesNoSGR() error {
	if strings.Contains(w.stdout, "\x1b") {
		return fmt.Errorf("stdout carries an escape sequence:\n%q", w.stdout)
	}
	return nil
}

func (w *world) sameText() error {
	if got := term.Visible(w.prevStdout); got != w.stdout {
		return fmt.Errorf("text differs:\nprevious run, SGR removed:\n%s\nthis run:\n%s", got, w.stdout)
	}
	return nil
}
