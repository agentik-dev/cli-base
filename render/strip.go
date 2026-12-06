package render

import (
	"strconv"
	"strings"

	"github.com/agentik-dev/cli-base/term"
)

// StripItem represents one phase in a horizontal step-progress strip.
type StripItem struct {
	State term.State
	Label string
	Live  bool
}

// Strip renders a step-progress strip, collapsing completed labels left-to-right
// first on narrow Screen widths while never dropping any state mark.
func Strip(items []StripItem, m term.Mode, width, spin int) string {
	if len(items) == 0 {
		return ""
	}
	if width <= 0 {
		width = term.DefaultWidth
	}
	g := term.Glyphs.For(m)
	collapsed := make([]bool, len(items))
	for i, it := range items {
		if it.Label == "" {
			collapsed[i] = true
		}
	}

	if m.Surface == term.Screen {
		for i, it := range items {
			if stripMeasure(items, collapsed, g, m, spin) <= width {
				break
			}
			if !collapsed[i] && (it.State == term.OK || it.State == term.Done) {
				collapsed[i] = true
			}
		}
		for i := len(items) - 1; i >= 0; i-- {
			if stripMeasure(items, collapsed, g, m, spin) <= width {
				break
			}
			if !collapsed[i] && !items[i].Live && (items[i].State == term.Waiting || items[i].State == term.Skipped) {
				collapsed[i] = true
			}
		}
		for i, it := range items {
			if stripMeasure(items, collapsed, g, m, spin) <= width {
				break
			}
			if !collapsed[i] && !it.Live {
				collapsed[i] = true
			}
		}
		for i := range items {
			if stripMeasure(items, collapsed, g, m, spin) <= width {
				break
			}
			if !collapsed[i] {
				collapsed[i] = true
			}
		}
	}

	var b strings.Builder
	for i, it := range items {
		if i > 0 {
			if collapsed[i-1] {
				b.WriteString(" ")
			} else {
				b.WriteString("  ")
			}
		}
		b.WriteString(renderStripItem(it, collapsed[i], g, m, spin))
	}
	return strings.TrimRight(b.String(), " ")
}

func stripMark(it StripItem, g term.GlyphSet, m term.Mode, spin int) (raw, painted string) {
	if it.Live && m.Redraw && m.Surface == term.Screen && it.State != term.Unknown && len(g.Spinner) > 0 {
		raw = term.SpinGlyph(g, spin)
		return raw, term.PaintToken(m, term.TokenAccent, raw)
	}
	raw = g.Mark(it.State)
	return raw, term.Paint(m.Color, it.State.ColorAttr(m), raw)
}

func stripMeasure(items []StripItem, collapsed []bool, g term.GlyphSet, m term.Mode, spin int) int {
	w := 0
	for i, it := range items {
		if i > 0 {
			if collapsed[i-1] {
				w++
			} else {
				w += 2
			}
		}
		raw, _ := stripMark(it, g, m, spin)
		w += term.Measure(raw)
		if !collapsed[i] && it.Label != "" {
			w += 1 + term.Measure(it.Label)
		}
	}
	return w
}

func renderStripItem(it StripItem, collapsed bool, g term.GlyphSet, m term.Mode, spin int) string {
	_, mark := stripMark(it, g, m, spin)
	if collapsed || it.Label == "" {
		return mark
	}
	var lbl string
	switch {
	case it.Live && m.Redraw && m.Surface == term.Screen && it.State != term.Unknown:
		lbl = term.Shimmer(it.Label, spin, m)
	case it.State == term.OK || it.State == term.Done || it.State == term.Waiting || it.State == term.Skipped:
		lbl = term.PaintToken(m, term.TokenMuted, it.Label)
	default:
		lbl = it.Label
	}
	return mark + " " + lbl
}

// BubbleStrip renders a compact connected step track (`✓─✓─!─→─·─·  [4/6] label`
// on UTF-8 Screen, `[+ + ! > . .]` under Mode.ASCII).
func BubbleStrip(steps []term.State, current int, label string, m term.Mode, width int) string {
	if len(steps) == 0 {
		return ""
	}
	if width <= 0 {
		width = term.DefaultWidth
	}
	g := term.Glyphs.For(m)
	pos := current + 1
	if pos < 1 {
		pos = 1
	}
	if pos > len(steps) {
		pos = len(steps)
	}
	counter := "[" + strconv.Itoa(pos) + "/" + strconv.Itoa(len(steps)) + "]"

	var track string
	if m.ASCII {
		parts := make([]string, len(steps))
		for i, st := range steps {
			parts[i] = bubbleMark(st, i == current, g, m)
		}
		track = "[" + strings.Join(parts, " ") + "]"
	} else {
		var b strings.Builder
		conn := term.PaintToken(m, term.TokenRule, g.Rule)
		if m.Surface != term.Screen {
			conn = " "
		}
		for i, st := range steps {
			if i > 0 {
				b.WriteString(conn)
			}
			b.WriteString(bubbleMark(st, i == current, g, m))
		}
		track = b.String()
	}

	if m.Surface != term.Screen {
		if label == "" {
			return track + " " + counter
		}
		return track + " " + counter + " " + label
	}

	trackW := term.Measure(track)
	counterPainted := term.PaintToken(m, term.TokenMuted, counter)
	counterW := term.Measure(counter)

	if label != "" {
		fullW := trackW + 2 + counterW + 1 + term.Measure(label)
		if fullW <= width {
			return track + "  " + counterPainted + " " + label
		}
		if trackW+2+term.Measure(label) <= width {
			return track + "  " + label
		}
		if rem := width - trackW - 2; rem >= 4 {
			return track + "  " + CutHead(label, rem)
		}
	}
	if trackW+2+counterW <= width {
		return track + "  " + counterPainted
	}
	if trackW <= width {
		return track
	}
	if label != "" {
		if counterW+1+term.Measure(label) <= width {
			return counterPainted + " " + label
		}
		if rem := width - counterW - 1; rem >= 4 {
			return counterPainted + " " + CutHead(label, rem)
		}
	}
	return counterPainted
}

func bubbleMark(st term.State, isCurrent bool, g term.GlyphSet, m term.Mode) string {
	if isCurrent && st == term.Waiting {
		return term.PaintToken(m, term.TokenAccent, g.Transition)
	}
	return term.Paint(m.Color, st.ColorAttr(m), g.Mark(st))
}
