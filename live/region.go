package live

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/agentik-dev/cli-base/render"
	"github.com/agentik-dev/cli-base/term"
)

// Cursor visibility and DEC private mode 2026 synchronized-update escapes.
const (
	HideCursor = "\033[?25l"
	ShowCursor = "\033[?25h"
	SyncBegin  = "\033[?2026h"
	SyncStart  = SyncBegin
	SyncEnd    = "\033[?2026l"
)

// ShimmerOpts aliases term.ShimmerOpts.
type ShimmerOpts = term.ShimmerOpts

// Spinner is the ten-frame braille progress sequence re-exported from term.
var Spinner = term.Spinner

// Shimmer renders a single-sweep C1 raised-cosine highlight wave across text.
func Shimmer(text string, frame int, m term.Mode, opts ...ShimmerOpts) string {
	return term.Shimmer(text, frame, m, opts...)
}

// SpinFrame returns the spinner frame at spin for m's glyph set, tinted with
// TokenAccent when m.Color is on.
func SpinFrame(m term.Mode, spin int) string {
	return term.SpinFrame(m, spin)
}

// ClockDur formats a duration in coarse timer words (`5s`, `2m`, `1h10m`, `1d2h`).
func ClockDur(d time.Duration) string {
	return render.ClockDur(d)
}

// StepDur formats a completed step duration (`3.8s`, `12s`, `1m4s`, `1h2m3s`).
func StepDur(d time.Duration) string {
	return render.StepDur(d)
}

// ActiveWait renders an active spinner + shimmering wait phrase + optional
// right-aligned elapsed timer fitted within width columns on a redrawing
// Screen, degrading to a static transition line where nothing redraws.
func ActiveWait(m term.Mode, spin int, text, timer string, width int) string {
	if width < term.MinWidth {
		width = term.DefaultWidth
	}
	g := term.Glyphs.For(m)
	if m.Surface != term.Screen || !m.Redraw {
		mark := term.PaintToken(m, term.TokenAccent, g.Transition)
		if timer == "" {
			return mark + " " + text
		}
		return mark + " " + text + "  " + term.PaintToken(m, term.TokenMuted, timer)
	}
	room := width - 2 // spinner + space
	if timer != "" {
		room -= term.Measure(timer) + 1
	}
	shown := cutTo(text, max(room, 0))
	if timer == "" {
		shown = strings.TrimRight(shown, " ")
	}
	body := shown
	if m.Color && shown != "" {
		body = term.Shimmer(shown, spin, m)
	}
	left := term.SpinFrame(m, spin) + " " + body
	if timer == "" {
		return left
	}
	gap := max(width-(2+term.Measure(shown))-term.Measure(timer), 1)
	return left + strings.Repeat(" ", gap) + term.PaintToken(m, term.TokenMuted, timer)
}

// Live manages an atomic, append-above / redraw-below terminal region.
type Live struct {
	out    io.Writer
	m      term.Mode
	width  func() int
	cursor bool
	at     int
	drawn  int
	hidden bool
	// Spin is the monotonic animation frame counter incremented on each Draw.
	Spin int
}

// NewLive constructs a Live region writing to out. width is queried on every
// draw (retaining the previous width if <= 0); cursor controls HideCursor /
// ShowCursor bracketing.
func NewLive(out io.Writer, m term.Mode, width func() int, cursor bool) *Live {
	return &Live{out: out, m: m, width: width, cursor: cursor, at: term.DefaultWidth}
}

// Mode returns the term.Mode this Live region draws under.
func (l *Live) Mode() term.Mode { return l.m }

// WaitLine formats an active spinner + shimmering wait line at l's current
// width and spin frame.
func (l *Live) WaitLine(text, timer string) string {
	return ActiveWait(l.m, l.Spin, text, timer, l.refit())
}

func (l *Live) redraws() bool { return l.m.Surface == term.Screen && l.m.Redraw }

func (l *Live) refit() int {
	if l.width != nil {
		if n := l.width(); n > 0 {
			l.at = n
		}
	}
	return l.at
}

