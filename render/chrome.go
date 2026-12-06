package render

import (
	"strings"

	"github.com/agentik-dev/cli-base/term"
)

// Rule draws a width-aware horizontal divider on Screen, bare when label is
// empty or titled when label is set. On Plain or JSON it returns "" for a bare
// rule and the unornamented label for a titled rule.
func Rule(m term.Mode, width int, label string) string {
	if width <= 0 {
		width = term.DefaultWidth
	}
	if m.Surface != term.Screen {
		if label == "" {
			return ""
		}
		return term.PaintToken(m, term.TokenTitle, label)
	}
	g := term.Glyphs.For(m)
	if label == "" {
		return term.PaintToken(m, term.TokenRule, strings.Repeat(g.Rule, width))
	}
	lw := term.Measure(label)
	const leadCols = 2
	if width >= leadCols+1+lw+1+1 {
		lead := strings.Repeat(g.Rule, leadCols)
		trail := strings.Repeat(g.Rule, width-leadCols-1-lw-1)
		return term.PaintToken(m, term.TokenRule, lead) + " " + term.PaintToken(m, term.TokenTitle, label) + " " + term.PaintToken(m, term.TokenRule, trail)
	}
	if width >= leadCols+1+lw {
		lead := strings.Repeat(g.Rule, leadCols)
		return term.PaintToken(m, term.TokenRule, lead) + " " + term.PaintToken(m, term.TokenTitle, label)
	}
	return term.PaintToken(m, term.TokenTitle, CutHead(label, width))
}

// SectionHeader draws a titled horizontal rule with optional right-aligned
// metadata on Screen, degrading to plain text without rule glyphs off-Screen.
func SectionHeader(title, rightMeta string, m term.Mode, width int) string {
	if width <= 0 {
		width = term.DefaultWidth
	}
	if rightMeta == "" {
		return Rule(m, width, title)
	}
	if m.Surface != term.Screen {
		if title == "" {
			return term.PaintToken(m, term.TokenMuted, rightMeta)
		}
		return term.PaintToken(m, term.TokenTitle, title) + "  " + term.PaintToken(m, term.TokenMuted, rightMeta)
	}
	g := term.Glyphs.For(m)
	mw := term.Measure(rightMeta)
	if title == "" {
		if width >= mw+2 {
			lead := strings.Repeat(g.Rule, width-mw-1)
			return term.PaintToken(m, term.TokenRule, lead) + " " + term.PaintToken(m, term.TokenMuted, rightMeta)
		}
		return term.PaintToken(m, term.TokenMuted, CutHead(rightMeta, width))
	}
	tw := term.Measure(title)
	const leadCols = 2
	if width >= leadCols+1+tw+1+1+1+mw {
		lead := strings.Repeat(g.Rule, leadCols)
		mid := strings.Repeat(g.Rule, width-leadCols-1-tw-1-1-mw)
		return term.PaintToken(m, term.TokenRule, lead) + " " + term.PaintToken(m, term.TokenTitle, title) + " " +
			term.PaintToken(m, term.TokenRule, mid) + " " + term.PaintToken(m, term.TokenMuted, rightMeta)
	}
	if width >= tw+2+mw {
		gap := width - tw - mw
		return term.PaintToken(m, term.TokenTitle, title) + strings.Repeat(" ", gap) + term.PaintToken(m, term.TokenMuted, rightMeta)
	}
	if width >= mw+4 {
		cut := CutHead(title, width-mw-2)
		return term.PaintToken(m, term.TokenTitle, cut) + "  " + term.PaintToken(m, term.TokenMuted, rightMeta)
	}
	return term.PaintToken(m, term.TokenTitle, CutHead(title, width))
}

// HeaderBanner renders a top title line with optional right-aligned metadata
// and a full-width rule beneath on Screen (single line without rule on Plain).
func HeaderBanner(m term.Mode, width int, title, meta string) []string {
	if width <= 0 {
		width = term.DefaultWidth
	}
	if m.Surface != term.Screen {
		if meta == "" {
			return []string{term.PaintToken(m, term.TokenTitle, title)}
		}
		if title == "" {
			return []string{term.PaintToken(m, term.TokenMuted, meta)}
		}
		return []string{term.PaintToken(m, term.TokenTitle, title) + "  " + term.PaintToken(m, term.TokenMuted, meta)}
	}
	var head string
	switch {
	case meta == "":
		head = term.PaintToken(m, term.TokenTitle, CutHead(title, width))
	case title == "":
		head = term.PaintToken(m, term.TokenMuted, CutHead(meta, width))
	default:
		tw, mw := term.Measure(title), term.Measure(meta)
		if tw+2+mw <= width {
			gap := width - tw - mw
			head = term.PaintToken(m, term.TokenTitle, title) + strings.Repeat(" ", gap) + term.PaintToken(m, term.TokenMuted, meta)
		} else if width >= mw+4 {
			cut := CutHead(title, width-mw-2)
			head = term.PaintToken(m, term.TokenTitle, cut) + "  " + term.PaintToken(m, term.TokenMuted, meta)
		} else {
			head = term.PaintToken(m, term.TokenTitle, CutHead(title, width))
		}
	}
	return []string{strings.TrimRight(head, " "), Rule(m, width, "")}
}

// Badge renders a semantic state mark routed through term.Glyphs.For(m) beside
// optional text.
func Badge(m term.Mode, state term.State, text string) string {
	g := term.Glyphs.For(m)
	mark := term.Paint(m.Color, state.ColorAttr(m), g.Mark(state))
	if text == "" {
		return mark
	}
	return mark + " " + text
}

// ElapsedBadge formats dur muted normally or in TokenWarn when past budget.
func ElapsedBadge(m term.Mode, dur string, past bool) string {
	if dur == "" {
		return ""
	}
	if past {
		return term.PaintToken(m, term.TokenWarn, dur)
	}
	return term.PaintToken(m, term.TokenMuted, dur)
}

// Table renders a headed Static table as lines without trailing newlines.
func Table(title string, cols []Column, rows []Row, m term.Mode, width int) []string {
	f := Frame{
		Title:   title,
		Columns: cols,
		Rows:    rows,
		Header:  len(cols) > 0,
	}
	raw := strings.TrimSuffix(string(Static(f, m, width)), "\n")
	if raw == "" {
		return nil
	}
	return strings.Split(raw, "\n")
}
