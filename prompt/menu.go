package prompt

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/agentik-dev/cli-base/render"
	"github.com/agentik-dev/cli-base/term"
)

// Option is one answer a menu offers: its words on a terminal, and the value
// its flag takes off a terminal. Away is its words off a terminal where they
// differ, and Aside the words beside its flag there (`(at a terminal only)`).
// Flag, where set, is the words that answer it in place of the menu's flag and
// Value. NoFlag is an option no flag answers: off a terminal its Aside alone
// stands where a flag would.
type Option struct {
	Text, Value, Away, Aside, Flag string
	NoFlag                         bool
	// Facts is what the option stands for as structured data, carried under
	// --json in its choice's facts member and never printed: nil where an
	// option carries none.
	Facts map[string]any
	// Word and Effect, where any option holds a Word, print every option of
	// that menu as a cover row: the mark, the option's word in the words
	// column, then its effect in a few words, and Undone marks `!` the one
	// choice that cannot be undone.
	Word, Effect string
	Undone       bool
}

func (m Menu) covered() bool {
	for _, o := range m.Options {
		if o.Word != "" {
			return true
		}
	}
	return false
}

func (m Menu) body(g term.GlyphSet, i int, text func(Option) string) string {
	o := m.Options[i]
	if !m.covered() {
		return text(o)
	}
	word := func(o Option) string { return cmp.Or(o.Word, text(o)) }
	at := 0
	for _, p := range m.Options {
		if p.Word != "" {
			at = max(at, term.Measure(p.Word)+2)
		}
	}
	mark := render.CoverPlain
	if o.Undone {
		mark = render.CoverUndone
	}
	l := mark.Glyph(g) + " " + word(o)
	if o.Effect != "" {
		l += strings.Repeat(" ", at-term.Measure(word(o))) + o.Effect
	}
	return l
}

// Menu is a single interactive question: the question in one line, the options
// one per line with the default under the cursor, a number or the arrows to
// pick and Enter to take the default. Off a terminal each option prints with
// the flag and value that answers it.
type Menu struct {
	Question string
	Options  []Option
	Default  int    // the option under the cursor, from 0
	Flag     string // the flag that answers it, e.g. `--route`
	Note     string // one line under the options, or none
	// Free describes what a typed value off the list represents where one
	// answers via the menu's Flag; "" where none does.
	Free string
	// Asides prints each option's Aside on a terminal too, beside its words
	// where every line fits, or under them where a line would not fit.
	Asides bool
	// CommandOpenings holds optional consumer command prefixes preserved whole
	// when wrapping Note or Aside lines.
	CommandOpenings []string
}

// Choice is a menu carried in a waiting JSON event: the question, the run's
// own command line, each option in screen order, and optional free-input spec.
type Choice struct {
	Question string         `json:"question"`
	Command  string         `json:"command"`
	Options  []ChoiceOption `json:"options"`
	Free     *ChoiceFree    `json:"free,omitempty"`
}

// ChoiceOption is one option of a Choice.
type ChoiceOption struct {
	Label   string         `json:"label"`
	Command string         `json:"command,omitempty"`
	Note    string         `json:"note,omitempty"`
	Default bool           `json:"default,omitempty"`
	Facts   map[string]any `json:"facts,omitempty"`
}

// ChoiceFree describes a typed answer off the option list.
type ChoiceFree struct {
	Flag string `json:"flag"`
	What string `json:"what"`
}

// Choice builds the structured Choice representation from m.
func (m Menu) Choice(command string, line func(answer string) string) Choice {
	c := Choice{Question: m.Question, Command: command, Options: []ChoiceOption{}}
	if m.Free != "" {
		c.Free = &ChoiceFree{Flag: m.Flag, What: m.Free}
	}
	for i, o := range m.Options {
		co := ChoiceOption{Label: o.listed(), Note: o.Aside, Default: i == m.Default, Facts: o.Facts}
		if a := m.Answer(i); a != "" {
			co.Command = line(a)
		}
		c.Options = append(c.Options, co)
	}
	return c
}

func (o Option) listed() string { return cmp.Or(o.Away, o.Text) }

// Answer returns option i's flag and value as a command line takes it, or ""
// for an option no flag answers.
func (m Menu) Answer(i int) string {
	v := m.Options[i].Value
	switch {
	case m.Options[i].NoFlag:
		return ""
	case m.Options[i].Flag != "":
		return m.Options[i].Flag
	case v == "":
		return m.Flag
	case strings.HasPrefix(v, "="):
		return m.Flag + v
	}
	return m.Flag + " " + menuWord(v)
}

func (m Menu) wrapOpts() term.WrapOpts {
	return term.WrapOpts{CommandOpenings: m.CommandOpenings}
}

// Lines renders m on a terminal: `?` and the question, then each option
// numbered with the cursor glyph at Default, then Note.
func (m Menu) Lines(g term.GlyphSet, width int) []string {
	out := m.question(g, width)
	head := func(i int) string {
		if i == m.Default {
			return "  " + g.Cursor + " " + strconv.Itoa(i+1) + ". "
		}
		return "    " + strconv.Itoa(i+1) + ". "
	}
	text := func(i int) string { return m.body(g, i, func(o Option) string { return o.Text }) }
	if m.Asides {
		out = append(out, m.asideLines(head, text, width)...)
	} else {
		for i := range m.Options {
			out = append(out, term.Hang(head(i), text(i), width)...)
		}
	}
	if m.Note != "" {
		out = append(out, term.WrapLinesWith("  "+m.Note, width, m.wrapOpts())...)
	}
	return out
}

