package render

import (
	"strings"

	"github.com/agentik-dev/cli-base/term"
)

// CoverMark classifies a row in a destructive-operation confirmation cover.
type CoverMark int

const (
	// CoverPlain marks a reversible or preserved item (blank mark slot).
	CoverPlain CoverMark = iota
	// CoverUndone marks an irreversible effect (`!`).
	CoverUndone
	// CoverUnknown marks a fact that could not be read (`?`).
	CoverUnknown
)

// CoverRow is one labeled fact in a confirmation cover.
type CoverRow struct {
	Mark         CoverMark
	Label, Value string
	Under        []string
}

// CoverUnread constructs a CoverUnknown row for an unread item.
func CoverUnread(thing string) CoverRow {
	return CoverRow{Mark: CoverUnknown, Label: thing, Value: "unknown"}
}

// Glyph returns m's glyph in g (`!`, `?`, or `" "`).
func (m CoverMark) Glyph(g term.GlyphSet) string {
	switch m {
	case CoverUndone:
		return g.Attention
	case CoverUnknown:
		return g.Unknown
	}
	return " "
}

// CoverColumn computes the aligned value column offset for labels.
func CoverColumn(labels []string) int {
	at := RowLabel + 1
	for _, l := range labels {
		at = max(at, term.Measure(l)+2)
	}
	return at
}

// CoverLines formats rows as an aligned confirmation cover at width columns.
func CoverLines(g term.GlyphSet, rows []CoverRow, width int) []string {
	labels := make([]string, len(rows))
	for i, r := range rows {
		labels[i] = r.Label
	}
	at := CoverColumn(labels)
	var out []string
	for _, r := range rows {
		head := "  " + r.Mark.Glyph(g) + " " + r.Label + strings.Repeat(" ", at-term.Measure(r.Label))
		for _, l := range term.Hang(head, r.Value, width) {
			out = append(out, strings.TrimRight(l, " "))
		}
		pad := strings.Repeat(" ", term.Measure(head))
		for _, u := range r.Under {
			for _, l := range term.Hang(pad, u, width) {
				out = append(out, strings.TrimRight(l, " "))
			}
		}
	}
	return out
}
