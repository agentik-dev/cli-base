package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/agentik-dev/cli-base/buildinfo"
	"github.com/agentik-dev/cli-base/term"
)

// Context carries the resolved surface, terminal geometry, streams, and
// environment for a single verb execution.
type Context struct {
	AppName string
	Verb    string
	JSON    bool
	Mode    term.Mode
	Width   int
	Flags   term.Flags
	Stdout  io.Writer
	Stderr  io.Writer
	Getenv  func(string) string
}

// EmitJSON writes doc as JSON to ctx.Stdout and returns code.
func (c *Context) EmitJSON(doc any, code int) int {
	return EmitJSON(c.Stdout, doc, code)
}

// VerbFunc executes a verb and returns its process exit code.
type VerbFunc func(ctx *Context, args []string) int

// VerbSpec describes one subcommand registered on an App.
type VerbSpec struct {
	Summary string
	Usage   string
	Local   bool // Runs locally without contacting any remote target
	Run     VerbFunc
}

// App wires universal surface flags, offline help, version reporting, terminal
// mode resolution, and verb dispatch for a Go CLI.
type App struct {
	Name      string
	Summary   string
	EnvPrefix string
	Exits     Exits
	Verbs     map[string]VerbSpec
	VerbOrder []string
	Terminal  term.Terminal
	Stdout    io.Writer
	Stderr    io.Writer
	Getenv    func(string) string
}

// Run parses universal flags, handles offline help/version, resolves term.Mode,
// and dispatches the selected verb.
func (a *App) Run(args []string) int {
	exits := a.Exits.normalized()
	stdout := a.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := a.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	getenv := a.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	tm := a.Terminal
	if tm == nil {
		tm = term.System(getenv)
	}

	flags, rest, showHelp, showVersion, flagErr := extractGlobalFlags(args)
	if flagErr != nil {
		fmt.Fprintf(stderr, "%s: %v\nRun '%s help' for usage.\n", a.name(), flagErr, a.name())
		return exits.Usage
	}

	accEnv := "CLI_ACCESSIBLE"
	if a.EnvPrefix != "" {
		accEnv = strings.TrimSuffix(a.EnvPrefix, "_") + "_ACCESSIBLE"
	}
	mode, err := term.ChooseWith(flags, tm.IsTerminal(), getenv, term.ChooseOpts{AccessibleEnv: accEnv})
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", a.name(), err)
		return exits.Usage
	}

	if showVersion && len(rest) == 0 {
		return a.runVersion(stdout, mode.Surface == term.JSON, exits)
	}

	if len(rest) == 0 {
		if showHelp {
			a.printRootHelp(stdout)
			return exits.OK
		}
		a.printRootHelp(stderr)
		return exits.Usage
	}

	verb := rest[0]
	verbArgs := rest[1:]

	if verb == "help" {
		if len(verbArgs) == 0 {
			a.printRootHelp(stdout)
			return exits.OK
		}
		if len(verbArgs) > 1 {
			return a.refuseArgument(stderr, "help", verbArgs[1], exits)
		}
		return a.printVerbHelp(stdout, stderr, verbArgs[0], exits)
	}

	if verb == "version" {
		if len(verbArgs) > 0 {
			return a.refuseArgument(stderr, "version", verbArgs[0], exits)
		}
		if showHelp {
			a.printBuiltinVerbHelp(stdout, "version", "Print build and version metadata")
			return exits.OK
		}
		return a.runVersion(stdout, mode.Surface == term.JSON, exits)
	}

	spec, ok := a.Verbs[verb]
	if !ok {
		fmt.Fprintf(stderr, "%s: unknown command %q\nRun '%s help' for available commands.\n", a.name(), verb, a.name())
		return exits.Usage
	}
	if showHelp {
		return a.printVerbHelp(stdout, stderr, verb, exits)
	}
	if spec.Run == nil {
		fmt.Fprintf(stderr, "%s %s: verb has no Run handler\n", a.name(), verb)
		return exits.Usage
	}

	ctx := &Context{
		AppName: a.name(),
		Verb:    verb,
		JSON:    mode.Surface == term.JSON,
		Mode:    mode,
		Width:   term.TermWidth(tm),
		Flags:   flags,
		Stdout:  stdout,
		Stderr:  stderr,
		Getenv:  getenv,
	}
	return spec.Run(ctx, verbArgs)
}

func (a *App) name() string {
	if a.Name != "" {
		return a.Name
	}
	return "cli"
}

