// Package render formats width-aware terminal tables, structural chrome,
// quiet-by-default health readings, empty-section scaffolding, hierarchical
// step trees, step-progress strips, confirmation covers, and copy-safe
// left-accent refusal cards.
package render

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agentik-dev/cli-base/term"
)

// RowLabel is the standard label column width shared across step rows, covers,
// and refusal cards.
const RowLabel = term.RowLabel

// Cut specifies how a table column behaves when horizontal space is tight.
type Cut int

const (
	// Head truncates from the tail with an ellipsis.
	Head Cut = iota
	// Whole never truncates (used for copyable IDs, handles, and commands).
	Whole
	// Wrap wraps prose across continuation lines beneath the cell.
	Wrap
)

// Align specifies horizontal alignment within a table column.
type Align int

const (
	Left Align = iota
	Right
)

// Column declares a table column's header label, drop priority (1 is never
// dropped), minimum width, optional floor width, alignment, and cut rule.
type Column struct {
	Label           string
	Priority, Least int
	Floor           int
	Align           Align
	Cut             Cut
}

// Clock tracks elapsed duration, optional time budget (Due), and optional
// bounded progress (Done of Total in Unit).
type Clock struct {
	Elapsed, Due time.Duration
	Done, Total  int64
	Unit         string
}

// CountString formats Done of Total with optional Unit (`3 of 5 services`).
func (c Clock) CountString() string {
	n := fmt.Sprintf("%d of %d", c.Done, c.Total)
	if c.Unit != "" {
		n += " " + c.Unit
	}
	return n
}

// WordsCeiling is the maximum column width a past-due clock takes in its
// seconds arm (`23h59m of 23h59m`, 16 columns).
const WordsCeiling = 16

const wordsCeiling = WordsCeiling

// Words formats the clock's timer string: `<elapsed> of <due>` when Due > 0,
// else `<elapsed>`.
func (c Clock) Words() string {
	if c.Due <= 0 {
		return ClockDur(c.Elapsed)
	}
	elapsed := ClockDur(c.Elapsed)
	if c.Past() && c.over() < 60 && c.seconds() {
		elapsed = clockSecs(c.Elapsed)
	}
	return elapsed + " of " + ClockDur(c.Due)
}

func (c Clock) seconds() bool {
	due, at := utf8.RuneCountInString(" of "+ClockDur(c.Due)), c.Due/time.Second*time.Second
	for s := time.Second; s < time.Minute; s += time.Second {
		if utf8.RuneCountInString(clockSecs(at+s))+due > wordsCeiling {
			return false
		}
	}
	return true
}

// Past reports whether Elapsed exceeds Due in whole seconds.
func (c Clock) Past() bool {
	return c.Due > 0 && c.over() > 0
}

func (c Clock) over() int64 {
	return int64(c.Elapsed/time.Second - c.Due/time.Second)
}

func clockSecs(d time.Duration) string {
	s := int64(max(d, 0) / time.Second)
	switch {
	case s < 60:
		return ClockDur(d)
	case s < 3600:
		return fmt.Sprintf("%dm%ds", s/60, s%60)
	case s < 86400:
		return fmt.Sprintf("%dh%dm%ds", s/3600, (s%3600)/60, s%60)
	}
	return fmt.Sprintf("%dd%dh%dm%ds", s/86400, (s%86400)/3600, (s%3600)/60, s%60)
}

// ClockDur formats a coarse timer duration (`6s`, `4m`, `1h12m`, `2d3h`).
func ClockDur(d time.Duration) string {
	s := int64(max(d, 0) / time.Second)
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm", s/60)
	case s < 86400:
		return fmt.Sprintf("%dh%dm", s/3600, (s%3600)/60)
	}
	return fmt.Sprintf("%dd%dh", s/86400, (s%86400)/3600)
}

// StepDur formats a completed step duration: tenths of a second below 10s
// (`3.8s`) and unpadded whole seconds above (`12s`, `1m4s`, `1h2m3s`).
func StepDur(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if t := (d + 50*time.Millisecond) / (100 * time.Millisecond); t < 100 {
		return strconv.FormatInt(int64(t/10), 10) + "." + strconv.FormatInt(int64(t%10), 10) + "s"
	}
	s := int64((d + time.Second/2) / time.Second)
	h, m := s/3600, s/60%60
	switch {
	case h > 0:
		return fmt.Sprintf("%dh%dm%ds", h, m, s%60)
	case m > 0:
		return fmt.Sprintf("%dm%ds", m, s%60)
	}
	return fmt.Sprintf("%ds", s)
}

