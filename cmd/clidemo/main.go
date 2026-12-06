// Command clidemo is a zero-server, zero-network interactive and scriptable
// showcase for the cli-base terminal surface, rendering, live region, and
// prompt packages.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/agentik-dev/cli-base/live"
	"github.com/agentik-dev/cli-base/prompt"
	"github.com/agentik-dev/cli-base/render"
	"github.com/agentik-dev/cli-base/term"
)

type config struct {
	scene  string
	tier   string
	width  int
	ascii  bool
	plain  bool
	fast   bool
	static bool
	liveOn bool
	ticks  int
}

func demoEnv(name string) string {
	switch name {
	case "NO_COLOR":
		return os.Getenv("NO_COLOR")
	case "TERM":
		return os.Getenv("TERM")
	case "COLORTERM":
		return os.Getenv("COLORTERM")
	case "COLUMNS":
		return os.Getenv("COLUMNS")
	case "CI":
		return os.Getenv("CI")
	case "CLI_ACCESSIBLE":
		return os.Getenv("CLI_ACCESSIBLE")
	case "LC_ALL":
		return os.Getenv("LC_ALL")
	case "LC_CTYPE":
		return os.Getenv("LC_CTYPE")
	case "LANG":
		return os.Getenv("LANG")
	}
	return ""
}

func isCharDevice(f *os.File) bool {
	if f == nil {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func main() {
	cfg, err := parseFlags(os.Args[1:], os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "clidemo: %v\n", err)
		os.Exit(2)
	}

	stdoutTTY := isCharDevice(os.Stdout)
	stdinTTY := isCharDevice(os.Stdin)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	animate := shouldAnimate(cfg, stdoutTTY)
	if animate && stdinTTY {
		restore := watchQuitKey(ctx, stop, os.Stdin)
		defer restore()
	}

	if animate {
		defer func() {
			_, _ = io.WriteString(os.Stdout, live.SyncEnd+live.ShowCursor)
		}()
	}

	if err := run(ctx, cfg, stdoutTTY, stdinTTY, demoEnv, term.TerminalColumns, os.Stdout); err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		fmt.Fprintf(os.Stderr, "clidemo: %v\n", err)
		os.Exit(2)
	}
}

func parseFlags(args []string, errOut io.Writer) (config, error) {
	var cfg config
	fs := flag.NewFlagSet("clidemo", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.StringVar(&cfg.scene, "scene", "all", "scene: all|help|motion|status|install|reboot|refusal|degrade (aliases: welcome|palette|shimmer|tables|trees|bubbles|live)")
	fs.StringVar(&cfg.tier, "tier", "auto", "color tier: auto|truecolor|256|16|none")
	fs.IntVar(&cfg.width, "width", 0, "terminal width in columns (0 = auto-detect, default 80)")
	fs.BoolVar(&cfg.ascii, "ascii", false, "force 1-column ASCII glyph fallback")
	fs.BoolVar(&cfg.plain, "plain", false, "plain non-TTY output without chrome or ANSI escapes")
	fs.BoolVar(&cfg.fast, "fast", false, "compressed animation timing for quick live review")
	fs.BoolVar(&cfg.static, "static", false, "deterministic non-animated snapshot output")
	fs.BoolVar(&cfg.liveOn, "live", false, "force animated DEC 2026 synchronized live redraws")
	fs.IntVar(&cfg.ticks, "ticks", 0, "animation frame count or static shimmer tick (0 = default)")
	if err := fs.Parse(args); err != nil {
		return config{}, err
	}
	if _, err := resolveScenes(cfg.scene); err != nil {
		return config{}, err
	}
	if _, err := parseTier(cfg.tier); err != nil {
		return config{}, err
	}
	if cfg.width < 0 {
		return config{}, fmt.Errorf("invalid --width %d: must be >= 0", cfg.width)
	}
	if cfg.ticks < 0 {
		return config{}, fmt.Errorf("invalid --ticks %d: must be >= 0", cfg.ticks)
	}
	return cfg, nil
}

func resolveScenes(name string) ([]string, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "all":
		return []string{"help", "motion", "status", "install", "reboot", "refusal", "degrade"}, nil
	case "help", "welcome":
		return []string{"help"}, nil
	case "motion", "shimmer", "live":
		return []string{"motion"}, nil
	case "status", "tables":
		return []string{"status"}, nil
	case "install", "bubbles":
		return []string{"install"}, nil
	case "reboot", "trees":
		return []string{"reboot"}, nil
	case "refusal":
		return []string{"refusal"}, nil
	case "degrade", "palette":
		return []string{"degrade"}, nil
	default:
		return nil, fmt.Errorf("unknown --scene %q (want all|help|motion|status|install|reboot|refusal|degrade)", name)
	}
}

