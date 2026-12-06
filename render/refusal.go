package render

import (
	"strings"

	"github.com/agentik-dev/cli-base/term"
)

// Fact is one labeled diagnostic row under a Refusal's headline.
type Fact struct{ Label, Value string }

// Heading maps a refusal code to its short screen kind Label and State phrase.
type Heading struct{ Label, State string }

// ReportPrefix stripped from Next on screen while preserved in the 1-line log form.
const ReportPrefix = "report it: "

// RefusalCatalog supplies optional domain code tables and command matchers for
// Refusal.LinesWith, CardWith, LineWith, RowWith, HeadlineWith, and ServedWith.
type RefusalCatalog struct {
	Headlines       map[string]Heading
	LineHeads       map[string]string
	StepLabels      map[string]string
	RemoteCommand   func(string) bool
	CommandOpenings []string
	DefaultLabel    string // defaults to "server"
	DefaultStepStop string // defaults to "the step stopped"
}

// Refusal models a structured CLI refusal with separate Screen/Plain rows and
// a 1-line survey/log representation. Note: no field is named Recovery so
// AST literal scanners on error types never misclassify Refusal struct literals.
type Refusal struct {
	Code        string
	Label       string
	Thing       string
	Chosen      bool
	State       string
	StateWraps  bool
	What        string
	Why         string
	Next        string
	NextCommand bool
	Then        []string
	Fix         string
	FixInShell  bool
	Ways        []Fact
	Kin         []string
	Rows        []Fact
	At          string
	Log         string
	Given       string

	RPCCode         int
	Method          string
	Step            string
	MessageRaw      string
	RecoveryRaw     string
	TargetVer       string
	Inner           string
	CommandOpenings []string
}

func (r Refusal) wrapOpts(cat RefusalCatalog) term.WrapOpts {
	if len(r.CommandOpenings) == 0 {
		return term.WrapOpts{CommandOpenings: cat.CommandOpenings}
	}
	if len(cat.CommandOpenings) == 0 {
		return term.WrapOpts{CommandOpenings: r.CommandOpenings}
	}
	merged := make([]string, 0, len(r.CommandOpenings)+len(cat.CommandOpenings))
	merged = append(merged, r.CommandOpenings...)
	merged = append(merged, cat.CommandOpenings...)
	return term.WrapOpts{CommandOpenings: merged}
}

// Quoted wraps a user-chosen identifier in ASCII double quotes.
func Quoted(name string) string { return `"` + name + `"` }

// Headline returns the 1-line log headline using an empty RefusalCatalog.
func (r Refusal) Headline() string { return r.HeadlineWith(RefusalCatalog{}) }

// HeadlineWith returns the 1-line log headline resolved against cat.
func (r Refusal) HeadlineWith(cat RefusalCatalog) string {
	if r.What != "" {
		return r.What
	}
	if cat.LineHeads != nil {
		if h, ok := cat.LineHeads[r.Code]; ok {
			return h
		}
	}
	if r.Step != "" {
		if cat.StepLabels != nil {
			if l, ok := cat.StepLabels[r.Step]; ok {
				return l + " stopped"
			}
		}
		if cat.DefaultStepStop != "" {
			return cat.DefaultStepStop
		}
		return "the step stopped"
	}
	return "refused"
}

// Row returns row 1's label and value using an empty RefusalCatalog.
func (r Refusal) Row() (label, value string) { return r.RowWith(RefusalCatalog{}) }

// RowWith returns row 1's label and value resolved against cat.
func (r Refusal) RowWith(cat RefusalCatalog) (label, value string) {
	var h Heading
	if cat.Headlines != nil {
		h = cat.Headlines[r.Code]
	}
	label, state := r.Label, r.State
	if label == "" {
		label = h.Label
	}
	if state == "" {
		state = h.State
	}
	if label == "" {
		if cat.DefaultLabel != "" {
			label = cat.DefaultLabel
		} else {
			label = "server"
		}
	}
	thing := r.Thing
	if r.Chosen && thing != "" && state != "" {
		thing = Quoted(thing)
	}
	return label, strings.TrimSpace(thing + " " + state)
}

// Served reports whether r has no client State or Headlines entry.
func (r Refusal) Served() bool { return r.ServedWith(RefusalCatalog{}) }

// ServedWith reports whether r has no State and is absent from cat.Headlines.
func (r Refusal) ServedWith(cat RefusalCatalog) bool {
	ok := false
	if cat.Headlines != nil {
		_, ok = cat.Headlines[r.Code]
	}
	return r.State == "" && !ok
}

