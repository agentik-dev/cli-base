package term

import "strings"

// DefaultCommandOpenings are the default prefixes recognized as runnable shell
// commands when WrapOpts.CommandOpenings is nil.
var DefaultCommandOpenings = []string{"sudo ", "ssh ", "make "}

// WrapOpts customizes which command prefixes WrapLinesWith, StartsCommandWith,
// and OpensCommandWith keep whole across line wraps.
type WrapOpts struct {
	CommandOpenings []string
}

func (o WrapOpts) openings() []string {
	if len(o.CommandOpenings) > 0 {
		return o.CommandOpenings
	}
	return DefaultCommandOpenings
}

// Hang wraps text to width columns after head, indenting continuation lines to
// Measure(head) columns. Widths below MinWidth use DefaultWidth.
func Hang(head, text string, width int) []string {
	if width < MinWidth {
		width = DefaultWidth
	}
	pad := strings.Repeat(" ", Measure(head))
	var out []string
	cur := head
	for i, w := range strings.Split(text, " ") {
		switch {
		case i == 0:
			cur += w
		case Measure(cur)+1+Measure(w) > width:
			out = append(out, cur)
			cur = pad + w
		default:
			cur += " " + w
		}
	}
	return append(out, cur)
}

// WrapLines wraps s to width columns using DefaultCommandOpenings. Lines
// indented by 4+ spaces or holding a runnable command stay whole.
func WrapLines(s string, width int) []string {
	return WrapLinesWith(s, width, WrapOpts{})
}

// WrapLinesWith wraps s to width columns (using DefaultWidth when width <
// MinWidth) while preserving runnable commands matching opts intact.
func WrapLinesWith(s string, width int, opts WrapOpts) []string {
	if width < MinWidth {
		width = DefaultWidth
	}
	return WrapAtWith(s, width, opts)
}

// WrapAtWith wraps s to the exact width given (even below MinWidth) while
// keeping 4-space indented lines and runnable commands matching opts whole.
func WrapAtWith(s string, width int, opts WrapOpts) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if Measure(line) <= width || strings.HasPrefix(line, "    ") || OpensCommandWith(strings.TrimLeft(line, " "), opts) {
			out = append(out, line)
			continue
		}
		out = append(out, WrapWordsWith(line, width, opts)...)
	}
	return out
}

// WrapWordsWith breaks a single line at spaces to width columns, preserving
// leading ANSI color escapes on the first line, hanging continuations at the
// visible indent, keeping backticked spans whole, and moving trailing `: <cmd>`
// commands onto their own line intact when needed.
func WrapWordsWith(line string, width int, opts WrapOpts) []string {
	var out []string
	marks := leadingMarks(line)
	after := line[len(marks):]
	body := strings.TrimLeft(after, " ")
	indent := after[:len(after)-len(body)]
	cur := ""
	words := quotedRuns(strings.Split(body, " "))
	for i, word := range words {
		if rest := strings.Join(words[i:], " "); i > 0 && strings.HasSuffix(words[i-1], ":") && StartsCommandWith(rest, opts) {
			if Measure(cur)+1+Measure(rest) <= width {
				cur += " " + rest
			} else {
				out = append(out, cur)
				cur = indent + rest
			}
			break
		}
		switch {
		case i == 0:
			cur = marks + indent + word
		case Measure(cur)+1+Measure(word) <= width:
			cur += " " + word
		default:
			out = append(out, cur)
			cur = indent + word
		}
	}
	return append(out, cur)
}

func leadingMarks(line string) string {
	n := 0
	for {
		e := EscapeLen(line[n:])
		if e == 0 {
			return line[:n]
		}
		n += e
	}
}

func quotedRuns(words []string) []string {
	var out []string
	for i := 0; i < len(words); i++ {
		w := words[i]
		if strings.Count(w, "`")%2 == 1 {
			for j := i + 1; j < len(words); j++ {
				if strings.Count(words[j], "`")%2 == 1 {
					w = strings.Join(words[i:j+1], " ")
					i = j
					break
				}
			}
		}
		out = append(out, w)
	}
	return out
}

// StartsCommand reports whether text opens with one of DefaultCommandOpenings.
func StartsCommand(text string) bool {
	return StartsCommandWith(text, WrapOpts{})
}

// StartsCommandWith reports whether text opens with any prefix in opts.
func StartsCommandWith(text string, opts WrapOpts) bool {
	for _, o := range opts.openings() {
		if o != "" && strings.HasPrefix(text, o) {
			return true
		}
	}
	return false
}

// OpensCommand reports whether line holds a runnable command at its start,
// after a `: ` label, or as a two-space-separated labeled readout row.
func OpensCommand(line string) bool {
	return OpensCommandWith(line, WrapOpts{})
}

// OpensCommandWith is OpensCommand parameterized by opts.
func OpensCommandWith(line string, opts WrapOpts) bool {
	line = Visible(line)
	_, after, _ := strings.Cut(line, ": ")
	return StartsCommandWith(line, opts) || StartsCommandWith(after, opts) || labeledCommandWith(line, opts)
}

func labeledCommandWith(line string, opts WrapOpts) bool {
	label, rest, ok := strings.Cut(strings.TrimLeft(line, " "), "  ")
	if !ok || label == "" || strings.ContainsAny(label, " :") {
		return false
	}
	return StartsCommandWith(strings.TrimLeft(rest, " "), opts)
}