// Row represents one data or step row in a Frame.
type Row struct {
	State         term.State
	Cells, Detail []string
	Clock         Clock
	Live, Closed  bool
	Unmarked      bool
}

// Frame is the unified view model consumed by both Static (tables and log form)
// and live.Live (in-place redraws).
type Frame struct {
	Title             string
	Columns           []Column
	Rows              []Row
	Wait              string
	Log               []string
	ID, Status, Timer string
	Declared          int
	Stale             bool
	Note              string
	Foot              []string
	Step              Clock
	Header            bool
}

const (
	gutter = "  "
	indent = "  "
)

// Cell returns cell i of r, or term.Empty ("-") when unset or empty.
func Cell(r Row, i int) string { return cell(r, i) }

func cell(r Row, i int) string {
	if i < len(r.Cells) && r.Cells[i] != "" {
		return r.Cells[i]
	}
	return term.Empty
}

func headed(f Frame, m term.Mode) bool {
	return m.Surface == term.Screen && (len(f.Columns) >= 3 || f.Header)
}

func natural(f Frame, header bool) []int {
	w := make([]int, len(f.Columns))
	for i, c := range f.Columns {
		w[i] = c.Floor
		if header {
			w[i] = max(w[i], term.Measure(c.Label))
		}
		for _, r := range f.Rows {
			w[i] = max(w[i], term.Measure(cell(r, i)))
		}
	}
	return w
}

func total(w []int) int {
	n, kept := 0, 0
	for _, x := range w {
		if x >= 0 {
			n += x
			kept++
		}
	}
	if kept > 1 {
		n += len(gutter) * (kept - 1)
	}
	return n
}

func least(c Column) int {
	if c.Cut == Wrap {
		return max(c.Least, 1)
	}
	return max(c.Least, 2)
}

func lowestFirst(cols []Column) []int {
	idx := make([]int, len(cols))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		pa, pb := cols[idx[a]].Priority, cols[idx[b]].Priority
		if pa != pb {
			return pa > pb
		}
		return idx[a] > idx[b]
	})
	return idx
}

func shrink(cols []Column, nat []int, moved []bool, avail int) []int {
	w := make([]int, len(cols))
	for i := range cols {
		w[i] = nat[i]
		if moved[i] {
			w[i] = -1
		}
	}
	over := total(w) - avail
	for _, cut := range []Cut{Wrap, Head} {
		for _, i := range lowestFirst(cols) {
			if over <= 0 {
				return w
			}
			if w[i] < 0 || cols[i].Cut != cut {
				continue
			}
			take := min(over, max(w[i]-least(cols[i]), 0))
			w[i] -= take
			over -= take
		}
	}
	return w
}

func fit(f Frame, header bool, avail int) []int {
	nat := natural(f, header)
	moved := make([]bool, len(f.Columns))
	w := shrink(f.Columns, nat, moved, avail)
	for _, i := range lowestFirst(f.Columns) {
		if total(w) <= avail {
			break
		}
		if f.Columns[i].Priority == 1 {
			continue
		}
		moved[i] = true
		w = shrink(f.Columns, nat, moved, avail)
	}
	return w
}

// FitAt computes column widths for Static at width (-1 for dropped columns).
func FitAt(f Frame, m term.Mode, width int) []int { return fitAt(f, m, width) }

func fitAt(f Frame, m term.Mode, width int) []int {
	if width < term.MinWidth {
		width = term.DefaultWidth
	}
	return fit(f, headed(f, m), width-2)
}

// CutHead truncates v to w columns with a trailing ellipsis, keeping ANSI
// escapes past the cut so opened SGR sequences still reset.
func CutHead(v string, w int) string {
	if w <= 1 || term.Measure(v) <= w {
		return v
	}
	h, tail := term.CutAt(v, w-1)
	return h + term.Ellipsis + tail
}

// WrapText wraps v to at most w columns per line, splitting single words wider
// than w on grapheme/rune boundaries.
func WrapText(v string, w int) []string { return wrapText(v, w) }