func parseTier(name string) (term.ColorTier, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "auto":
		return term.ColorNone, nil
	case "truecolor", "true", "24bit":
		return term.ColorTrue, nil
	case "256":
		return term.Color256, nil
	case "16":
		return term.Color16, nil
	case "none", "off":
		return term.ColorNone, nil
	default:
		return term.ColorNone, fmt.Errorf("unknown --tier %q (want auto|truecolor|256|16|none)", name)
	}
}

func shouldAnimate(cfg config, stdoutTTY bool) bool {
	if cfg.static || cfg.plain {
		return false
	}
	if cfg.liveOn {
		return true
	}
	return stdoutTTY
}

func watchQuitKey(ctx context.Context, cancel context.CancelFunc, in *os.File) func() {
	saved := sttySave(in)
	if saved != "" {
		_ = sttyRun(in, "-icanon", "-echo", "min", "1", "time", "0")
	}
	go func() {
		buf := make([]byte, 1)
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			n, err := in.Read(buf)
			if err != nil || n == 0 {
				return
			}
			switch buf[0] {
			case 'q', 'Q', 0x03, 0x1b:
				cancel()
				return
			}
		}
	}()
	return func() {
		if saved != "" {
			_ = sttyRun(in, saved)
		}
	}
}

func sttySave(in *os.File) string {
	cmd := exec.Command("stty", "-g")
	cmd.Stdin = in
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func sttyRun(in *os.File, args ...string) error {
	cmd := exec.Command("stty", args...)
	cmd.Stdin = in
	return cmd.Run()
}

func resolveWidth(cfg config, getenv func(string) string, termCols func() int) int {
	if cfg.width > 0 {
		return cfg.width
	}
	if getenv != nil {
		if s := strings.TrimSpace(getenv("COLUMNS")); s != "" {
			if n, err := strconv.Atoi(s); err == nil && n >= term.MinWidth {
				return n
			}
		}
	}
	if termCols != nil {
		if n := termCols(); n >= term.MinWidth {
			return n
		}
	}
	return term.DefaultWidth
}

func buildMode(cfg config, stdoutTTY, stdinTTY bool, getenv func(string) string) (term.Mode, error) {
	screenEnd := stdoutTTY || cfg.static || cfg.liveOn
	if cfg.plain {
		screenEnd = false
	}
	f := term.Flags{
		Plain: cfg.plain,
		ASCII: cfg.ascii,
	}
	tierArg := strings.ToLower(strings.TrimSpace(cfg.tier))
	if !cfg.plain && tierArg != "" && tierArg != "auto" && tierArg != "none" && tierArg != "off" {
		f.Color = true
	}
	m, err := term.Choose(f, term.Ends{Stdout: screenEnd, Stdin: stdinTTY}, getenv)
	if err != nil {
		return term.Mode{}, err
	}
	if cfg.plain {
		m.Surface = term.Plain
		m.Redraw = false
		m.Color = false
		m.Tier = term.ColorNone
		return m, nil
	}
	switch tierArg {
	case "truecolor", "true", "24bit":
		m.Color = true
		m.Tier = term.ColorTrue
	case "256":
		m.Color = true
		m.Tier = term.Color256
	case "16":
		m.Color = true
		m.Tier = term.Color16
	case "none", "off":
		m.Color = false
		m.Tier = term.ColorNone
	}
	if (cfg.static || cfg.liveOn) && !cfg.plain {
		m.Surface = term.Screen
		termVal := ""
		if getenv != nil {
			termVal = getenv("TERM")
		}
		if termVal != "dumb" && (getenv == nil || getenv("CLI_ACCESSIBLE") == "") {
			m.Redraw = true
		}
	}
	return m, nil
}

type runner struct {
	ctx     context.Context
	cfg     config
	m       term.Mode
	widthFn func() int
	animate bool
	stepDur time.Duration
	out     io.Writer
}

func (r *runner) width() int {
	if r.widthFn != nil {
		if w := r.widthFn(); w > 0 {
			return w
		}
	}
	return term.DefaultWidth
}

func (r *runner) tick() int {
	if r.cfg.ticks > 0 {
		return r.cfg.ticks
	}
	return 8
}

func (r *runner) frames(normal, fast int) int {
	if r.cfg.ticks > 0 {
		return r.cfg.ticks
	}
	if r.cfg.fast {
		return fast
	}
	return normal
}

func (r *runner) sleep() error {
	if !r.animate || r.stepDur <= 0 {
		return nil
	}
	t := time.NewTimer(r.stepDur)
	defer t.Stop()
	select {
	case <-r.ctx.Done():
		return r.ctx.Err()
	case <-t.C:
		return nil
	}
}

func (r *runner) writeln(lines ...string) error {
	if len(lines) == 0 {
		return nil
	}
	_, err := io.WriteString(r.out, strings.Join(lines, "\n")+"\n")
	return err
}

func (r *runner) blank() error {
	_, err := io.WriteString(r.out, "\n")
	return err
}

func run(ctx context.Context, cfg config, stdoutTTY, stdinTTY bool, getenv func(string) string, termCols func() int, out io.Writer) error {
	scenes, err := resolveScenes(cfg.scene)
	if err != nil {
		return err
	}
	m, err := buildMode(cfg, stdoutTTY, stdinTTY, getenv)
	if err != nil {
		return err
	}
	animate := shouldAnimate(cfg, stdoutTTY) && m.Surface == term.Screen && m.Redraw
	stepDur := 85 * time.Millisecond
	if cfg.fast {
		stepDur = 20 * time.Millisecond
	}
	if cfg.liveOn && !stdoutTTY && !cfg.fast {
		stepDur = 0
	}
	widthFn := func() int { return resolveWidth(cfg, getenv, termCols) }
	r := &runner{
		ctx:     ctx,
		cfg:     cfg,
		m:       m,
		widthFn: widthFn,
		animate: animate,
		stepDur: stepDur,
		out:     out,
	}

	if animate && len(scenes) > 1 {
		hint := "cli-base terminal UX showcase  (press q or Ctrl-C to exit)"
		if err := r.writeln(term.PaintToken(m, term.TokenMuted, hint)); err != nil {
			return err
		}
		if err := r.blank(); err != nil {
			return err
		}
	}

	for i, sc := range scenes {
		if err := ctx.Err(); err != nil {
			return err
		}
		if i > 0 {
			if err := r.blank(); err != nil {
				return err
			}
		}
		switch sc {
		case "help":
			err = r.sceneHelp()
		case "motion":
			err = r.sceneMotion()
		case "status":
			err = r.sceneStatus()
		case "install":
			err = r.sceneInstall()
		case "reboot":
			err = r.sceneReboot()
		case "refusal":
			err = r.sceneRefusal()
		case "degrade":
			err = r.sceneDegrade()
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *runner) sceneHelp() error {
	w := r.width()
	if err := r.writeln(render.HeaderBanner(r.m, w, "Front-Door Welcome & Layered Help", "exit 2 welcome + 3-level help")...); err != nil {
		return err
	}
	welcome := render.RenderWelcome(render.WelcomeSpec{
		Name:    "vaultctl",
		Version: "0.1.1",
		State:   term.OK,
		Summary: "Your target on this computer: ",
		Targets: []string{"lab-ops"},
		Commands: []render.WelcomeCmd{
			{Command: "vaultctl --context lab-ops status", Gloss: "how it is doing, and what is left to do"},
		},
		Footers: []render.WelcomeFooter{
			{Label: "Every command", Command: "vaultctl help"},
		},
		CommandOpenings: []string{"vaultctl "},
	}, r.m, w)
	if err := r.writeln(strings.TrimSuffix(welcome, "\n")); err != nil {
		return err
	}
	if err := r.blank(); err != nil {
		return err
	}
	idx := render.RenderHelpIndex(render.HelpIndexSpec{
		Name:       "vaultctl",
		Tagline:    "the client for the vaultd agent",
		Version:    "0.1.1",
		StartTitle: "start here: first setup from this workstation",
		StartWalk: []render.WelcomeCmd{
			{Command: "vaultctl versions", Gloss: "which releases this client can install"},
			{Command: "vaultctl discover", Gloss: "targets on this computer's networks"},
			{Command: "vaultctl --context <name> status", Gloss: "where the target stands, and what to do"},
		},
		Groups: []render.HelpGroupSummary{
			{Name: "start", Summary: "versions, discover, install, upgrade, uninstall"},
			{Name: "inspect", Summary: "status, health, hardware, jobs, job, events, watch"},
			{Name: "flags", Summary: "the global flags and the exit codes"},
			{Name: "all", Summary: "every command's full text"},
		},
		CommandUsage: render.WelcomeCmd{
			Command: "vaultctl <command> --help",
			Gloss:   "one command's own usage",
		},
	}, r.m, w)
	return r.writeln(strings.TrimSuffix(idx, "\n"))
}

func (r *runner) sceneMotion() error {
	w := r.width()
	meta := fmt.Sprintf("tier=%s  %d cols", r.m.EffectiveTier().String(), w)
	if err := r.writeln(render.HeaderBanner(r.m, w, "Motion & Shimmer Lab", meta)...); err != nil {
		return err
	}

	activeFrame := func(stepDone int64, elapsed time.Duration, stale bool) render.Frame {
		wait := ""
		if stale {
			wait = "reconnecting to prod-east (dial timeout, retrying in 2s)"
		}
		return render.Frame{
			Title:    "deploy",
			ID:       "rev-042",
			Status:   "converging",
			Timer:    live.ClockDur(elapsed),
			Declared: 5,
			Step:     render.Clock{Done: stepDone, Total: 5},
			Stale:    stale,
			Wait:     wait,
			Rows: []render.Row{
				{State: term.Done, Closed: true, Cells: []string{"preflight", "done", "1.2s"}},
				{State: term.Done, Closed: true, Cells: []string{"pull", "done", "4.8s"}},
				{
					State: term.Transition,
					Live:  true,
					Cells: []string{"converge", "restarting idp-server and warming health probes", live.ClockDur(elapsed)},
					Clock: render.Clock{Done: stepDone, Total: 5, Unit: "services"},
				},
				{
					State: term.Warn,
					Cells: []string{"verify", "waiting on edge tls probe", "35s"},
					Clock: render.Clock{Elapsed: 35 * time.Second, Due: 30 * time.Second},
				},
				{State: term.Unknown, Cells: []string{"backup", "unknown", ""}},
			},
		}
	}

	finalFrame := render.Frame{
		Title: "deploy  rev-042",
		Columns: []render.Column{
			{Label: "STEP", Priority: 1, Least: 8, Cut: render.Whole},
			{Label: "RESULT", Priority: 1, Least: 10, Cut: render.Wrap},
			{Label: "ELAPSED", Priority: 2, Least: 4, Align: render.Right, Cut: render.Whole},
		},
		Header: true,
		Rows: []render.Row{
			{State: term.Done, Cells: []string{"preflight", "ready on prod-east", "1.2s"}},
			{State: term.Done, Cells: []string{"pull", "images verified", "4.8s"}},
			{State: term.Done, Cells: []string{"converge", "5 of 5 services healthy", "9.1s"}},
			{State: term.Warn, Cells: []string{"verify", "edge certificate expires in 5d", "35s"}},
			{State: term.Unknown, Cells: []string{"backup", "probe unread", "-"}},
		},
	}

	if r.animate {
		liveReg := live.NewLive(r.out, r.m, r.width, true)
		n := r.frames(22, 10)
		staleStart := max(n/2, 2)
		staleEnd := min(staleStart+max(n/4, 2), n-1)
		for i := 0; i < n; i++ {
			stale := i >= staleStart && i < staleEnd
			done := int64(2 + (i*3)/max(n, 1))
			if done > 5 {
				done = 5
			}
			elapsed := time.Duration(4+i/3) * time.Second
			f := activeFrame(done, elapsed, stale)
			f.Foot = []string{
				live.ByteProgress(int64(14_000_000+i*2_200_000), 64_000_000, elapsed, r.m, r.width()),
			}
			if err := liveReg.Draw(f); err != nil {
				_ = liveReg.Clear()
				return err
			}
			if err := r.sleep(); err != nil {
				_ = liveReg.Clear()
				return err
			}
		}
		return liveReg.Close(finalFrame)
	}

	tick := r.tick()
	liveSnap := live.NewLive(io.Discard, r.m, r.width, false)
	liveSnap.Spin = tick

	if err := r.writeln(render.SectionHeader("Active Live Region", "spin="+strconv.Itoa(tick), r.m, w)); err != nil {
		return err
	}
	if err := r.writeln(liveSnap.Lines(activeFrame(3, 6*time.Second, false))...); err != nil {
		return err
	}
	if err := r.blank(); err != nil {
		return err
	}
	if err := r.writeln(render.SectionHeader("Stale Read Freeze", "rows hold still, wait spins", r.m, w)); err != nil {
		return err
	}
	if err := r.writeln(liveSnap.Lines(activeFrame(3, 11*time.Second, true))...); err != nil {
		return err
	}
	if err := r.blank(); err != nil {
		return err
	}
	if err := r.writeln(render.SectionHeader("Bounded vs Unbounded Progress", "BarMode + ByteProgress", r.m, w)); err != nil {
		return err
	}
	bounded := live.ByteProgress(42_600_000, 64_000_000, 3*time.Second, r.m, max(w-13, term.MinWidth))
	unbounded := live.ByteProgress(18_400_000, 0, 5*time.Second, r.m, max(w-13, term.MinWidth))
	if err := r.writeln(
		"  bounded:   "+bounded,
		"  unbounded: "+unbounded,
	); err != nil {
		return err
	}
	if err := r.blank(); err != nil {
		return err
	}
	if err := r.writeln(render.SectionHeader("Shimmer Wave Across Color Tiers", "tick="+strconv.Itoa(tick), r.m, w)); err != nil {
		return err
	}
	phrase := "Converging services on prod-east and checking health probes"
	for _, tc := range tierShowcaseOrder(r.m) {
		tm := r.m
		tm.Color = tc != term.ColorNone
		tm.Tier = tc
		line := fmt.Sprintf("  %-9s  %s", tc.String(), live.Shimmer(phrase, tick, tm))
		if err := r.writeln(line); err != nil {
			return err
		}
	}

	var buf bytes.Buffer
	liveCheck := live.NewLive(&buf, r.m, r.width, true)
	for i := 0; i < 3; i++ {
		_ = liveCheck.Draw(activeFrame(int64(2+i), time.Duration(4+i)*time.Second, false))
	}
	_ = liveCheck.Close(finalFrame)
	raw := buf.String()
	syncOpens := strings.Count(raw, live.SyncBegin)
	syncCloses := strings.Count(raw, live.SyncEnd)
	cursorHides := strings.Count(raw, live.HideCursor)
	cursorShows := strings.Count(raw, live.ShowCursor)
	if err := r.blank(); err != nil {
		return err
	}
	summary := fmt.Sprintf("DEC 2026 sync frames=%d/%d  cursor hide/show=%d/%d  scrollback-only=true",
		syncOpens, syncCloses, cursorHides, cursorShows)
	return r.writeln(term.PaintToken(r.m, term.TokenMuted, summary))
}

func tierShowcaseOrder(m term.Mode) []term.ColorTier {
	if m.Surface != term.Screen {
		return []term.ColorTier{term.ColorNone}
	}
	switch m.EffectiveTier() {
	case term.ColorTrue:
		return []term.ColorTier{term.ColorTrue, term.Color256, term.Color16, term.ColorNone}
	case term.Color256:
		return []term.ColorTier{term.Color256, term.Color16, term.ColorNone}
	case term.Color16:
		return []term.ColorTier{term.Color16, term.ColorNone}
	default:
		return []term.ColorTier{term.ColorNone}
	}
}

func (r *runner) sceneStatus() error {
	w := r.width()
	if err := r.writeln(render.HeaderBanner(r.m, w, "Status & Conformance Dashboard", "prod-east  192.0.2.20")...); err != nil {
		return err
	}

	elapsed := 420 * time.Millisecond
	g := term.Glyphs.For(r.m)
	rd := render.Reading{
		Header:          "nodectl status " + g.Progress + " prod-east",
		Grade:           "degraded",
		Need:            render.Count(1),
		Unknown:         render.Count(1),
		Pass:            render.Count(42),
		Elapsed:         &elapsed,
		CommandOpenings: []string{"nodectl "},
		Under: []string{
			"node: prod-east (192.0.2.20)  node-agent 0.4.2",
		},
		Rows: []render.ReadingRow{
			{
				State:   term.Warn,
				Label:   "edge",
				Finding: "certificate for dash.example.org expires in 5 days",
				Fix:     "nodectl --target prod-east renew-cert --selector edge",
			},
			{
				State:   term.Unknown,
				Label:   "backup",
				Finding: "vault probe timed out; state could not be read",
				Fix:     "nodectl --target prod-east verify --only backup",
			},
		},
		More: "42 checks passed; run nodectl --target prod-east status --all",
	}
	if err := r.writeln(rd.Lines(r.m, w)...); err != nil {
		return err
	}
	if err := r.blank(); err != nil {
		return err
	}

	if err := r.writeln(render.SectionHeader("Conformance", "6 services", r.m, w)); err != nil {
		return err
	}
	cols := []render.Column{
		{Label: "SERVICE", Priority: 1, Least: 10, Cut: render.Whole},
		{Label: "STATE", Priority: 1, Least: 8, Cut: render.Head},
		{Label: "RESTARTS", Priority: 2, Least: 8, Align: render.Right, Cut: render.Whole},
		{Label: "DETAIL", Priority: 3, Least: 18, Cut: render.Wrap},
	}
	rows := []render.Row{
		{State: term.OK, Cells: []string{"idp-server", "healthy", "0", "forward-auth answering on 127.0.0.1:9091"}},
		{State: term.OK, Cells: []string{"idp-db", "healthy", "0", "postgres primary ready on local socket"}},
		{State: term.Warn, Cells: []string{"edge", "degraded", "2", "tls certificate renewal pending for dash.example.org"}},
		{State: term.OK, Cells: []string{"caddy", "healthy", "0", "reverse proxy routing 4 hosts"}},
		{State: term.Unknown, Cells: []string{"vault", "unknown", "-", "probe did not answer within 2s"}},
		{State: term.OK, Cells: []string{"backup", "healthy", "0", "last snapshot 14m ago (verified)"}},
	}
	if err := r.writeln(render.Table("", cols, rows, r.m, w)...); err != nil {
		return err
	}
	if err := r.blank(); err != nil {
		return err
	}

	if err := r.writeln(render.SectionHeader("Sections", "summary badges", r.m, w)); err != nil {
		return err
	}
	badges := strings.Join([]string{
		render.Badge(r.m, term.OK, "4 healthy"),
		render.Badge(r.m, term.Warn, "1 degraded"),
		render.Badge(r.m, term.Unknown, "1 unknown"),
		render.ElapsedBadge(r.m, "420ms", false),
	}, "   ")
	return r.writeln(
		"  "+badges,
		"  "+term.PaintToken(r.m, term.TokenMuted, "services: 6 declared   edge: 1 warning   backup: 1 unread"),
	)
}

func (r *runner) sceneInstall() error {
	w := r.width()
	if err := r.writeln(render.HeaderBanner(r.m, w, "Live Install Walk", "vault-01  v0.4.2")...); err != nil {
		return err
	}

	g := term.Glyphs.For(r.m)
	stepsAt := func(active int) ([]render.StripItem, []term.State) {
		labels := []string{"fetch", "verify", "storage", "runtime", "unit", "activate"}
		items := make([]render.StripItem, len(labels))
		states := make([]term.State, len(labels))
		for i, lbl := range labels {
			switch {
			case i < active:
				items[i] = render.StripItem{State: term.Done, Label: lbl}
				states[i] = term.Done
			case i == active:
				items[i] = render.StripItem{State: term.Transition, Label: lbl, Live: true}
				states[i] = term.Waiting
			default:
				items[i] = render.StripItem{State: term.Waiting, Label: lbl}
				states[i] = term.Waiting
			}
		}
		return items, states
	}

	if r.animate {
		lm := live.Mode{
			Surface: r.m.Surface,
			Redraw:  r.m.Redraw,
			Prompt:  r.m.Prompt,
			Color:   r.m.Color,
			Tier:    r.m.Tier,
			ASCII:   r.m.ASCII,
			Voice:   live.BLUF,
		}
		lw := live.NewWriter(r.out, lm, r.width)
		completed := []string{
			render.Badge(r.m, term.Done, "fetch") + "    bundle node-agent-0.4.2.tar.zst verified  " + render.ElapsedBadge(r.m, "1.1s", false),
			render.Badge(r.m, term.Done, "verify") + "   uploaded 64.0 MB to vault-01  " + render.ElapsedBadge(r.m, "4.5s", false),
		}
		for _, line := range completed {
			if err := lw.Log(live.Event{Line: line}); err != nil {
				return err
			}
		}

		n := r.frames(20, 9)
		for i := 0; i < n; i++ {
			cur := 2 + (i*3)/max(n, 1)
			if cur > 4 {
				cur = 4
			}
			items, states := stepsAt(cur)
			elapsed := time.Duration(2+i/2) * time.Second
			doneBytes := int64(20_000_000 + i*2_200_000)
			if doneBytes > 64_000_000 {
				doneBytes = 64_000_000
			}
			lw.Footer(
				live.ActiveWait(r.m, i, "Configuring /srv/vault and container runtime on vault-01", live.ClockDur(elapsed), r.width()),
				live.ByteProgress(doneBytes, 64_000_000, elapsed, r.m, r.width()),
				render.Strip(items, r.m, r.width(), i),
				render.BubbleStrip(states, cur, "preparing "+items[cur].Label, r.m, r.width()),
			)
			if err := r.sleep(); err != nil {
				_ = lw.Close()
				return err
			}
		}
		if err := lw.Log(live.Event{
			Line: render.Badge(r.m, term.Done, "storage") + "  /srv/vault ready  " + render.ElapsedBadge(r.m, "2.4s", false),
		}); err != nil {
			return err
		}
		if err := lw.Close(); err != nil {
			return err
		}
	} else {
		tick := r.tick()
		items, states := stepsAt(2)
		items[2] = render.StripItem{State: term.Warn, Label: "storage"}
		items[3] = render.StripItem{State: term.Transition, Label: "runtime", Live: true}
		states[2] = term.Warn

		if err := r.writeln(
			render.Badge(r.m, term.Done, "fetch")+"    bundle node-agent-0.4.2.tar.zst verified  "+render.ElapsedBadge(r.m, "1.1s", false),
			render.Badge(r.m, term.Done, "verify")+"   uploaded 64.0 MB to vault-01  "+render.ElapsedBadge(r.m, "4.5s", false),
			live.ActiveWait(r.m, tick, "Checking container runtime socket on vault-01", "6s", w),
			"  "+live.ByteProgress(44_800_000, 64_000_000, 3*time.Second, r.m, max(w-2, term.MinWidth)),
		); err != nil {
			return err
		}
		if err := r.blank(); err != nil {
			return err
		}
		if err := r.writeln(
			render.SectionHeader("Step-Progress Strip", "compact + bubble", r.m, w),
			"  "+render.Strip(items, r.m, max(w-2, 20), tick),
			"  "+render.BubbleStrip(states, 3, "runtime", r.m, max(w-2, 20)),
		); err != nil {
			return err
		}
	}

	if err := r.blank(); err != nil {
		return err
	}
	if err := r.writeln(render.SectionHeader("Interactive Selector Preview", "non-blocking", r.m, w)); err != nil {
		return err
	}
	menu := prompt.Menu{
		Question: "Where should node-agent store its state directory on vault-01?",
		Flag:     "--state-dir",
		Default:  0,
		Options: []prompt.Option{
			{Text: "Create /srv/vault/state directory (recommended)", Value: "/srv/vault/state"},
			{Text: "Use an existing mount under /mnt/data", Value: "/mnt/data/state"},
			{Text: "Inspect free space on each mount first", NoFlag: true, Aside: "(at a terminal only)"},
		},
		Note: "Use arrow keys and Enter at an interactive prompt.",
	}
	sel := prompt.NewSelector(menu)
	return r.writeln(sel.Lines(g, w)...)
}

func (r *runner) sceneReboot() error {
	w := r.width()
	if err := r.writeln(render.HeaderBanner(r.m, w, "Reboot Step Tree", "prod-east  drain + restart")...); err != nil {
		return err
	}

	nodesFor := func(wave2Done bool) []render.TreeNode {
		idpNode := render.TreeNode{
			State:    term.Transition,
			Label:    "wait for idp-server readiness",
			Detail:   "probing 127.0.0.1:9091/healthz",
			Duration: "4.4s",
			Live:     true,
		}
		edgeNode := render.TreeNode{
			State:  term.Waiting,
			Label:  "reattach edge forward-auth",
			Detail: "queued behind idp-server",
		}
		wave2State := term.Transition
		wave2Closed := false
		if wave2Done {
			idpNode = render.TreeNode{
				State:    term.Done,
				Label:    "wait for idp-server readiness",
				Detail:   "200 OK on 127.0.0.1:9091/healthz",
				Duration: "5.1s",
				Closed:   true,
			}
			edgeNode = render.TreeNode{
				State:    term.Done,
				Label:    "reattach edge forward-auth",
				Detail:   "dash.example.org accepting logins",
				Duration: "0.9s",
				Closed:   true,
			}
			wave2State = term.Done
			wave2Closed = true
		}
		return []render.TreeNode{
			{
				State:    term.Done,
				Label:    "Wave 1: quiesce edge and proxy",
				Duration: "3.4s",
				Closed:   true,
				Children: []render.TreeNode{
					{State: term.Done, Label: "drain edge", Detail: "0 active requests", Duration: "1.1s", Closed: true},
					{State: term.Done, Label: "drain caddy", Detail: "connections flushed", Duration: "2.3s", Closed: true},
				},
			},
			{
				State:    wave2State,
				Label:    "Wave 2: restart stateful services",
				Duration: "8.2s",
				Closed:   wave2Closed,
				Children: []render.TreeNode{
					{State: term.Done, Label: "restart idp-db", Detail: "checkpoint clean", Duration: "3.8s", Closed: true},
					idpNode,
					edgeNode,
				},
			},
			{
				State:  term.Unknown,
				Label:  "Wave 3: remote backup target",
				Detail: "probe unread (never spins or shimmers)",
			},
		}
	}

	if err := r.writeln(render.SectionHeader("Execution Tree", "wave 2 of 3", r.m, w)); err != nil {
		return err
	}

	if r.animate {
		liveReg := live.NewLive(r.out, r.m, r.width, true)
		n := r.frames(16, 8)
		for i := 0; i < n; i++ {
			lines := render.RenderTree(nodesFor(false), r.m, r.width(), i)
			if err := liveReg.Draw(render.Frame{Foot: lines}); err != nil {
				_ = liveReg.Clear()
				return err
			}
			if err := r.sleep(); err != nil {
				_ = liveReg.Clear()
				return err
			}
		}
		finalLines := render.RenderTree(nodesFor(true), r.m, r.width(), n)
		return liveReg.Close(render.Frame{Log: finalLines})
	}

	return r.writeln(render.RenderTree(nodesFor(false), r.m, w, r.tick())...)
}

func (r *runner) sceneRefusal() error {
	w := r.width()
	if err := r.writeln(render.HeaderBanner(r.m, w, "Refusal & Recovery Card", "copy-safe left accent")...); err != nil {
		return err
	}

	ref := render.Refusal{
		Code:   "observed_crash_looping",
		Label:  "service",
		Thing:  "idp-server",
		Chosen: true,
		State:  "crash-looping",
		What:   "converge refused",
		Why:    "idp-server exited 1 three times in 45s after a credential update",
		Given:  "idp-server exited 1 three times in 45s after a credential update; converge stopped before touching dependent services.",
		Rows: []render.Fact{
			{Label: "blocking", Value: "edge (depends on idp-server)"},
			{Label: "changed", Value: "nothing changed on prod-east"},
		},
		Next:            "nodectl --target prod-east logs idp-server -n 100",
		NextCommand:     true,
		Then:            []string{"nodectl --target prod-east converge"},
		At:              "prod-east (192.0.2.20)",
		CommandOpenings: []string{"nodectl "},
		Ways: []render.Fact{
			{Label: "drain", Value: `nodectl --target prod-east drain service --selector idp-server --reason "fix idp config"`},
		},
		Log: "/var/log/nodectl/converge-20261205-042.jsonl",
	}

	if err := r.writeln(render.SectionHeader("Screen Card (copy-safe, zero right border)", "", r.m, w)); err != nil {
		return err
	}
	if err := r.writeln(ref.Card(r.m, w)...); err != nil {
		return err
	}
	if err := r.blank(); err != nil {
		return err
	}
	if err := r.writeln(render.SectionHeader("One-Line Survey / Log Form", "Refusal.Line", r.m, w)); err != nil {
		return err
	}
	return r.writeln("  " + ref.Line(term.Glyphs.For(r.m)))
}

func (r *runner) sceneDegrade() error {
	w := r.width()
	if err := r.writeln(render.HeaderBanner(r.m, w, "Color-Tier & Degradation Matrix", "4 tiers + width refit")...); err != nil {
		return err
	}

	if err := r.writeln(render.SectionHeader("Semantic Palette by ColorTier", "9 tokens", r.m, w)); err != nil {
		return err
	}
	tokens := []struct {
		tok  term.Token
		name string
	}{
		{term.TokenAccent, "accent"},
		{term.TokenOK, "ok"},
		{term.TokenWarn, "warn"},
		{term.TokenBroken, "broken"},
		{term.TokenUnknown, "unknown"},
		{term.TokenInfo, "info"},
		{term.TokenMuted, "muted"},
		{term.TokenRule, "rule"},
		{term.TokenTitle, "title"},
	}
	for _, tc := range tierShowcaseOrder(r.m) {
		tm := r.m
		tm.Color = tc != term.ColorNone
		tm.Tier = tc
		parts := make([]string, len(tokens))
		for i, tk := range tokens {
			parts[i] = term.PaintToken(tm, tk.tok, tk.name)
		}
		if err := r.writeln(fmt.Sprintf("  %-9s  %s", tc.String(), strings.Join(parts, " "))); err != nil {
			return err
		}
	}
	if err := r.blank(); err != nil {
		return err
	}

	if err := r.writeln(render.SectionHeader("Glyph Sets", "UTF-8 vs ASCII", r.m, w)); err != nil {
		return err
	}
	for _, pair := range []struct {
		label string
		g     term.GlyphSet
	}{
		{"UTF-8", term.Glyphs.UTF8},
		{"ASCII", term.Glyphs.ASCII},
	} {
		g := pair.g
		if r.m.ASCII && pair.label == "UTF-8" {
			continue
		}
		line := fmt.Sprintf("  %-5s  marks: %s %s %s %s %s %s   lights: %s %s   cursor: %s   bar: %s%s   tree: %s %s   rail: %s",
			pair.label,
			g.Done, g.Broken, g.Attention, g.Unknown, g.Progress, g.Transition,
			g.LightOn, g.LightOff, g.Cursor,
			g.BarDone, g.BarLeft,
			g.TreeBranch, g.TreeLast, g.Accent,
		)
		if err := r.writeln(line); err != nil {
			return err
		}
	}
	if err := r.blank(); err != nil {
		return err
	}

	if err := r.writeln(render.SectionHeader("Width-Aware Strip Collapse", "60 / 80 / 120 cols", r.m, w)); err != nil {
		return err
	}
	items := []render.StripItem{
		{State: term.Done, Label: "fetch"},
		{State: term.Done, Label: "verify"},
		{State: term.Done, Label: "storage"},
		{State: term.Warn, Label: "runtime"},
		{State: term.Transition, Label: "unit", Live: true},
		{State: term.Waiting, Label: "activate"},
	}
	states := []term.State{term.Done, term.Done, term.Done, term.Warn, term.Waiting, term.Waiting}
	for _, sampleW := range []int{44, 60, 80, 120} {
		if sampleW > w && r.cfg.width > 0 {
			continue
		}
		inner := max(sampleW-10, 16)
		if err := r.writeln(
			fmt.Sprintf("  w=%-3d  %s", sampleW, render.Strip(items, r.m, inner, r.tick())),
			fmt.Sprintf("         %s", render.BubbleStrip(states, 4, "unit", r.m, inner)),
		); err != nil {
			return err
		}
	}
	return nil
}
