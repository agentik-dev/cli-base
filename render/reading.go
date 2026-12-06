package render

import (
	"strconv"
	"strings"
	"time"

	"github.com/agentik-dev/cli-base/term"
)

// FindingWidth is the maximum column width of a finding clause in Reading.
const FindingWidth = 60

// ReadingRow represents one check or observation row in a Reading.
type ReadingRow struct {
	State            term.State
	Label, Finding   string
	Fix              string
	AtRemote, InNext bool
}

// Reading renders a quiet-by-default health or status summary: header, grade
// light with counts and elapsed time, only the rows needing attention (unless
// All is true), and an optional more hint.
type Reading struct {
	Header              string
	Grade               string
	Say                 string
	Under, Tail         []string
	Need, Unknown, Pass *int
	Elapsed             *time.Duration
	Rows                []ReadingRow
	All                 bool
	More                string
	At                  string
	Bare                bool
	CommandOpenings     []string
}

// Count allocates an int pointer for Reading.Need, Unknown, or Pass.
func Count(n int) *int { return &n }

// WayOn returns the first Broken or Warn row carrying a non-empty Fix. Unknown
// rows are never selected as WayOn.
func (r Reading) WayOn() (ReadingRow, bool) {
	for _, s := range []term.State{term.Broken, term.Warn} {
		for _, row := range r.Rows {
			if row.State == s && row.Fix != "" {
				return row, true
			}
		}
	}
	return ReadingRow{}, false
}

// Shows reports whether row prints under r (non-OK rows always; OK/Done only when All).
func (r Reading) Shows(row ReadingRow) bool {
	return r.All || (row.State != term.OK && row.State != term.Done)
}

