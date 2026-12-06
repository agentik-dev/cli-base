package term

import "unicode/utf8"

// Standard 16-color SGR attributes.
const (
	Reset   = "\033[0m"
	Bold    = "\033[1m"
	Green   = "\033[32m"
	Yellow  = "\033[33m"
	Red     = "\033[31m"
	Dim     = "\033[2m"
	Cyan    = "\033[36m"
	Magenta = "\033[35m"
)

// Sealed UTF-8 status marks, lights, cursor, bar glyphs, and empty/ellipsis
// tokens. Callers render marks via Glyphs.For(mode) so ASCII fallbacks reach
// every surface automatically.
const (
	MarkDone       = "✓"
	MarkBroken     = "✗"
	MarkAttention  = "!"
	MarkProgress   = "·"
	MarkTransition = "→"
	Unread         = "?"
	MarkQuestion   = "?"
	LightOn        = "●"
	LightOff       = "○"
	Cursor         = "❯"
	BarDone        = "━"
	BarLeft        = "─"
	Empty          = "-"
	Ellipsis       = "…"
)

// QuestionAttr is the 16-color SGR attribute for interactive prompt questions.
const QuestionAttr = Cyan + Bold

// WireWidth is the maximum character bound for standalone prose lines outside
// tables (120 characters).
const WireWidth = 120

// RowLabel is the standard label column width shared across step rows, covers,
// and refusal blocks.
const RowLabel = 11

// Spinner holds the 10-frame 1-column Braille progress animation used on live
// UTF-8 terminals.
var Spinner = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// Paint wraps s in attr and Reset when on is true, returning s untouched when
// on is false.
func Paint(on bool, attr, s string) string {
	if !on {
		return s
	}
	return attr + s + Reset
}

// Bound truncates s to at most width runes, keeping the head and appending
// Ellipsis when cut. Widths no wider than Ellipsis return s unchanged.
func Bound(s string, width int) string {
	if width <= utf8.RuneCountInString(Ellipsis) {
		return s
	}
	if utf8.RuneCountInString(s) <= width {
		return s
	}
	r := []rune(s)
	return string(r[:width-utf8.RuneCountInString(Ellipsis)]) + Ellipsis
}

// State represents the semantic standing of a row or step.
type State int

const (
	OK State = iota
	Done
	Drift
	Unknown
	Refused
	Failed
	Waiting
	Held
	Skipped
	Transition
	Broken
	Warn
)

// Mark returns the UTF-8 mark for s; mode-aware callers use Glyphs.For(m).Mark(s).
func (s State) Mark() string { return Glyphs.UTF8.Mark(s) }

// Attr returns the 16-color SGR attribute for s. Unknown uses Magenta so an
// unread state never shares Green (OK) or Yellow (Warn).
func (s State) Attr() string {
	switch s {
	case OK, Done:
		return Green
	case Unknown:
		return Magenta
	case Warn, Drift, Held:
		return Yellow
	case Broken, Refused, Failed:
		return Red
	case Waiting, Transition:
		return Cyan
	case Skipped:
		return Dim
	}
	return Yellow
}

// GlyphSet holds one complete glyph mapping (UTF-8 or 1-column ASCII) for
// status marks, lights, menu cursors, spinners, bars, and structural chrome.
type GlyphSet struct {
	Done, Broken, Attention, Unknown, Question, Progress, Transition string
	LightOn, LightOff, Cursor                                        string
	Spinner                                                          []string
	BarDone, BarLeft                                                 string
	Rule                                                             string // "─" in UTF-8, "-" in ASCII
	Accent                                                           string // "│" in UTF-8, "|" in ASCII
	TreeBranch                                                       string // "├─" in UTF-8, "|-" in ASCII
	TreeLast                                                         string // "└─" in UTF-8, "`-" in ASCII
	TreeStem                                                         string // "│ " in UTF-8, "| " in ASCII
}

// Mark returns the glyph for s in this GlyphSet.
func (g GlyphSet) Mark(s State) string {
	switch s {
	case OK, Done:
		return g.Done
	case Broken, Failed, Refused:
		return g.Broken
	case Warn, Drift, Held:
		return g.Attention
	case Waiting, Skipped:
		return g.Progress
	case Transition:
		return g.Transition
	}
	return g.Unknown
}

// NeedsYou is the status-light label when health checks pass while an operator
// prompt or action waits.
const NeedsYou = "needs you"

// Light returns the status-light glyph and 16-color SGR for grade.
func (g GlyphSet) Light(grade string) (glyph, attr string) {
	switch grade {
	case "healthy":
		return g.LightOn, Green
	case "degraded":
		return g.LightOn, Yellow
	case "unhealthy":
		return g.LightOn, Red
	case NeedsYou:
		return g.Attention, Yellow
	}
	return g.LightOff, Dim
}

// LightFor returns the status-light glyph and tiered SGR attribute for grade
// under m (empty attr at ColorNone).
func (g GlyphSet) LightFor(grade string, m Mode) (glyph, attr string) {
	p := PaletteFor(m)
	switch grade {
	case "healthy":
		return g.LightOn, p.OK
	case "degraded":
		return g.LightOn, p.Warn
	case "unhealthy":
		return g.LightOn, p.Broken
	case NeedsYou:
		return g.Attention, p.Warn
	}
	return g.LightOff, p.Muted
}

// GlyphTable pairs the UTF-8 and 1-column ASCII glyph sets.
type GlyphTable struct{ UTF8, ASCII GlyphSet }

// For returns the ASCII GlyphSet when m.ASCII is true, else UTF8.
func (t GlyphTable) For(m Mode) GlyphSet {
	if m.ASCII {
		return t.ASCII
	}
	return t.UTF8
}

// Glyphs is the canonical UTF-8 and ASCII glyph table.
var Glyphs = GlyphTable{
	UTF8: GlyphSet{
		Done: MarkDone, Broken: MarkBroken, Attention: MarkAttention, Unknown: Unread, Question: MarkQuestion,
		Progress: MarkProgress, Transition: MarkTransition, LightOn: LightOn, LightOff: LightOff, Cursor: Cursor,
		Spinner: Spinner, BarDone: BarDone, BarLeft: BarLeft,
		Rule: BarLeft, Accent: "\u2502",
		TreeBranch: "\u251c\u2500", TreeLast: "\u2514\u2500", TreeStem: "\u2502 ",
	},
	ASCII: GlyphSet{
		Done: "+", Broken: "x", Attention: "!", Unknown: "?", Question: "?",
		Progress: ".", Transition: ">", LightOn: "*", LightOff: "o", Cursor: ">",
		Spinner: []string{"|", "/", "-", `\`}, BarDone: "#", BarLeft: "-",
		Rule: "-", Accent: "|",
		TreeBranch: "|-", TreeLast: "`-", TreeStem: "| ",
	},
}

// SpinGlyph returns the raw spinner frame at spin in g, falling back to
// g.Progress if g.Spinner is empty.
func SpinGlyph(g GlyphSet, spin int) string {
	if len(g.Spinner) == 0 {
		return g.Progress
	}
	idx := spin % len(g.Spinner)
	if idx < 0 {
		idx += len(g.Spinner)
	}
	return g.Spinner[idx]
}

// SpinFrame returns the spinner frame at spin for m's glyph set, tinted with
// TokenAccent when m.Color is on.
func SpinFrame(m Mode, spin int) string {
	return PaintToken(m, TokenAccent, SpinGlyph(Glyphs.For(m), spin))
}