// OnScreen returns the number of terminal rows currently occupied by the live
// region.
func (l *Live) OnScreen() int { return l.drawn }

// Draw writes f.Log once above the region and redraws the live region beneath
// it inside a single DEC 2026 synchronized update frame.
func (l *Live) Draw(f render.Frame) error {
	if !l.redraws() {
		return l.write(f.Log)
	}
	region := l.Lines(f)
	err := l.replace(append(append([]string(nil), f.Log...), region...), region)
	l.Spin++
	return err
}

// Close replaces the live region with f.Log followed by render.Static's log
// form of f's title and rows, then restores cursor visibility.
func (l *Live) Close(f render.Frame) error {
	lines := append([]string(nil), f.Log...)
	if f.Title != "" || len(f.Rows) > 0 {
		lines = append(lines, strings.Split(strings.TrimSuffix(string(render.Static(f, l.m, l.refit())), "\n"), "\n")...)
	}
	if !l.redraws() {
		return l.write(lines)
	}
	return l.show(l.replace(lines, nil))
}

// Clear erases the live region without leaving replacement lines and restores
// cursor visibility.
func (l *Live) Clear() error {
	if !l.redraws() {
		return nil
	}
	return l.show(l.replace(nil, nil))
}

func (l *Live) show(err error) error {
	if !l.hidden {
		return err
	}
	l.hidden = false
	if _, werr := io.WriteString(l.out, ShowCursor); err == nil {
		err = werr
	}
	return err
}

func (l *Live) write(lines []string) error {
	if len(lines) == 0 {
		return nil
	}
	_, err := io.WriteString(l.out, strings.Join(lines, "\n")+"\n")
	return err
}

func (l *Live) replace(lines, region []string) error {
	var body strings.Builder
	if l.drawn > 0 {
		body.WriteString(term.Up(l.drawn))
	}
	rows, keep := 0, 0
	for i, s := range lines {
		n := term.RowsAt(s, l.at)
		if n > 1 {
			body.WriteString(term.EraseDown)
		} else {
			body.WriteString(term.EraseLine)
		}
		body.WriteString(s + "\n")
		rows += n
		if i >= len(lines)-len(region) {
			keep += n
		}
	}
	switch extra := l.drawn - rows; {
	case extra <= 0:
	case len(lines) > 0:
		body.WriteString(term.EraseDown)
	default:
		for i := 0; i < extra; i++ {
			body.WriteString(term.EraseLine + "\n")
		}
		body.WriteString(term.Up(extra))
	}
	l.drawn = keep

	hide := l.cursor && !l.hidden && len(region) > 0
	if !hide && body.Len() == 0 {
		return nil
	}
	var out strings.Builder
	if hide {
		out.WriteString(HideCursor)
		l.hidden = true
	}
	if body.Len() > 0 && l.redraws() {
		out.WriteString(SyncBegin)
		out.WriteString(body.String())
		out.WriteString(SyncEnd)
	} else {
		out.WriteString(body.String())
	}
	_, err := io.WriteString(l.out, out.String())
	return err
}

// Lines renders the live region lines of f at the current draw width.
func (l *Live) Lines(f render.Frame) []string {
	width := l.refit()
	var out []string
	if f.Title != "" || f.ID != "" || f.Status != "" || f.Timer != "" || unread(f) != "" {
		out = append(out, l.Header(f))
	}
	kind := 0
	for _, r := range f.Rows {
		kind = max(kind, term.Measure(raw(r, 0)))
	}
	for _, r := range f.Rows {
		if f.Stale && r.Live {
			r.Live, r.State = false, term.Waiting
		}
		out = append(out, l.Row(r, kind))
	}
	if f.Wait != "" {
		g := term.Glyphs.For(l.m)
		shown := cutTo(f.Wait, max(width-2, 0))
		if f.Stale {
			mark := term.PaintToken(l.m, term.TokenAccent, term.SpinGlyph(g, l.Spin))
			if l.redraws() && l.m.Color && shown != "" {
				shown = term.Shimmer(shown, l.Spin, l.m)
			}
			out = append(out, mark+" "+shown)
		} else {
			mark := term.PaintToken(l.m, term.TokenInfo, g.Progress)
			out = append(out, mark+" "+shown)
		}
	}
	if f.Note != "" {
		out = append(out, term.PaintToken(l.m, term.TokenMuted, cutTo(term.Glyphs.For(l.m).Progress+" "+f.Note, width)))
	}
	return append(out, f.Foot...)
}