func wrapText(v string, w int) []string {
	if w < 1 || term.Measure(v) <= w {
		return []string{v}
	}
	stop := utf8.RuneCountInString(v)
	var lines []string
	line := ""
	for _, word := range strings.Fields(v) {
		for term.Measure(word) > w && len(lines) < stop {
			if line != "" {
				lines, line = append(lines, line), ""
			}
			h, _ := term.CutAt(word, w)
			if h == "" {
				_, n := utf8.DecodeRuneInString(word)
				h = word[:n]
			}
			lines, word = append(lines, h), word[len(h):]
		}
		switch {
		case line == "":
			line = word
		case term.Measure(line)+1+term.Measure(word) <= w:
			line += " " + word
		default:
			lines, line = append(lines, line), word
		}
	}
	if line != "" || len(lines) == 0 {
		lines = append(lines, line)
	}
	return lines
}

func pad(s string, w int, a Align, last bool) string {
	n := max(w-term.Measure(s), 0)
	if a == Right {
		return strings.Repeat(" ", n) + s
	}
	if last {
		return s
	}
	return s + strings.Repeat(" ", n)
}

// Static renders f at width columns. On Screen it refits columns by priority,
// draws dim column headers with a subtle rule underline when 3+ columns (or
// f.Header) are present, wraps Wrap cells, and moves dropped non-empty cells
// underneath the row as `label: value`. On Plain or JSON it renders natural
// column widths with no header or truncation.
func Static(f Frame, m term.Mode, width int) []byte {
	color := m.Color
	plain := m.Surface != term.Screen
	if width < term.MinWidth {
		width = term.DefaultWidth
	}
	var w []int
	if plain {
		w = natural(f, false)
	} else {
		w = fitAt(f, m, width)
	}
	last := -1
	for i, x := range w {
		if x >= 0 {
			last = i
		}
	}
	var out []string
	emit := func(s string) { out = append(out, strings.TrimRight(s, " ")) }
	g := term.Glyphs.For(m)
	if f.Title != "" {
		emit(term.PaintToken(m, term.TokenTitle, f.Title))
	}
	if headed(f, m) {
		var parts, ruleParts []string
		for i, c := range f.Columns {
			if w[i] >= 0 {
				parts = append(parts, pad(c.Label, w[i], c.Align, i == last))
				ruleParts = append(ruleParts, strings.Repeat(g.Rule, w[i]))
			}
		}
		emit(indent + term.PaintToken(m, term.TokenMuted, strings.TrimRight(strings.Join(parts, gutter), " ")))
		emit(indent + term.PaintToken(m, term.TokenRule, strings.TrimRight(strings.Join(ruleParts, gutter), " ")))
	}
	for _, r := range f.Rows {
		var parts, cont []string
		col, contAt := len(indent), 0
		for i, c := range f.Columns {
			if w[i] < 0 {
				continue
			}
			empty := i >= len(r.Cells) || r.Cells[i] == ""
			v := cell(r, i)
			switch {
			case plain || c.Cut == Whole:
			case c.Cut == Head:
				v = CutHead(v, w[i])
			case c.Cut == Wrap:
				lines := wrapText(v, w[i])
				v, contAt = lines[0], col
				if rest := strings.Join(lines[1:], " "); rest != "" {
					cw := w[i]
					if width < 80 {
						contAt, cw = len(indent), width-len(indent)
					}
					cont = wrapText(rest, cw)
				}
			}
			if empty {
				v = term.PaintToken(m, term.TokenMuted, v)
			}
			parts = append(parts, pad(v, w[i], c.Align, i == last))
			col += w[i] + len(gutter)
		}
		mark := term.Paint(color, r.State.ColorAttr(m), g.Mark(r.State))
		if r.Unmarked {
			mark = " "
		}
		emit(mark + " " + strings.Join(parts, gutter))
		for _, l := range cont {
			emit(strings.Repeat(" ", contAt) + l)
		}
		for _, d := range r.Detail {
			emit(indent + d)
		}
		for i, c := range f.Columns {
			if w[i] >= 0 || i >= len(r.Cells) || r.Cells[i] == "" {
				continue
			}
			emitMoved(emit, c, cell(r, i), width)
		}
	}
	return []byte(strings.Join(out, "\n") + "\n")
}

func emitMoved(emit func(string), c Column, v string, width int) {
	head := indent + c.Label + ": "
	if c.Cut != Wrap || term.Measure(head+v) <= width {
		emit(head + v)
		return
	}
	lines := wrapText(v, width-term.Measure(head))
	emit(head + lines[0])
	at, cw := term.Measure(head), width-term.Measure(head)
	if width < 80 {
		at, cw = len(indent), width-len(indent)
	}
	if rest := strings.Join(lines[1:], " "); rest != "" {
		for _, l := range wrapText(rest, cw) {
			emit(strings.Repeat(" ", at) + l)
		}
	}
}
