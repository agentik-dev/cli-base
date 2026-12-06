// Package term resolves terminal surface capabilities, color tiers, semantic
// palettes, sealed glyphs, screen width, column measurements, active shimmer
// motion, and command-preserving line wrapping on the Go standard library.
//
// It never reads os.Getenv directly; callers inject an environment reader so
// every mode and width calculation is deterministic under test.
package term

import (
	"fmt"
	"strings"
)

// Flags holds the per-invocation surface switches parsed from CLI flags.
type Flags struct {
	JSON       bool // --json
	Plain      bool // --plain
	Accessible bool // --accessible
	NoInput    bool // --no-input
	Color      bool // --color
	ASCII      bool // --ascii
}

// Ends records whether stdout and stdin are interactive character devices.
type Ends struct {
	Stdout, Stdin bool
}

// Surface identifies the output rendering mode.
type Surface int

const (
	// Screen renders interactive or styled terminal output.
	Screen Surface = iota
	// Plain renders unornamented line output suitable for pipes and files.
	Plain
	// JSON renders machine-readable JSON output.
	JSON
)

// ColorTier represents the detected or requested terminal color depth.
type ColorTier int

const (
	ColorNone ColorTier = iota
	Color16
	Color256
	ColorTrue
)

// String returns the canonical name of t ("none", "16", "256", or "truecolor").
func (t ColorTier) String() string {
	switch t {
	case Color16:
		return "16"
	case Color256:
		return "256"
	case ColorTrue:
		return "truecolor"
	default:
		return "none"
	}
}

// Mode captures the resolved surface, animation, prompt, color, and glyph
// configuration for one CLI run.
type Mode struct {
	Surface Surface
	// Redraw enables in-place live region updates, spinners, and shimmer.
	Redraw bool
	// Prompt enables interactive terminal menus and questions.
	Prompt bool
	// Color enables ANSI SGR color sequences.
	Color bool
	// Tier holds the active color fidelity when Color is true.
	Tier ColorTier
	// ASCII selects 1-column ASCII glyphs (--ascii, TERM=dumb, or non-UTF-8 locale).
	ASCII bool
}

// EffectiveTier returns the active ColorTier for m. When Color is false it
// returns ColorNone; when Color is true and Tier was left zero (as in a literal
// Mode{Surface: Screen, Color: true}), it returns Color16.
func (m Mode) EffectiveTier() ColorTier {
	if !m.Color {
		return ColorNone
	}
	if m.Tier == ColorNone {
		return Color16
	}
	return m.Tier
}

// ChooseOpts configures tool-specific environment variable names for ChooseWith.
type ChooseOpts struct {
	// AccessibleEnv names the environment variable that disables live redraws
	// for screen readers (for example "MYAPP_ACCESSIBLE"). When empty, Choose
	// checks "CLI_ACCESSIBLE".
	AccessibleEnv string
}

// Choose resolves Mode from flags, stream ends, and getenv using default
// ChooseOpts ("CLI_ACCESSIBLE").
func Choose(f Flags, ends Ends, getenv func(string) string) (Mode, error) {
	return ChooseWith(f, ends, getenv, ChooseOpts{})
}

// ChooseWith resolves Mode from flags, stream ends, getenv, and opts.
//
// Passing both --json and --plain is refused. Live redraws stop on non-TTY
// stdout, TERM=dumb, CI != "", --accessible, or the configured accessibility
// environment variable. NO_COLOR disables color only and leaves marks, layout,
// and redraws intact unless TERM=dumb.
func ChooseWith(f Flags, ends Ends, getenv func(string) string, opts ChooseOpts) (Mode, error) {
	if f.JSON && f.Plain {
		return Mode{}, fmt.Errorf("refused: --json and --plain are two surfaces; give one")
	}
	env := func(k string) string {
		if getenv == nil {
			return ""
		}
		return getenv(k)
	}
	m := Mode{Surface: Screen}
	switch {
	case f.JSON:
		m.Surface = JSON
	case f.Plain || !ends.Stdout:
		m.Surface = Plain
	}
	accVar := opts.AccessibleEnv
	if accVar == "" {
		accVar = "CLI_ACCESSIBLE"
	}
	accessible := f.Accessible || env(accVar) != ""
	ci := env("CI") != ""
	termName := env("TERM")
	m.Redraw = m.Surface == Screen && !accessible && !ci && termName != "dumb"
	color := (f.Color && !f.Plain && !f.JSON) || (m.Surface == Screen && env("NO_COLOR") == "" && termName != "dumb")
	if color {
		m.Tier = detectTier(env("COLORTERM"), termName)
	}
	m.Color = m.Tier != ColorNone
	m.Prompt = ends.Stdout && ends.Stdin && !f.NoInput && !f.JSON
	m.ASCII = f.ASCII || termName == "dumb" || !utf8Locale(env)
	return m, nil
}

func detectTier(colorterm, termName string) ColorTier {
	ct := strings.ToLower(colorterm)
	if strings.Contains(ct, "truecolor") || strings.Contains(ct, "24bit") {
		return ColorTrue
	}
	t := strings.ToLower(termName)
	for _, kw := range []string{"kitty", "ghostty", "wezterm", "alacritty", "iterm", "rio"} {
		if strings.Contains(t, kw) {
			return ColorTrue
		}
	}
	if strings.Contains(t, "256color") {
		return Color256
	}
	return Color16
}

func utf8Locale(getenv func(string) string) bool {
	for _, k := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := getenv(k); v != "" {
			v = strings.ToLower(v)
			return strings.Contains(v, "utf-8") || strings.Contains(v, "utf8")
		}
	}
	return true
}