// RowCol is the 0-based column where a refusal row's value starts.
const RowCol = 2 + RowLabel + 1

const rowCol = RowCol

func labelCell(label string) string {
	return label + strings.Repeat(" ", max(1, RowLabel+1-term.Measure(label)))
}

// Lines renders the uncarded multi-row refusal using an empty RefusalCatalog.
func (r Refusal) Lines(g term.GlyphSet, width int) []string {
	return r.LinesWith(g, width, RefusalCatalog{})
}

// LinesWith renders the uncarded multi-row refusal resolved against cat.
func (r Refusal) LinesWith(g term.GlyphSet, width int, cat RefusalCatalog) []string {
	wrap := width >= term.MinWidth
	wopts := r.wrapOpts(cat)
	label, value := r.RowWith(cat)
	out := []string{strings.TrimRight(g.Broken+" "+labelCell(label)+value, " ")}
	if wrap && r.StateWraps && term.Measure(out[0]) > width {
		out = term.Hang(g.Broken+" "+labelCell(label), value, width)
	}
	words := r.Given
	if r.ServedWith(cat) && r.Why != "" {
		words = r.Why
	}
	if words != "" {
		lines := strings.Split(words, "\n")
		if wrap {
			lines = term.WrapAtWith(words, width-rowCol, wopts)
		}
		for _, l := range lines {
			out = append(out, strings.Repeat(" ", rowCol)+l)
		}
	}
	for _, f := range r.Rows {
		out = append(out, "  "+labelCell(f.Label)+f.Value)
	}
	at := width
	if !wrap {
		at = term.DefaultWidth
	}
	fix, then, command := strings.TrimPrefix(r.Next, ReportPrefix), r.Then, r.NextCommand
	if r.Fix != "" {
		fix, then, command = r.Fix, nil, true
	}
	if fix != "" {
		head := "  " + labelCell("fix")
		switch {
		case term.Measure(head+fix) <= at || !wrap && (command || holdsCopied(fix, wopts)):
			out = append(out, head+fix)
		case command:
			out = append(out, "  fix", "    "+fix)
		default:
			out = append(out, term.Hang(head, fix, at)...)
		}
	}
	for _, l := range then {
		if term.Measure(strings.Repeat(" ", rowCol)+l) > at {
			out = append(out, "    "+l)
			continue
		}
		out = append(out, strings.Repeat(" ", rowCol)+l)
	}
	if r.At != "" {
		out = append(out, "  "+labelCell("at")+r.At)
	}
	for _, w := range r.Ways {
		if row := "  " + labelCell(w.Label) + w.Value; term.Measure(row) <= at || !wrap {
			out = append(out, row)
		} else {
			out = append(out, "  "+w.Label, "    "+w.Value)
		}
	}
	if r.Log != "" {
		if row := "  " + labelCell("log") + r.Log; term.Measure(row) <= at {
			out = append(out, row)
		} else {
			out = append(out, "  log", "    "+r.Log)
		}
	}
	return out
}

func holdsCopied(s string, opts term.WrapOpts) bool {
	for i := range s {
		if i > 0 && s[i-1] != ' ' && s[i-1] != '`' {
			continue
		}
		rest := strings.TrimPrefix(s[i:], "'")
		if term.StartsCommandWith(rest, opts) || strings.HasPrefix(rest, "/") || strings.HasPrefix(rest, "~/") {
			return true
		}
	}
	return false
}

func (r Refusal) codeText() string {
	if r.Inner != "" {
		return "(" + r.Code + ": " + r.Inner + ")"
	}
	return "(" + r.Code + ")"
}

// Line formats r as a single-line log/JSON summary using an empty RefusalCatalog.
func (r Refusal) Line(g term.GlyphSet) string {
	return r.LineWith(g, RefusalCatalog{})
}

// LineWith formats r as a single-line log/JSON summary resolved against cat.
func (r Refusal) LineWith(_ term.GlyphSet, cat RefusalCatalog) string {
	var why []string
	for _, l := range strings.Split(r.Why, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			why = append(why, l)
		}
	}
	parts := []string{r.HeadlineWith(cat) + " " + r.codeText() + ": " + strings.Join(why, "; ")}
	parts = append(parts, r.Kin...)
	if r.Next != "" {
		parts = append(parts, "next: "+r.Next)
	}
	parts = append(parts, r.Then...)
	return strings.Join(parts, "; ")
}