func unread(f render.Frame) string {
	read := 0
	for _, r := range f.Rows {
		if r.State != term.Unknown {
			read++
		}
	}
	if f.Declared <= 0 || read >= f.Declared {
		return ""
	}
	return fmt.Sprintf("%d of %d not yet read", f.Declared-read, f.Declared)
}

const gutter = "  "

// Header renders f's live header line with optional inline step progress bar
// and right-aligned timer.
func (l *Live) Header(f render.Frame) string {
	width := l.refit()
	tail := join(f.Status, unread(f))
	head := join(f.Title, f.ID)
	keep := term.Measure(head)
	room := headRoom(width, tail, f.Timer)
	if keep > room {
		head = f.Title
		keep = term.Measure(head)
		if line := headRoom(width, "", f.Timer); keep > room && keep >= line && room > 0 {
			head = cutTo(f.Title, room)
			keep = term.Measure(head)
		}
	} else if l.redraws() && f.Step.Total > 0 {
		if left := room - keep - len(gutter); left >= 3 {
			tail = join(tail, BarMode(l.m, f.Step.Done, f.Step.Total, "", left))
		}
	}
	return l.bold(column(width, join(head, tail), f.Timer, keep), f.Title, 0)
}

// Row renders one live row with name padded to kind columns, active spinner +
// shimmer on active rows, bounded progress bar when Clock.Total > 0, still
// violet `? unknown` for Unknown rows, and amber `!` when past due.
func (l *Live) Row(r render.Row, kind int) string {
	width := l.refit()
	g := term.Glyphs.For(l.m)
	mark, action, timer := g.Mark(r.State), raw(r, 1), raw(r, 2)
	past := !r.Closed && r.State != term.Unknown && r.Clock.Past()
	spinning := false
	switch {
	case r.State == term.Unknown:
		mark, action, r.Closed = g.Unknown, "unknown", false
	case past:
		mark = g.Attention
	case !r.Closed && r.Live:
		mark = term.SpinGlyph(g, l.Spin)
		spinning = true
	}
	rawName := raw(r, 0)
	padLen := max(kind-term.Measure(rawName), 0)
	padName := rawName + strings.Repeat(" ", padLen)
	headPlain := mark + " " + padName + " "
	if r.Closed {
		return term.PaintToken(l.m, term.TokenMuted, column(width, headPlain, timer, term.Measure(headPlain)))
	}

	room := width - term.Measure(timer)
	if timer != "" {
		room--
	}
	room = max(room, term.Measure(headPlain))
	availAfterHead := max(room-term.Measure(headPlain), 0)

	var midRendered string
	var midCols int
	if r.State != term.Unknown && l.redraws() && r.Clock.Total > 0 {
		actionShown, sep, barRendered := l.countedParts(availAfterHead, action, r.Clock)
		if spinning && l.redraws() && l.m.Color && actionShown != "" {
			midRendered = term.Shimmer(actionShown, l.Spin, l.m) + sep + barRendered
		} else {
			midRendered = actionShown + sep + barRendered
		}
		midCols = term.Measure(actionShown) + len(sep) + term.Measure(barRendered)
	} else {
		actionShown := cutTo(action, availAfterHead)
		if timer == "" {
			actionShown = strings.TrimRight(actionShown, " ")
		}
		if spinning && l.redraws() && l.m.Color && actionShown != "" {
			midRendered = term.Shimmer(actionShown, l.Spin, l.m)
		} else {
			midRendered = actionShown
		}
		midCols = term.Measure(actionShown)
	}

	var markRendered string
	switch {
	case r.State == term.Unknown:
		markRendered = term.PaintToken(l.m, term.TokenUnknown, mark)
	case past:
		markRendered = term.PaintToken(l.m, term.TokenWarn, mark)
	case spinning:
		markRendered = term.PaintToken(l.m, term.TokenAccent, mark)
	default:
		markRendered = term.Paint(l.m.Color, r.State.ColorAttr(l.m), mark)
	}

	nameRendered := padName
	if l.m.Color && rawName != "" {
		nameRendered = term.Bold + rawName + term.Reset + strings.Repeat(" ", padLen)
	}

	if timer == "" && midCols == 0 {
		return markRendered + " " + strings.TrimRight(nameRendered, " ")
	}
	leftRendered := markRendered + " " + nameRendered + " " + midRendered
	leftCols := term.Measure(headPlain) + midCols
	if timer == "" {
		return leftRendered
	}
	gap := max(width-leftCols-term.Measure(timer), 1)
	timerRendered := timer
	if past {
		timerRendered = term.PaintToken(l.m, term.TokenWarn, timer)
	}
	return leftRendered + strings.Repeat(" ", gap) + timerRendered
}

