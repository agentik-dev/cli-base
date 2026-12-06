package render

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/agentik-dev/cli-base/term"
)

// AtLabel is the row label placed beneath a command that executes on a remote host.
const AtLabel = "at"

// AtWidth is the default padded label column width for standalone readout rows.
const AtWidth = 12

// At formats the `at` target row beneath a remote command, or "" when where is empty.
func At(indent string, labelWidth int, where string) string {
	if where == "" {
		return ""
	}
	w := labelWidth
	if w < len(AtLabel)+1 {
		w = AtWidth
	}
	return indent + AtLabel + strings.Repeat(" ", w-len(AtLabel)) + where
}

// Labeled formats a readout row with label padded to AtWidth.
func Labeled(indent, label, value string) string {
	return indent + label + strings.Repeat(" ", max(1, AtWidth-term.Measure(label))) + value
}

// AtRows returns At as a single-element slice, or nil when where is empty.
func AtRows(indent string, labelWidth int, where string) []string {
	if l := At(indent, labelWidth, where); l != "" {
		return []string{l}
	}
	return nil
}

// PlaceOpts customizes remote-command and inline-location detection in PlaceFaultWith.
type PlaceOpts struct {
	// RemoteCommand reports whether a visible line contains a remote command.
	RemoteCommand func(string) bool
	// RemoteCommandIndex optionally returns the byte index in visible text where
	// the remote command begins, or -1 if absent.
	RemoteCommandIndex func(string) int
	// PlaceWord optionally returns any forbidden inline location phrase on
	// visible text (for example "on the server" or "@host"), or "".
	PlaceWord func(string) string
}

var (
	defaultRemoteCmd = regexp.MustCompile("(^|[\\s`:(])" +
		`((echo \S+ \| )?sudo |/usr/local/(libexec|lib|bin)/\S+ )`)
	defaultPlaceWords = regexp.MustCompile(`\b(at|on) the (server|host|target)\b|@\S`)
	afterCommand      = regexp.MustCompile("(; | # |, then |, or | then | \\(|`\\s+\\S|:$)")
)

// RemoteCommand reports whether line contains a command matching the default
// remote-command pattern.
func RemoteCommand(line string) bool {
	return defaultRemoteCmd.MatchString(term.Visible(line))
}

// PlaceWord returns any inline location phrase found on line using the default
// pattern, or "".
func PlaceWord(line string) string {
	return defaultPlaceWords.FindString(term.Visible(line))
}

// PlaceFault checks whether line mixes a remote command with inline location
// words or trailing prose clauses using default patterns.
func PlaceFault(line string) string {
	return PlaceFaultWith(line, PlaceOpts{})
}

// PlaceFaultWith checks line using opts, allowing consumers to supply domain
// remote-command and location-word matchers.
func PlaceFaultWith(line string, opts PlaceOpts) string {
	v := term.Visible(line)
	start := -1
	switch {
	case opts.RemoteCommandIndex != nil:
		start = opts.RemoteCommandIndex(v)
	case opts.RemoteCommand != nil:
		if opts.RemoteCommand(v) {
			start = 0
			if _, after, ok := strings.Cut(v, ": "); ok && opts.RemoteCommand(after) {
				start = len(v) - len(after)
			}
		}
	default:
		if loc := defaultRemoteCmd.FindStringSubmatchIndex(v); loc != nil {
			start = loc[4]
		}
	}
	if start < 0 {
		return ""
	}
	pw := PlaceWord
	if opts.PlaceWord != nil {
		pw = opts.PlaceWord
	}
	if m := pw(v); m != "" {
		return "a place word on the command's line: " + m
	}
	if m := afterCommand.FindString(v[start:]); m != "" {
		return "a word after the command: " + strings.TrimSpace(m)
	}
	return ""
}

// Way represents one alternative procedure at an operator wait.
type Way struct {
	Name  string
	Rows  []Fact
	Line  string
	At    string
	After []Fact
}

// Ways formats ways at natural width in g's glyphs.
func Ways(g term.GlyphSet, ways ...Way) []string {
	return WaysAt(g, 0, ways...)
}

// WaysAt formats ways wrapped to width columns using default command openings.
func WaysAt(g term.GlyphSet, width int, ways ...Way) []string {
	return WaysAtWith(g, width, term.WrapOpts{}, ways...)
}

// WaysAtWith formats ways wrapped to width columns with custom command openings.
func WaysAtWith(g term.GlyphSet, width int, opts term.WrapOpts, ways ...Way) []string {
	var out []string
	rule := "  " + g.BarLeft + g.BarLeft + " or " + g.BarLeft + g.BarLeft
	for i, w := range ways {
		if i > 0 {
			out = append(out, "", rule, "")
		}
		if len(ways) > 1 {
			out = append(out, LabeledAtWith("  ", "way "+strconv.Itoa(i+1), w.Name, width, opts)...)
		}
		for _, f := range w.Rows {
			out = append(out, LabeledAtWith("  ", f.Label, f.Value, width, opts)...)
		}
		if w.Line != "" {
			if len(out) > 0 && out[len(out)-1] != "" {
				out = append(out, "")
			}
			out = append(out, "  "+w.Line)
			if at := At("  ", 0, w.At); at != "" {
				out = append(out, at)
			}
		}
		if len(w.After) > 0 {
			out = append(out, "")
			for _, f := range w.After {
				out = append(out, LabeledAtWith("  ", f.Label, f.Value, width, opts)...)
			}
		}
	}
	return out
}

// LabeledAt formats a labeled readout row hung at width columns.
func LabeledAt(indent, label, value string, width int) []string {
	return LabeledAtWith(indent, label, value, width, term.WrapOpts{})
}

// LabeledAtWith formats a labeled readout row hung at width columns using opts.
func LabeledAtWith(indent, label, value string, width int, opts term.WrapOpts) []string {
	row := Labeled(indent, label, value)
	if width <= 0 || term.Measure(row) <= width || term.OpensCommandWith(row, opts) {
		return []string{row}
	}
	return term.Hang(Labeled(indent, label, ""), value, width)
}
