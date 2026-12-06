package term

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// East Asian Wide and Fullwidth ranges per wcwidth.
var wide = []struct{ lo, hi rune }{
	{0x1100, 0x115F},
	{0x2329, 0x232A},
	{0x2E80, 0x303E},
	{0x3041, 0xA4CF},
	{0xAC00, 0xD7A3},
	{0xF900, 0xFAFF},
	{0xFE30, 0xFE6F},
	{0xFF00, 0xFF60},
	{0xFFE0, 0xFFE6},
	{0x20000, 0x2FFFD},
	{0x30000, 0x3FFFD},
}

// RuneColumns returns the terminal column width of r: 0 for combining or format
// runes, 2 for East Asian Wide/Fullwidth runes, and 1 otherwise.
func RuneColumns(r rune) int {
	if unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf) {
		return 0
	}
	for _, w := range wide {
		if r >= w.lo && r <= w.hi {
			return 2
		}
	}
	return 1
}

// EscapeLen returns the byte length of a leading ANSI escape sequence in s, or
// 0 if s does not begin with ESC.
func EscapeLen(s string) int {
	if !strings.HasPrefix(s, "\033") {
		return 0
	}
	if !strings.HasPrefix(s, "\033[") {
		return min(len(s), 2)
	}
	for i := 2; i < len(s); i++ {
		if s[i] >= 0x40 && s[i] <= 0x7E {
			return i + 1
		}
	}
	return len(s)
}

func walk(s string, each func(piece string, cols int)) {
	for len(s) > 0 {
		if n := EscapeLen(s); n > 0 {
			each(s[:n], 0)
			s = s[n:]
			continue
		}
		r, n := utf8.DecodeRuneInString(s)
		each(s[:n], RuneColumns(r))
		s = s[n:]
	}
}

// Measure returns the visible display column width of s, ignoring ANSI escapes.
func Measure(s string) int {
	n := 0
	walk(s, func(_ string, c int) { n += c })
	return n
}

// Visible strips all ANSI escape sequences from s, returning visible text.
func Visible(s string) string {
	var b strings.Builder
	walk(s, func(p string, _ int) {
		if !strings.HasPrefix(p, "\033") {
			b.WriteString(p)
		}
	})
	return b.String()
}

// RowsAt returns the number of wrapped screen rows s occupies at width columns.
func RowsAt(s string, width int) int {
	rows, col := 1, 0
	walk(s, func(_ string, c int) {
		if col+c > width {
			rows, col = rows+1, 0
		}
		col += c
	})
	return rows
}

// CutAt truncates s to at most cols visible columns while preserving any
// trailing ANSI escape sequences in tail so opened SGR attributes still reset.
func CutAt(s string, cols int) (head, tail string) {
	var h, t strings.Builder
	col, past := 0, false
	walk(s, func(p string, c int) {
		switch {
		case !past && col+c <= cols:
			h.WriteString(p)
			col += c
		case c == 0 && strings.HasPrefix(p, "\033"):
			past = true
			t.WriteString(p)
		default:
			past = true
		}
	})
	return h.String(), t.String()
}