func (l *Live) countedParts(availAfterHead int, action string, c render.Clock) (actionShown, sep, barRendered string) {
	nums := c.CountString()
	sep = gutter
	if action == "" {
		sep = " "
	}
	if rest := availAfterHead - term.Measure(action) - len(sep); rest >= term.Measure(nums) {
		return action, sep, BarMode(l.m, c.Done, c.Total, nums, rest)
	}
	budget := max(availAfterHead-len(sep)-term.Measure(nums), 0)
	actionShown = strings.TrimRight(cutTo(action, budget), " ")
	if actionShown == "" {
		sep = " "
	}
	return actionShown, sep, nums
}

// BarMode draws a bounded count's progress in width columns using m's GlyphSet,
// followed by nums (which are never cut).
func BarMode(m term.Mode, done, total int64, nums string, width int) string {
	if total <= 0 {
		return nums
	}
	room := width - term.Measure(nums)
	minTrack := 1
	if nums != "" {
		room--
		minTrack = 3
	}
	if room < minTrack {
		return nums
	}
	g := term.Glyphs.For(m)
	clamped := min(max(done, 0), total)
	filled := int(int64(room) * clamped / total)
	if clamped > 0 && filled == 0 && room >= 2 {
		filled = 1
	}
	var track strings.Builder
	if filled > 0 {
		track.WriteString(term.PaintToken(m, term.TokenAccent, strings.Repeat(g.BarDone, filled)))
	}
	if left := room - filled; left > 0 {
		track.WriteString(term.PaintToken(m, term.TokenRule, strings.Repeat(g.BarLeft, left)))
	}
	if nums == "" {
		return track.String()
	}
	return track.String() + " " + nums
}

// Bar draws an uncolored UTF-8 bounded progress bar in width columns.
func Bar(done, total int64, nums string, width int) string {
	return BarMode(term.Mode{Surface: term.Screen, Redraw: true}, done, total, nums, width)
}

// FormatBytes formats a byte count in decimal units (`999 B`, `1.5 kB`, `9.9 MB`, `1.2 GB`).
func FormatBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	switch {
	case n < 1000:
		return fmt.Sprintf("%d B", n)
	case n < 1000*1000:
		return fmt.Sprintf("%.1f kB", float64(n)/1e3)
	case n < 1000*1000*1000:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/1e9)
}

// FormatRate formats bytes per second over d, or "" when d <= 0 or n <= 0.
func FormatRate(n int64, d time.Duration) string {
	if d <= 0 || n <= 0 {
		return ""
	}
	return FormatBytes(int64(float64(n)/d.Seconds())) + "/s"
}

const settleETA = 2 * time.Second