func (m Menu) question(g term.GlyphSet, width int) []string {
	return term.Hang(g.Question+" ", m.Question, width)
}

func (m Menu) asideLines(head, text func(int) string, width int) []string {
	if width < term.MinWidth {
		width = term.DefaultWidth
	}
	at := 0
	for i := range m.Options {
		at = max(at, term.Measure(text(i)))
	}
	var lines []string
	fits := true
	for i, o := range m.Options {
		l := head(i) + text(i)
		if o.Aside != "" {
			l += strings.Repeat(" ", at-term.Measure(text(i))) + "   " + o.Aside
		}
		fits = fits && term.Measure(l) <= width
		lines = append(lines, l)
	}
	if fits {
		return lines
	}
	lines = lines[:0]
	wopts := m.wrapOpts()
	for i, o := range m.Options {
		lines = append(lines, term.Hang(head(i), text(i), width)...)
		if o.Aside != "" {
			pad := strings.Repeat(" ", term.Measure(head(i)))
			for _, l := range term.WrapWordsWith(pad+o.Aside, width, wopts) {
				if l = strings.TrimSpace(l); l != "" {
					lines = append(lines, pad+l)
				}
			}
		}
	}
	return lines
}

// Listed renders m off a terminal: the question, then each option with the
// flag and value that answers it and `(the default)` named, then Note.
func (m Menu) Listed(g term.GlyphSet, width int) []string {
	if width < term.MinWidth {
		width = term.DefaultWidth
	}
	out := m.question(g, width)
	text := func(i int) string { return m.body(g, i, Option.listed) }
	flag := func(i int) string {
		var f []string
		for _, w := range []string{m.Answer(i), m.Options[i].Aside} {
			if w != "" {
				f = append(f, w)
			}
		}
		if i == m.Default {
			f = append(f, "(the default)")
		}
		return strings.Join(f, "   ")
	}
	at := 0
	for i := range m.Options {
		at = max(at, term.Measure(text(i)))
	}
	var lines []string
	fits := true
	for i := range m.Options {
		l := "  " + strconv.Itoa(i+1) + ". " + text(i)
		if f := flag(i); f != "" {
			l += strings.Repeat(" ", at-term.Measure(text(i))) + "   " + f
		}
		fits = fits && term.Measure(l) <= width
		lines = append(lines, l)
	}
	if !fits {
		lines = lines[:0]
		for i := range m.Options {
			lines = append(lines, term.Hang("  "+strconv.Itoa(i+1)+". ", text(i), width)...)
			if f := flag(i); f != "" {
				lines = append(lines, "       "+f)
			}
		}
	}
	out = append(out, lines...)
	if m.Note != "" {
		out = append(out, term.WrapLinesWith("  "+m.Note, width, m.wrapOpts())...)
	}
	return out
}

// Pick reads a typed answer against m: empty selects Default, a 1-based number
// selects its option, and anything else returns ok == false so the caller can
// interpret free text.
func (m Menu) Pick(typed string) (int, bool) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return m.Default, m.Default >= 0 && m.Default < len(m.Options)
	}
	if n, err := strconv.Atoi(typed); err == nil && n >= 1 && n <= len(m.Options) {
		return n - 1, true
	}
	return 0, false
}

// RowLabel is the column a step row's label takes.
const RowLabel = term.RowLabel

// RowEdge returns the column a step row's duration ends at: six inside width,
// capped at 94.
func RowEdge(width int) int { return min(width, 100) - 6 }

// StepRow formats a completed step row: done mark, label in RowLabel columns,
// text, and right-aligned duration at RowEdge (dimmed when paint is on).
func StepRow(g term.GlyphSet, paint bool, label, text, dur string, width int) string {
	l := g.Done + " " + label + strings.Repeat(" ", max(1, RowLabel+1-len([]rune(label)))) + text
	if dur == "" {
		return l
	}
	gap := max(2, RowEdge(width)-term.Measure(l)-len(dur))
	return l + strings.Repeat(" ", gap) + term.Paint(paint, term.Dim, dur)
}

// Collapsed formats an answered menu's collapsed summary row.
func Collapsed(g term.GlyphSet, label, answer string) string {
	return StepRow(g, false, label, answer, "", 0)
}

func menuWord(v string) string {
	for _, c := range v {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("/._:-+@,=", c)) {
			return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'"
		}
	}
	return v
}

// UsedCells is the cell width of UsedBar.
const UsedCells = 20

// UsedBar renders storage room as a 20-cell bar using g.BarDone and g.BarLeft.
// Any non-zero usage takes at least one cell, and any remaining room leaves at
// least one cell free. Zero totalB returns "".
func UsedBar(g term.GlyphSet, totalB, freeB uint64) string {
	if totalB == 0 {
		return ""
	}
	used := totalB - min(freeB, totalB)
	n := int((used*UsedCells + totalB - 1) / totalB)
	if used > 0 && used < totalB {
		n = min(max(n, 1), UsedCells-1)
	}
	return strings.Repeat(g.BarDone, n) + strings.Repeat(g.BarLeft, UsedCells-n)
}