func paintedLabelCell(m term.Mode, label string) string {
	pad := strings.Repeat(" ", max(1, RowLabel+1-term.Measure(label)))
	return term.PaintToken(m, term.TokenMuted, label) + pad
}

func cardHang(firstHead, contHead, text string, width int, wopts term.WrapOpts) []string {
	room := width - term.Measure(firstHead)
	if room < 10 {
		return []string{strings.TrimRight(firstHead, " "), strings.TrimRight(contHead+text, " ")}
	}
	lines := term.WrapAtWith(text, room, wopts)
	out := make([]string, len(lines))
	out[0] = strings.TrimRight(firstHead+lines[0], " ")
	for i := 1; i < len(lines); i++ {
		out[i] = strings.TrimRight(contHead+lines[i], " ")
	}
	return out
}

// Card renders r on Screen as a copy-safe left-accent callout card using an
// empty RefusalCatalog.
func (r Refusal) Card(m term.Mode, width int) []string {
	return r.CardWith(m, width, RefusalCatalog{})
}

// CardWith renders r on Screen as a copy-safe left-accent callout card with a
// red left vertical rail (`│` / `|`), zero right-hand border, and standalone
// unprefixed indented runnable commands (`    <cmd>`) so triple-click copies a
// clean shell command. On Plain/JSON or width < MinWidth it delegates to LinesWith.
func (r Refusal) CardWith(m term.Mode, width int, cat RefusalCatalog) []string {
	g := term.Glyphs.For(m)
	if m.Surface != term.Screen || width < term.MinWidth {
		return r.LinesWith(g, width, cat)
	}
	wopts := r.wrapOpts(cat)
	isRemoteCmd := RemoteCommand
	if cat.RemoteCommand != nil {
		isRemoteCmd = cat.RemoteCommand
	}

	rail := term.PaintToken(m, term.TokenBroken, g.Accent) + " "
	contPad := rail + strings.Repeat(" ", RowLabel+1)

	label, value := r.RowWith(cat)
	mark := term.Paint(m.Color, term.BoldFG(m.EffectiveTier(), term.TokenBroken), g.Broken)
	row0Head := mark + " " + paintedLabelCell(m, label)
	var out []string
	if r.StateWraps && term.Measure(row0Head+value) > width {
		out = cardHang(row0Head, contPad, value, width, wopts)
	} else {
		out = []string{strings.TrimRight(row0Head+value, " ")}
	}

	words := r.Given
	if r.ServedWith(cat) && r.Why != "" {
		words = r.Why
	}
	if words != "" {
		room := max(width-rowCol, 20)
		for _, l := range term.WrapAtWith(words, room, wopts) {
			out = append(out, strings.TrimRight(contPad+l, " "))
		}
	}

	for _, f := range r.Rows {
		out = append(out, strings.TrimRight(rail+paintedLabelCell(m, f.Label)+f.Value, " "))
	}

	fix, then, command := strings.TrimPrefix(r.Next, ReportPrefix), r.Then, r.NextCommand
	if r.Fix != "" {
		fix, then, command = r.Fix, nil, true
	}
	if fix != "" {
		if command || term.StartsCommandWith(fix, wopts) || isRemoteCmd(fix) {
			out = append(out,
				rail+term.PaintToken(m, term.TokenMuted, "fix"),
				"    "+fix,
			)
		} else {
			head := rail + paintedLabelCell(m, "fix")
			if term.Measure(head+fix) <= width {
				out = append(out, strings.TrimRight(head+fix, " "))
			} else {
				out = append(out, cardHang(head, contPad, fix, width, wopts)...)
			}
		}
	}

	for _, l := range then {
		out = append(out, "    "+l)
	}

	if r.At != "" {
		out = append(out, strings.TrimRight(rail+paintedLabelCell(m, "at")+r.At, " "))
	}

	for _, w := range r.Ways {
		out = append(out,
			rail+term.PaintToken(m, term.TokenMuted, w.Label),
			"    "+w.Value,
		)
	}

	if r.Log != "" {
		row := rail + paintedLabelCell(m, "log") + r.Log
		if term.Measure(row) <= width {
			out = append(out, strings.TrimRight(row, " "))
		} else {
			out = append(out,
				rail+term.PaintToken(m, term.TokenMuted, "log"),
				"    "+r.Log,
			)
		}
	}

	return out
}