// ByteProgress renders bounded byte transfer progress with a BarMode track,
// decimal byte counts, transfer rate, and settled ETA (`<dur> left` once
// elapsed >= 2s). For unbounded transfers (total <= 0), it never draws a fake
// bar or ETA, returning bytes and elapsed words only.
func ByteProgress(done, total int64, elapsed time.Duration, m term.Mode, width int) string {
	if width < term.MinWidth {
		width = term.DefaultWidth
	}
	done = max(done, 0)
	if total <= 0 {
		if done == 0 {
			return render.ClockDur(elapsed)
		}
		if rate := FormatRate(done, elapsed); rate != "" {
			return FormatBytes(done) + ", " + rate + "  " + render.ClockDur(elapsed)
		}
		return FormatBytes(done) + "  " + render.ClockDur(elapsed)
	}

	shownDone := min(done, total)
	base := FormatBytes(shownDone) + " of " + FormatBytes(total)
	rate := FormatRate(shownDone, elapsed)
	eta := ""
	if elapsed >= settleETA && shownDone > 0 && shownDone < total {
		bps := float64(shownDone) / elapsed.Seconds()
		if bps > 0 {
			rem := time.Duration(float64(total-shownDone) / bps * float64(time.Second))
			eta = render.ClockDur(max(rem, time.Second)) + " left"
		}
	}

	if m.Surface != term.Screen || !m.Redraw {
		if rate != "" {
			return base + ", " + rate
		}
		return base
	}

	if rate != "" && eta != "" {
		full := base + ", " + rate + ", " + eta
		if term.Measure(full)+4 <= width {
			return BarMode(m, shownDone, total, full, width)
		}
	}
	if rate != "" {
		withRate := base + ", " + rate
		if term.Measure(withRate)+4 <= width {
			return BarMode(m, shownDone, total, withRate, width)
		}
	}
	return BarMode(m, shownDone, total, base, width)
}

// Replace moves up over onScreen lines, writes lines in their place (erasing
// each line before writing), and clears any leftover rows beneath.
func Replace(w io.Writer, onScreen int, lines []string) error {
	var b strings.Builder
	if onScreen > 0 {
		b.WriteString(term.Up(onScreen))
	}
	for _, l := range lines {
		b.WriteString(term.EraseLine)
		b.WriteString(l)
		b.WriteString("\n")
	}
	if extra := onScreen - len(lines); extra > 0 {
		for i := 0; i < extra; i++ {
			b.WriteString(term.EraseLine + "\n")
		}
		b.WriteString(term.Up(extra))
	}
	_, err := fmt.Fprint(w, b.String())
	return err
}

func raw(r render.Row, i int) string {
	if i < len(r.Cells) {
		return r.Cells[i]
	}
	return ""
}

func join(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "  " + b
}

func headRoom(width int, tail, timer string) int {
	room := width - term.Measure(timer)
	if timer != "" {
		room--
	}
	if tail != "" {
		room -= term.Measure(tail) + 2
	}
	return room
}

func (l *Live) bold(line, word string, at int) string {
	if !l.m.Color || word == "" || len(line) < at+len(word) || line[at:at+len(word)] != word {
		return line
	}
	return line[:at] + term.Bold + word + term.Reset + line[at+len(word):]
}

func column(width int, left, timer string, keep int) string {
	room := width - term.Measure(timer)
	if timer != "" {
		room--
	}
	room = max(room, keep)
	left = cutTo(left, room)
	if timer == "" {
		return strings.TrimRight(left, " ")
	}
	gap := max(width-term.Measure(left)-term.Measure(timer), 1)
	return left + strings.Repeat(" ", gap) + timer
}

func cutTo(s string, width int) string {
	width = max(width, 0)
	if term.Measure(s) <= width {
		return s
	}
	ellCols := term.Measure(term.Ellipsis)
	if width <= ellCols {
		h, t := term.CutAt(s, width)
		return h + t
	}
	h, t := term.CutAt(s, width-ellCols)
	return h + term.Ellipsis + t
}