// Counts formats the human count summary for the status light line.
func (r Reading) Counts() string {
	var parts []string
	need := r.Need != nil && *r.Need > 0
	if need {
		parts = append(parts, plural(*r.Need, "check needs you", "checks need you"))
	}
	if r.Unknown != nil && *r.Unknown > 0 {
		if need {
			parts = append(parts, strconv.Itoa(*r.Unknown)+" unknown")
		} else {
			parts = append(parts, plural(*r.Unknown, "check could not be read", "checks could not be read"))
		}
	}
	if r.Pass != nil {
		parts = append(parts, strconv.Itoa(*r.Pass)+" pass")
	}
	if len(parts) == 0 {
		return "nothing needs you"
	}
	return strings.Join(parts, " \u00b7 ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func lightAttr(m term.Mode, grade string) string {
	p := term.PaletteFor(m)
	switch grade {
	case "healthy":
		return p.OK
	case "degraded", term.NeedsYou:
		return p.Warn
	case "unhealthy":
		return p.Broken
	}
	return p.Muted
}

// Light formats the top grade light line with counts and optional right-aligned
// elapsed duration.
func (r Reading) Light(m term.Mode, width int) string {
	glyph, _ := term.Glyphs.For(m).Light(r.Grade)
	attr := lightAttr(m, r.Grade)
	words := r.Say
	if words == "" {
		words = r.Counts()
	}
	left := term.Paint(m.Color, attr, glyph) + " " + r.Grade + "   " + words
	if r.Bare {
		left = term.Paint(m.Color, attr, glyph) + " " + r.Grade
	}
	if r.Elapsed == nil {
		return left
	}
	took := StepDur(*r.Elapsed)
	gap := 2
	if m.Surface == term.Screen && term.Measure(left)+2+term.Measure(took) <= width {
		gap = width - term.Measure(left) - term.Measure(took)
	}
	return left + strings.Repeat(" ", gap) + ElapsedBadge(m, took, false)
}

// Lines renders the complete Reading at width columns.
func (r Reading) Lines(m term.Mode, width int) []string {
	out, _ := r.lines(m, width)
	return out
}

func (r Reading) lines(m term.Mode, width int) ([]string, []int) {
	heads := make([]int, len(r.Rows))
	if width < term.MinWidth {
		width = term.DefaultWidth
	}
	var out []string
	emit := func(s string) { out = append(out, strings.TrimRight(s, " ")) }
	if r.Header != "" {
		emit(term.PaintToken(m, term.TokenTitle, r.Header))
		if m.Surface == term.Screen {
			emit(Rule(m, width, ""))
		} else {
			emit("")
		}
	}
	emit(r.Light(m, width))
	for _, l := range r.Under {
		emit(l)
	}
	lw := 0
	for _, row := range r.Rows {
		if r.Shows(row) && term.Measure(row.Label) > lw {
			lw = term.Measure(row.Label)
		}
	}
	col := len(indent) + 2 + lw + len(gutter)
	fw := FindingWidth
	if m.Surface == term.Screen && width-col < fw {
		fw = max(width-col, 20)
	}
	g := term.Glyphs.For(m)
	at := strings.Repeat(" ", col)
	wopts := term.WrapOpts{CommandOpenings: r.CommandOpenings}
	first := true
	for i, row := range r.Rows {
		heads[i] = -1
		if !r.Shows(row) {
			continue
		}
		if first {
			emit("")
			first = false
		}
		lines := []string{""}
		under := row.Finding != "" && term.OpensCommandWith(row.Finding, wopts) && col+term.Measure(row.Finding) > min(width, term.WireWidth)
		if row.Finding != "" && !under {
			lines = wrapFinding(row.Finding, fw, wopts)
		}
		head := indent + term.Paint(m.Color, row.State.ColorAttr(m), g.Mark(row.State)) + " " + row.Label
		heads[i] = len(out)
		emit(head + strings.Repeat(" ", lw-term.Measure(row.Label)+len(gutter)) + lines[0])
		if under {
			emit(indent + "  " + row.Finding)
		}
		for _, l := range lines[1:] {
			emit(at + strings.TrimLeft(l, " "))
		}
		switch {
		case row.Fix == "" || row.InNext:
		case row.AtRemote:
			emit(at + "fix: " + row.Fix)
			if l := At(at, len("fix: "), r.At); l != "" {
				emit(l)
			}
		default:
			emit(at + "fix: " + row.Fix)
		}
	}
	for _, l := range r.Tail {
		emit(l)
	}
	if r.More != "" {
		emit("")
		emit(indent + term.PaintToken(m, term.TokenMuted, "more: "+r.More))
	}
	return out, heads
}

// Screen returns each row's first printed line (escapes stripped, "" when
// hidden) for structured survey/audit logging.
func (r Reading) Screen(m term.Mode, width int) []string {
	out := make([]string, len(r.Rows))
	m.Color = false
	m.Tier = term.ColorNone
	lines, heads := r.lines(m, width)
	for i, at := range heads {
		if at >= 0 {
			out[i] = lines[at]
		}
	}
	return out
}

// Frame wraps Reading's rendered lines as a Frame.Log.
func (r Reading) Frame(m term.Mode, width int) Frame {
	return Frame{Log: r.Lines(m, width)}
}

// WrapFindingWith wraps a Reading finding line at w columns, preserving
// commands whole above MinWidth and word-wrapping without splitting words below MinWidth.
func WrapFindingWith(s string, w int, opts term.WrapOpts) []string {
	return wrapFinding(s, w, opts)
}

func wrapFinding(s string, w int, opts term.WrapOpts) []string {
	if w >= term.MinWidth {
		return term.WrapLinesWith(s, w, opts)
	}
	var out []string
	cur := ""
	for _, word := range strings.Fields(s) {
		switch {
		case cur == "":
			cur = word
		case term.Measure(cur)+1+term.Measure(word) <= w:
			cur += " " + word
		default:
			out = append(out, cur)
			cur = word
		}
	}
	return append(out, cur)
}

// EmptySection renders the empty-feature scaffolding block (`none yet`,
// runnable `start` command, and `guide` URL) without ranking one global next
// action above another. Commands and URLs are never truncated.
func EmptySection(title, startCmd, guideURL string, m term.Mode, width int) []string {
	_ = width
	g := term.Glyphs.For(m)
	pad := strings.Repeat(" ", max(1, RowLabel+1-term.Measure(title)))
	head := term.PaintToken(m, term.TokenMuted, g.Progress) + " " + title + pad + term.PaintToken(m, term.TokenMuted, "none yet")
	out := []string{strings.TrimRight(head, " ")}
	subPad := func(lbl string) string {
		return "    " + term.PaintToken(m, term.TokenMuted, lbl) + strings.Repeat(" ", max(1, 10-term.Measure(lbl)))
	}
	if startCmd != "" {
		out = append(out, subPad("start")+startCmd)
	}
	if guideURL != "" {
		out = append(out, subPad("guide")+guideURL)
	}
	return out
}