func (a *App) orderedVerbs() []string {
	if len(a.VerbOrder) > 0 {
		var out []string
		seen := map[string]bool{}
		for _, k := range a.VerbOrder {
			if _, ok := a.Verbs[k]; ok && !seen[k] {
				out = append(out, k)
				seen[k] = true
			}
		}
		var extra []string
		for k := range a.Verbs {
			if !seen[k] {
				extra = append(extra, k)
			}
		}
		slices.Sort(extra)
		return append(out, extra...)
	}
	keys := make([]string, 0, len(a.Verbs))
	for k := range a.Verbs {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// refuseArgument names the first argument a built-in verb does not read and
// returns the usage exit code.
func (a *App) refuseArgument(stderr io.Writer, verb, arg string, exits Exits) int {
	fmt.Fprintf(stderr, "%s %s: unexpected argument %q\nRun '%s help' for usage.\n", a.name(), verb, arg, a.name())
	return exits.Usage
}

func (a *App) runVersion(stdout io.Writer, asJSON bool, exits Exits) int {
	if asJSON {
		return EmitJSON(stdout, buildinfo.Current(a.name(), ""), exits.OK)
	}
	fmt.Fprintln(stdout, buildinfo.Summary(a.name()))
	return exits.OK
}

func (a *App) printRootHelp(w io.Writer) {
	if a.Summary != "" {
		fmt.Fprintf(w, "%s: %s\n\n", a.name(), a.Summary)
	} else {
		fmt.Fprintf(w, "%s\n\n", a.name())
	}
	fmt.Fprintf(w, "Usage:\n  %s <command> [flags]\n\n", a.name())
	fmt.Fprintln(w, "Commands:")
	verbs := a.orderedVerbs()
	pad := len("version")
	for _, v := range verbs {
		pad = max(pad, len(v))
	}
	for _, v := range verbs {
		fmt.Fprintf(w, "  %-*s  %s\n", pad, v, a.Verbs[v].Summary)
	}
	if _, hasVer := a.Verbs["version"]; !hasVer {
		fmt.Fprintf(w, "  %-*s  %s\n", pad, "version", "Print build and version metadata")
	}
	fmt.Fprintf(w, "  %-*s  %s\n", pad, "help", "Show help for any command")
	fmt.Fprintln(w, "\nGlobal Flags:")
	fmt.Fprintln(w, "  --json        Emit structured JSON on stdout")
	fmt.Fprintln(w, "  --plain       Emit plain tab/line output with no ANSI escapes")
	fmt.Fprintln(w, "  --color       Force ANSI color outside --plain and --json")
	fmt.Fprintln(w, "  --ascii       Use single-column ASCII marks and rules")
	fmt.Fprintln(w, "  --accessible  Disable in-place redraws and spinners for screen readers")
	fmt.Fprintln(w, "  --no-input    Never prompt on stdin; list choices and exit")
	fmt.Fprintln(w, "  -h, --help    Show help and exit")
}

func (a *App) printVerbHelp(stdout, stderr io.Writer, verb string, exits Exits) int {
	if verb == "version" {
		if _, ok := a.Verbs["version"]; !ok {
			a.printBuiltinVerbHelp(stdout, "version", "Print build and version metadata")
			return exits.OK
		}
	}
	spec, ok := a.Verbs[verb]
	if !ok {
		fmt.Fprintf(stderr, "%s: unknown command %q\n", a.name(), verb)
		return exits.Usage
	}
	a.printBuiltinVerbHelp(stdout, verb, spec.Summary)
	if spec.Usage != "" {
		fmt.Fprintf(stdout, "\n%s\n", strings.TrimRight(spec.Usage, "\n"))
	}
	return exits.OK
}

func (a *App) printBuiltinVerbHelp(w io.Writer, verb, summary string) {
	if summary != "" {
		fmt.Fprintf(w, "%s %s: %s\n\n", a.name(), verb, summary)
	}
	fmt.Fprintf(w, "Usage:\n  %s %s [flags]\n", a.name(), verb)
}

// ParseFlags creates a silent FlagSet for verb that writes no default banner on
// error, allowing the caller to print a structured refusal and exit Exits.Usage.
func ParseFlags(name string, configure func(fs *flag.FlagSet), args []string) ([]string, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if configure != nil {
		configure(fs)
	}
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	return fs.Args(), nil
}

func extractGlobalFlags(args []string) (f term.Flags, rest []string, help, version bool, err error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		if name, val, hasEq := strings.Cut(arg, "="); hasEq && isGlobalBoolFlag(name) {
			b, berr := parseBoolFlag(name, val)
			if berr != nil {
				return f, nil, false, false, berr
			}
			applyGlobalBool(&f, &help, &version, name, b)
			continue
		}
		if isGlobalBoolFlag(arg) {
			applyGlobalBool(&f, &help, &version, arg, true)
			continue
		}
		rest = append(rest, arg)
	}
	return f, rest, help, version, nil
}

func isGlobalBoolFlag(arg string) bool {
	switch arg {
	case "--json", "--plain", "--color", "--ascii", "--accessible", "--no-input", "-h", "--help", "--version":
		return true
	}
	return false
}

func parseBoolFlag(name, val string) (bool, error) {
	switch strings.ToLower(val) {
	case "1", "true", "yes", "on":
		return true, nil
	case "0", "false", "no", "off":
		return false, nil
	}
	return false, fmt.Errorf("invalid boolean value %q for %s", val, name)
}

func applyGlobalBool(f *term.Flags, help, version *bool, name string, val bool) {
	switch name {
	case "--json":
		f.JSON = val
	case "--plain":
		f.Plain = val
	case "--color":
		f.Color = val
	case "--ascii":
		f.ASCII = val
	case "--accessible":
		f.Accessible = val
	case "--no-input":
		f.NoInput = val
	case "-h", "--help":
		*help = val
	case "--version":
		*version = val
	}
}
