package render

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/agentik-dev/cli-base/term"
)

// WelcomeCmd describes one runnable command row on a front-door welcome screen
// or quick-start walk.
type WelcomeCmd struct {
	// Step is an optional step prefix such as "1. " rendered muted on Screen
	// ahead of Command (also auto-detected when Command opens with "<digits>. ").
	Step string
	// Command is the literal command text, rendered in TokenAccent on Screen and
	// never wrapped across lines.
	Command string
	// Gloss is the brief explanation column rendered in TokenMuted when the row
	// fits within width.
	Gloss string
}

// WelcomeFooter describes a labeled follow-up command pointer at the bottom of
// a welcome screen (for example Label: "Next", Command: "nodectl discover").
type WelcomeFooter struct {
	Label   string
	Command string
}

// WelcomeSpec configures a local-state-aware front-door welcome screen.
type WelcomeSpec struct {
	Name            string
	Version         string
	State           term.State
	Summary         string
	Targets         []string
	TargetSuffix    string
	Commands        []WelcomeCmd
	Footers         []WelcomeFooter
	CommandOpenings []string
}

// HelpGroupSummary describes one topic or command group row in a layered help index.
type HelpGroupSummary struct {
	Name    string
	Summary string
}

// HelpIndexSpec configures a scannable Level-1 help index (<tool> help).
type HelpIndexSpec struct {
	Name         string
	Tagline      string
	Version      string
	StartTitle   string
	StartWalk    []WelcomeCmd
	GroupsTitle  string
	Groups       []HelpGroupSummary
	CommandUsage WelcomeCmd
}

// HelpStyleOpts customizes optional tool-specific hints for StyleHelpPageWith.
type HelpStyleOpts struct {
	ToolName        string
	CommandOpenings []string
}

const (
	helpInlineDescCol = 20
	middleDotRune     = '\u00b7'
)

func paintTok(m term.Mode, tok term.Token, s string) string {
	return term.PaintToken(m, tok, s)
}

func paintBoldTok(m term.Mode, tok term.Token, s string) string {
	if s == "" {
		return ""
	}
	attr := term.BoldFG(m.EffectiveTier(), tok)
	if attr == "" {
		return s
	}
	return attr + s + term.Reset
}

func formatFooterLabel(label string) string {
	if label == "" {
		return ""
	}
	if strings.HasSuffix(label, ": ") {
		return label
	}
	if strings.HasSuffix(label, ":") {
		return label + " "
	}
	return label + ": "
}

func splitWelcomeStep(c WelcomeCmd) (step, cmd string) {
	if c.Step != "" {
		return c.Step, c.Command
	}
	s := c.Command
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i > 0 && i+2 <= len(s) && s[i] == '.' && s[i+1] == ' ' {
		return s[:i+2], s[i+2:]
	}
	return "", s
}

type welcomeWord struct {
	vis     string
	painted string
}

// RenderWelcome renders a compact, local-state-aware front-door welcome screen
// on Screen and degrades to clean unornamented lines on Plain.
//
// On Screen, stripping ANSI escapes yields the exact NO_COLOR output byte-for-byte.
func RenderWelcome(spec WelcomeSpec, m term.Mode, width int) string {
	if width <= 0 {
		width = term.DefaultWidth
	}
	if m.Surface != term.Screen {
		var lines []string
		head := strings.TrimSpace(spec.Name + " " + spec.Version)
		if head != "" {
			lines = append(lines, head)
		}
		plainSummary := spec.Summary + strings.Join(spec.Targets, ", ") + spec.TargetSuffix
		if plainSummary != "" {
			lines = append(lines, term.WrapLinesWith(plainSummary, width, term.WrapOpts{CommandOpenings: spec.CommandOpenings})...)
		}
		lines = append(lines, renderWelcomeRows(spec.Commands, term.Mode{Surface: term.Plain}, width)...)
		for _, f := range spec.Footers {
			lbl := formatFooterLabel(f.Label)
			if f.Command == "" {
				lines = append(lines, strings.TrimRight(lbl, " "))
			} else {
				lines = append(lines, lbl+f.Command)
			}
		}
		if len(lines) == 0 {
			return ""
		}
		return strings.Join(lines, "\n") + "\n"
	}

	var lines []string
	if spec.Name != "" || spec.Version != "" {
		lines = append(lines, HeaderBanner(m, width, spec.Name, spec.Version)...)
	}
	if spec.Summary != "" || len(spec.Targets) > 0 {
		lines = append(lines, renderWelcomeSummary(spec, m, width)...)
	}
	lines = append(lines, renderWelcomeRows(spec.Commands, m, width)...)

	var footLines []string
	for _, f := range spec.Footers {
		lbl := formatFooterLabel(f.Label)
		switch {
		case f.Command == "":
			footLines = append(footLines, paintTok(m, term.TokenMuted, strings.TrimRight(lbl, " ")))
		case term.Measure(lbl)+term.Measure(f.Command) <= width:
			footLines = append(footLines, paintTok(m, term.TokenMuted, lbl)+paintTok(m, term.TokenAccent, f.Command))
		default:
			footLines = append(footLines,
				paintTok(m, term.TokenMuted, strings.TrimRight(lbl, " ")),
				"  "+paintTok(m, term.TokenAccent, f.Command),
			)
		}
	}
	if len(footLines) > 0 {
		if len(lines) > 0 && len(lines)+1+len(footLines) <= 12 {
			lines = append(lines, "")
		}
		lines = append(lines, footLines...)
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func renderWelcomeSummary(spec WelcomeSpec, m term.Mode, width int) []string {
	g := term.Glyphs.For(m)
	var markGlyph, markAttr string
	switch spec.State {
	case term.OK, term.Done:
		markGlyph = g.LightOn
		markAttr = term.FG(m.EffectiveTier(), term.TokenOK)
	case term.Unknown:
		markGlyph = g.Unknown
		markAttr = term.FG(m.EffectiveTier(), term.TokenUnknown)
	case term.Waiting, term.Skipped:
		markGlyph = g.Progress
		markAttr = term.FG(m.EffectiveTier(), term.TokenMuted)
	default:
		markGlyph = g.Mark(spec.State)
		markAttr = spec.State.ColorAttr(m)
	}

	var words []welcomeWord
	for _, w := range strings.Fields(spec.Summary) {
		words = append(words, welcomeWord{vis: w, painted: w})
	}
	for i, tgt := range spec.Targets {
		if tgt == "" {
			continue
		}
		bt := paintBoldTok(m, term.TokenTitle, tgt)
		if i < len(spec.Targets)-1 {
			words = append(words, welcomeWord{
				vis:     tgt + ",",
				painted: bt + paintTok(m, term.TokenMuted, ","),
			})
		} else {
			words = append(words, welcomeWord{vis: tgt, painted: bt})
		}
	}
	for _, w := range strings.Fields(spec.TargetSuffix) {
		words = append(words, welcomeWord{
			vis:     w,
			painted: paintTok(m, term.TokenMuted, w),
		})
	}

	effWidth := width
	if effWidth < term.MinWidth {
		effWidth = term.DefaultWidth
	}
	headPaint := term.Paint(markAttr != "", markAttr, markGlyph) + " "
	headCols := term.Measure(markGlyph) + 1
	pad := strings.Repeat(" ", headCols)

	if len(words) == 0 {
		return []string{strings.TrimRight(headPaint, " ")}
	}
	var out []string
	curPaint := headPaint + words[0].painted
	curCols := headCols + term.Measure(words[0].vis)
	for _, w := range words[1:] {
		wn := term.Measure(w.vis)
		if curCols+1+wn > effWidth {
			out = append(out, curPaint)
			curPaint = pad + w.painted
			curCols = headCols + wn
		} else {
			curPaint += " " + w.painted
			curCols += 1 + wn
		}
	}
	return append(out, curPaint)
}

func renderWelcomeRows(cmds []WelcomeCmd, m term.Mode, width int) []string {
	if len(cmds) == 0 {
		return nil
	}
	const indent = "  "
	col := 0
	for _, c := range cmds {
		step, cmd := splitWelcomeStep(c)
		if n := term.Measure(step + cmd); n > col {
			col = n
		}
	}
	fits := true
	for _, c := range cmds {
		if c.Gloss != "" && len(indent)+col+3+term.Measure(c.Gloss) > width {
			fits = false
		}
	}
	out := make([]string, 0, len(cmds))
	for _, c := range cmds {
		step, cmd := splitWelcomeStep(c)
		n := term.Measure(step + cmd)
		var styledLeft string
		if m.Surface == term.Screen {
			styledLeft = indent + paintTok(m, term.TokenMuted, step) + paintWalkTokens(cmd, m)
		} else {
			styledLeft = indent + step + cmd
		}
		if !fits || c.Gloss == "" {
			out = append(out, styledLeft)
			continue
		}
		gloss := c.Gloss
		if m.Surface == term.Screen {
			gloss = paintTok(m, term.TokenMuted, gloss)
		}
		out = append(out, styledLeft+strings.Repeat(" ", col-n+3)+gloss)
	}
	return out
}

// RenderHelpIndex renders a scannable Level-1 help index on Screen and Plain.
func RenderHelpIndex(spec HelpIndexSpec, m term.Mode, width int) string {
	if width <= 0 {
		width = term.DefaultWidth
	}
	raw := formatPlainHelpIndex(spec, width)
	if m.Surface != term.Screen {
		return raw
	}
	return StyleHelpPageWith(raw, spec.Version, m, width, HelpStyleOpts{ToolName: spec.Name})
}

func formatPlainHelpIndex(spec HelpIndexSpec, width int) string {
	var b strings.Builder
	switch {
	case spec.Name != "" && spec.Tagline != "":
		b.WriteString(spec.Name + ": " + spec.Tagline + "\n\n")
	case spec.Name != "":
		b.WriteString(spec.Name + "\n\n")
	}

	if spec.StartTitle != "" || len(spec.StartWalk) > 0 {
		if spec.StartTitle != "" {
			b.WriteString(spec.StartTitle + "\n")
		}
		walkCol := 0
		for _, r := range spec.StartWalk {
			step, cmd := splitWelcomeStep(r)
			if n := term.Measure(step + cmd); n > walkCol {
				walkCol = n
			}
		}
		for _, r := range spec.StartWalk {
			step, cmd := splitWelcomeStep(r)
			left := step + cmd
			if r.Gloss == "" {
				b.WriteString("  " + left + "\n")
				continue
			}
			lead := "  " + left + strings.Repeat(" ", walkCol-term.Measure(left)+2)
			b.WriteString(helpWrapAt(lead, r.Gloss, 2+walkCol+2, width) + "\n")
		}
		b.WriteString("\n")
	}

	col := helpIndexTopicCol(spec.Name, spec.Groups)
	if len(spec.Groups) > 0 {
		gt := spec.GroupsTitle
		if gt == "" {
			gt = "more, by group:"
		} else if !strings.HasSuffix(gt, ":") {
			gt += ":"
		}
		b.WriteString(gt + "\n")
		prefix := "  " + spec.Name + " help "
		if spec.Name == "" {
			prefix = "  help "
		}
		nameW := max(col-len(prefix), 1)
		for _, g := range spec.Groups {
			lead := fmt.Sprintf("%s%-*s", prefix, nameW, g.Name)
			b.WriteString(helpWrapAt(lead, g.Summary, col, width) + "\n")
		}
	}

	if spec.CommandUsage.Command != "" {
		if len(spec.Groups) > 0 {
			b.WriteString("\n")
		}
		cmdText := "  " + spec.CommandUsage.Command
		padW := max(col, term.Measure(cmdText)+2)
		lead := cmdText + strings.Repeat(" ", padW-term.Measure(cmdText))
		if spec.CommandUsage.Gloss == "" {
			b.WriteString(cmdText + "\n")
		} else {
			b.WriteString(helpWrapAt(lead, spec.CommandUsage.Gloss, padW, width) + "\n")
		}
	}
	return b.String()
}

func helpIndexTopicCol(toolName string, groups []HelpGroupSummary) int {
	w := len("flags")
	for _, g := range groups {
		if len(g.Name) > w {
			w = len(g.Name)
		}
	}
	prefix := "  " + toolName + " help "
	if toolName == "" {
		prefix = "  help "
	}
	return len(prefix) + w + 4
}

func helpWrapAt(lead, words string, col, width int) string {
	if words == "" {
		return strings.TrimRight(lead, " ")
	}
	var out []string
	line := lead
	fresh := true
	for _, w := range strings.Fields(words) {
		switch {
		case fresh:
			line += w
			fresh = false
		case term.Measure(line)+1+term.Measure(w) <= width:
			line += " " + w
		default:
			out = append(out, line)
			line = strings.Repeat(" ", col) + w
		}
	}
	return strings.Join(append(out, line), "\n")
}

// StyleHelpPage upgrades a plain help index, group page, flags page, full usage
// page, or single-command stanza for interactive Screen terminals while
// returning text untouched on Plain.
//
// On Screen, stripping ANSI escapes yields the exact NO_COLOR output byte-for-byte.
func StyleHelpPage(text string, version string, m term.Mode, width int) string {
	return StyleHelpPageWith(text, version, m, width, HelpStyleOpts{})
}

// StyleHelpPageWith is StyleHelpPage parameterized by HelpStyleOpts.
func StyleHelpPageWith(text string, version string, m term.Mode, width int, opts HelpStyleOpts) string {
	if m.Surface != term.Screen || text == "" {
		return text
	}
	if width <= 0 {
		width = term.DefaultWidth
	}
	g := term.Glyphs.For(m)
	work := text
	if m.ASCII {
		work = strings.ReplaceAll(work, string(middleDotRune), g.Progress)
	}
	trailingNL := strings.HasSuffix(work, "\n")
	if trailingNL {
		work = strings.TrimSuffix(work, "\n")
	}
	rawLines := strings.Split(work, "\n")
	toolName := opts.ToolName
	if toolName == "" {
		toolName = inferHelpToolName(rawLines)
	}

	var out []string
	section := ""
	inStanza := false
	stanzaVerb := ""
	stanzaDescribed := false
	inExitSentence := false
	topicContCol := 0
	prevTrimmed := ""

	for i, l := range rawLines {
		if l == "" {
			if section == "usage" {
				section = ""
			}
			inStanza = false
			stanzaVerb = ""
			stanzaDescribed = false
			inExitSentence = false
			topicContCol = 0
			prevTrimmed = ""
			out = append(out, "")
			continue
		}

		// Top title banner (<name>: <tagline> followed by blank line).
		if i == 0 && len(rawLines) > 1 && rawLines[1] == "" && l[0] != ' ' &&
			!strings.HasPrefix(l, "usage: ") && strings.Contains(l, ": ") {
			name, tagline, _ := strings.Cut(l, ": ")
			if isSimpleWord(name) {
				out = append(out, renderHelpBanner(name, tagline, version, m, width)...)
				prevTrimmed = l
				continue
			}
		}

		// usage: synopsis block.
		if strings.HasPrefix(l, "usage: ") {
			section = "usage"
			inStanza = false
			topicContCol = 0
			rest := l[len("usage: "):]
			out = append(out, paintTok(m, term.TokenTitle, "usage:")+" "+styleSyntaxTokens(rest, m, toolName))
			prevTrimmed = strings.TrimSpace(l)
			continue
		}
		if section == "usage" && l[0] == ' ' {
			indent, trimmed := splitLeadingSpaces(l)
			if startsUsageSyntax(trimmed, toolName) {
				if left, gap, right, ok := splitColumnGap(trimmed); ok && !startsFlagOrBracket(right) {
					out = append(out, indent+styleSyntaxTokens(left, m, toolName)+gap+paintTok(m, term.TokenMuted, right))
				} else {
					out = append(out, indent+styleSyntaxTokens(trimmed, m, toolName))
				}
			} else {
				out = append(out, indent+paintTok(m, term.TokenMuted, trimmed))
			}
			prevTrimmed = trimmed
			continue
		}

		// Column-0 section headings and trailing pointer lines.
		if l[0] != ' ' {
			inStanza = false
			stanzaVerb = ""
			stanzaDescribed = false
			inExitSentence = false
			topicContCol = 0
			if head, sub, ok := strings.Cut(l, ":"); ok {
				title := strings.TrimSpace(head)
				subtitle := strings.TrimSpace(sub)
				section = strings.ToLower(title)
				out = append(out, helpSectionLines(title, subtitle, m, width)...)
			} else {
				section = ""
				out = append(out, stylePointerLine(l, m, toolName, width)...)
			}
			prevTrimmed = strings.TrimSpace(l)
			continue
		}

		// Topic rows in help index (`  <tool> help <topic>   <summary>`).
		topicPrefix := "  " + toolName + " help "
		if toolName != "" && strings.HasPrefix(l, topicPrefix) {
			restAfter := l[len(topicPrefix):]
			topic, afterTopic := takeWord(restAfter)
			spaces, rhs := splitLeadingSpaces(afterTopic)
			if topic != "" && len(spaces) >= 2 {
				col := len(topicPrefix) + len(topic) + len(spaces)
				topicContCol = col
				styledLead := "  " + paintTok(m, term.TokenAccent, toolName+" help ") + paintBoldTok(m, term.TokenAccent, topic) + spaces
				if term.Measure(l) > width && col+8 <= width {
					wrapped := strings.Split(helpWrapAt(strings.Repeat(" ", col), rhs, col, width), "\n")
					for wi, wl := range wrapped {
						wRhs := strings.TrimLeft(wl, " ")
						if wi == 0 {
							out = append(out, styledLead+styleTopicSummary(wRhs, m))
						} else {
							out = append(out, strings.Repeat(" ", col)+styleTopicSummary(wRhs, m))
						}
					}
				} else {
					out = append(out, styledLead+styleTopicSummary(rhs, m))
				}
				prevTrimmed = strings.TrimSpace(l)
				continue
			}
		}
		if topicContCol > 0 {
			indent, trimmed := splitLeadingSpaces(l)
			if len(indent) == topicContCol && trimmed != "" {
				out = append(out, indent+styleTopicSummary(trimmed, m))
				prevTrimmed = trimmed
				continue
			}
			topicContCol = 0
		}

		// Walk & command-pointer rows (`  <tool> ...   <gloss>` or `    <tool> ...   <gloss>`).
		if toolName != "" && !inStanza && (strings.HasPrefix(l, "  "+toolName+" ") || strings.HasPrefix(l, "    "+toolName+" ")) {
			indent, trimmed := splitLeadingSpaces(l)
			if left, gap, right, ok := splitColumnGap(trimmed); ok {
				col := len(indent) + len(left) + len(gap)
				styledLeft := indent + paintWalkTokens(left, m)
				switch {
				case term.Measure(l) <= width:
					out = append(out, styledLeft+gap+paintTok(m, term.TokenMuted, right))
				case col+12 <= width:
					wrapped := strings.Split(helpWrapAt(strings.Repeat(" ", col), right, col, width), "\n")
					for wi, wl := range wrapped {
						wRhs := strings.TrimLeft(wl, " ")
						if wi == 0 {
							out = append(out, styledLeft+gap+paintTok(m, term.TokenMuted, wRhs))
						} else {
							out = append(out, strings.Repeat(" ", col)+paintTok(m, term.TokenMuted, wRhs))
						}
					}
				default:
					out = append(out, styledLeft)
					for _, wl := range term.Hang(indent+"  ", right, width) {
						wIndent, wBody := splitLeadingSpaces(wl)
						out = append(out, wIndent+paintTok(m, term.TokenMuted, wBody))
					}
				}
				prevTrimmed = trimmed
				continue
			}
		}

		// global: flags and environment variable rows.
		if section == "global" {
			if strings.HasPrefix(l, "  ") && l[2] != ' ' {
				inExitSentence = false
				if left, gap, right, ok := splitAtColOrGap(l[2:], helpInlineDescCol-2); ok {
					out = append(out, "  "+styleGlobalHead(left, m)+gap+styleProseTokens(right, m))
				} else {
					out = append(out, "  "+styleGlobalHead(l[2:], m))
				}
				prevTrimmed = strings.TrimSpace(l)
				continue
			}
		}

		// exit codes: numeric table rows.
		if section == "exit codes" {
			if strings.HasPrefix(l, "  ") && l[2] >= '0' && l[2] <= '9' {
				code, after := takeWord(l[2:])
				spaces, desc := splitLeadingSpaces(after)
				out = append(out, "  "+paintExitCode(code, m, true)+spaces+styleProseTokens(desc, m))
				prevTrimmed = strings.TrimSpace(l)
				continue
			}
		}

		// Stanza head lines (`  <verb> ...`) and bracketed continuations.
		if isHelpStanzaHead(l) && (!inStanza || stanzaDescribed) {
			inStanza = true
			stanzaVerb, _ = takeWord(l[2:])
			stanzaDescribed = false
			inExitSentence = false
			head, desc, inline := splitHelpInlineHead(l)
			if inline {
				stanzaDescribed = true
				out = append(out, styleStanzaHeadLine(head, m, true)+styleProseTokens(desc, m))
			} else {
				out = append(out, styleStanzaHeadLine(l, m, true))
			}
			prevTrimmed = strings.TrimSpace(l)
			continue
		}
		if isHelpStanzaHead(l) && inStanza && !stanzaDescribed {
			head, desc, inline := splitHelpInlineHead(l)
			if inline {
				stanzaDescribed = true
				out = append(out, styleStanzaHeadLine(head, m, true)+styleProseTokens(desc, m))
			} else {
				out = append(out, styleStanzaHeadLine(l, m, true))
			}
			prevTrimmed = strings.TrimSpace(l)
			continue
		}
		if inStanza && !stanzaDescribed && strings.HasPrefix(strings.TrimSpace(l), "[") {
			out = append(out, styleStanzaHeadLine(l, m, false))
			prevTrimmed = strings.TrimSpace(l)
			continue
		}

		if inStanza && strings.HasPrefix(l, "   ") {
			stanzaDescribed = true
		}

		indent, trimmed := splitLeadingSpaces(l)

		// Inline exit-code sentence (`exit 0 ... · 1 ... · 2 ...`).
		if inExitSentence || startsExitSentence(trimmed) {
			sep := g.Progress
			if !m.ASCII {
				sep = string(middleDotRune)
			}
			out = append(out, indent+styleExitSentenceLine(trimmed, sep, m))
			inExitSentence = !endsSentenceWithDot(trimmed)
			prevTrimmed = trimmed
			continue
		}

		// Numbered lifecycle ladder step (`    1  nodectl ...` or `    4  (...)`).
		if stepNum, midSpaces, stepBody, ok := splitNumberedStep(l); ok {
			if strings.HasPrefix(stepBody, "(") {
				out = append(out, indent+paintTok(m, term.TokenMuted, stepNum)+midSpaces+paintTok(m, term.TokenMuted, stepBody))
			} else {
				out = append(out, indent+paintTok(m, term.TokenMuted, stepNum)+midSpaces+paintWalkTokens(stepBody, m))
			}
			prevTrimmed = trimmed
			continue
		}

		// Enrolled-contexts tail appended to `<verb> --help`.
		if strings.HasPrefix(trimmed, "contexts enrolled on this computer: ") {
			out = append(out, indent+styleContextsEnrolledLine(trimmed, m))
			prevTrimmed = trimmed
			continue
		}

		// Standalone indented runnable command example.
		if isStandaloneHelpCommand(trimmed, prevTrimmed, toolName, stanzaVerb, opts.CommandOpenings) {
			out = append(out, indent+paintWalkTokens(trimmed, m))
			prevTrimmed = trimmed
			continue
		}

		out = append(out, indent+styleProseTokens(trimmed, m))
		prevTrimmed = trimmed
	}

	res := strings.Join(out, "\n")
	if trailingNL {
		res += "\n"
	}
	return res
}

func inferHelpToolName(lines []string) string {
	if len(lines) > 1 && lines[1] == "" && lines[0] != "" && lines[0][0] != ' ' {
		if name, _, ok := strings.Cut(lines[0], ": "); ok && isSimpleWord(name) && name != "usage" {
			return name
		}
	}
	for _, l := range lines {
		if strings.HasPrefix(l, "usage: ") {
			if w, _ := takeWord(l[len("usage: "):]); isSimpleWord(w) {
				return w
			}
		}
		if strings.HasPrefix(l, "  ") && len(l) > 2 && l[2] != ' ' {
			fields := strings.Fields(l)
			if len(fields) >= 3 && fields[1] == "help" && isSimpleWord(fields[0]) {
				return fields[0]
			}
		}
		if l != "" && l[0] != ' ' && !strings.Contains(l, ":") {
			fields := strings.Fields(l)
			if len(fields) >= 3 && fields[2] == "--help" && isSimpleWord(fields[0]) {
				return fields[0]
			}
		}
	}
	return ""
}

func renderHelpBanner(name, tagline, version string, m term.Mode, width int) []string {
	leftPlain := name + ": " + tagline
	leftStyled := paintTok(m, term.TokenTitle, name) + paintTok(m, term.TokenMuted, ": "+tagline)
	var headLines []string
	switch {
	case version != "" && term.Measure(leftPlain)+2+term.Measure(version) <= width:
		gap := width - term.Measure(leftPlain) - term.Measure(version)
		headLines = []string{leftStyled + strings.Repeat(" ", gap) + paintTok(m, term.TokenMuted, version)}
	case term.Measure(leftPlain) <= width:
		headLines = []string{leftStyled}
	default:
		if version != "" && term.Measure(name)+3+term.Measure(version) <= width {
			gap := width - term.Measure(name) - 1 - term.Measure(version)
			headLines = append(headLines, paintTok(m, term.TokenTitle, name+":")+strings.Repeat(" ", gap)+paintTok(m, term.TokenMuted, version))
		} else {
			headLines = append(headLines, paintTok(m, term.TokenTitle, name+":"))
		}
		for _, wl := range term.Hang("  ", tagline, width) {
			ind, body := splitLeadingSpaces(wl)
			headLines = append(headLines, ind+paintTok(m, term.TokenMuted, body))
		}
	}
	return append(headLines, Rule(m, width, ""))
}

func helpSectionLines(title, subtitle string, m term.Mode, width int) []string {
	if subtitle == "" {
		return []string{Rule(m, width, title)}
	}
	g := term.Glyphs.For(m)
	tw, sw := term.Measure(title), term.Measure(subtitle)
	const leadCols = 2
	if width >= leadCols+1+tw+1+2+1+sw {
		lead := strings.Repeat(g.Rule, leadCols)
		mid := strings.Repeat(g.Rule, width-leadCols-1-tw-1-1-sw)
		return []string{
			paintTok(m, term.TokenRule, lead) + " " +
				paintTok(m, term.TokenTitle, title) + " " +
				paintTok(m, term.TokenRule, mid) + " " +
				paintTok(m, term.TokenMuted, subtitle),
		}
	}
	out := []string{Rule(m, width, title)}
	for _, wl := range term.Hang("  ", subtitle, width) {
		ind, body := splitLeadingSpaces(wl)
		out = append(out, ind+paintTok(m, term.TokenMuted, body))
	}
	return out
}

func stylePointerLine(line string, m term.Mode, toolName string, width int) []string {
	// Matches e.g. `nodectl <command> --help for one command's full text`.
	idx := strings.Index(line, "--help ")
	if idx >= 0 {
		cmdPart := line[:idx+len("--help")]
		prosePart := line[idx+len("--help"):]
		if term.Measure(line) <= width {
			return []string{paintWalkTokens(cmdPart, m) + paintTok(m, term.TokenMuted, prosePart)}
		}
		out := []string{paintWalkTokens(cmdPart, m)}
		for _, wl := range term.Hang("  ", strings.TrimSpace(prosePart), width) {
			ind, body := splitLeadingSpaces(wl)
			out = append(out, ind+paintTok(m, term.TokenMuted, body))
		}
		return out
	}
	if toolName != "" && strings.HasPrefix(line, toolName+" ") {
		return []string{paintWalkTokens(line, m)}
	}
	return []string{styleProseTokens(line, m)}
}

func styleTopicSummary(s string, m term.Mode) string {
	// Comma-separated verb list vs descriptive prose.
	parts := strings.Split(s, ",")
	if len(parts) >= 2 || strings.HasSuffix(strings.TrimSpace(s), ",") {
		allVerbs := true
		for _, p := range parts {
			t := strings.TrimSpace(p)
			if t == "" {
				continue
			}
			if !isSimpleWord(t) {
				allVerbs = false
				break
			}
		}
		if allVerbs {
			var b strings.Builder
			for i, p := range parts {
				lead, trimmed := splitLeadingSpaces(p)
				b.WriteString(lead)
				b.WriteString(trimmed)
				if i < len(parts)-1 {
					b.WriteString(paintTok(m, term.TokenMuted, ","))
				}
			}
			return b.String()
		}
	}
	return paintTok(m, term.TokenMuted, s)
}

func paintWalkTokens(s string, m term.Mode) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == ' ' {
			j := i
			for j < len(s) && s[j] == ' ' {
				j++
			}
			b.WriteString(s[i:j])
			i = j
			continue
		}
		// Quoted placeholder such as "<paste-line>" or string literal.
		if s[i] == '"' {
			end := strings.IndexByte(s[i+1:], '"')
			if end >= 0 {
				span := s[i : i+end+2]
				if strings.Contains(span, "<") {
					b.WriteString(paintTok(m, term.TokenWarn, span))
				} else {
					b.WriteString(paintTok(m, term.TokenAccent, span))
				}
				i += end + 2
				continue
			}
		}
		if s[i] == '<' {
			if end := strings.IndexByte(s[i:], '>'); end >= 0 {
				b.WriteString(paintTok(m, term.TokenWarn, s[i:i+end+1]))
				i += end + 1
				continue
			}
		}
		if s[i] == '[' {
			if end := matchingBracket(s[i:]); end >= 0 {
				b.WriteString(styleBracketSpan(s[i:i+end+1], m))
				i += end + 1
				continue
			}
		}
		j := i
		for j < len(s) && s[j] != ' ' {
			j++
		}
		tok := s[i:j]
		b.WriteString(paintTok(m, term.TokenAccent, tok))
		i = j
	}
	return b.String()
}

func styleSyntaxTokens(s string, m term.Mode, toolName string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch {
		case s[i] == ' ':
			j := i
			for j < len(s) && s[j] == ' ' {
				j++
			}
			b.WriteString(s[i:j])
			i = j
		case s[i] == '[':
			if end := matchingBracket(s[i:]); end >= 0 {
				b.WriteString(styleBracketSpan(s[i:i+end+1], m))
				i += end + 1
				continue
			}
			b.WriteString(paintTok(m, term.TokenMuted, "["))
			i++
		case s[i] == '<':
			if end := strings.IndexByte(s[i:], '>'); end >= 0 {
				b.WriteString(paintTok(m, term.TokenWarn, s[i:i+end+1]))
				i += end + 1
				continue
			}
			b.WriteString(paintTok(m, term.TokenMuted, "<"))
			i++
		default:
			j := i
			for j < len(s) && s[j] != ' ' && s[j] != '[' && s[j] != '<' {
				j++
			}
			tok := s[i:j]
			switch {
			case toolName != "" && tok == toolName:
				b.WriteString(paintBoldTok(m, term.TokenAccent, tok))
			case strings.HasPrefix(tok, "-"):
				b.WriteString(paintTok(m, term.TokenInfo, tok))
			default:
				b.WriteString(paintTok(m, term.TokenMuted, tok))
			}
			i = j
		}
	}
	return b.String()
}

func styleBracketSpan(span string, m term.Mode) string {
	var b strings.Builder
	for i := 0; i < len(span); {
		ch := span[i]
		switch {
		case ch == '[' || ch == ']' || ch == '|':
			b.WriteString(paintTok(m, term.TokenMuted, span[i:i+1]))
			i++
		case ch == ' ':
			j := i
			for j < len(span) && span[j] == ' ' {
				j++
			}
			b.WriteString(span[i:j])
			i = j
		case ch == '<':
			if end := strings.IndexByte(span[i:], '>'); end >= 0 {
				b.WriteString(paintTok(m, term.TokenMuted, span[i:i+end+1]))
				i += end + 1
				continue
			}
			b.WriteString(paintTok(m, term.TokenMuted, "<"))
			i++
		default:
			j := i
			for j < len(span) && span[j] != ' ' && span[j] != '[' && span[j] != ']' && span[j] != '|' && span[j] != '<' {
				j++
			}
			tok := span[i:j]
			if strings.HasPrefix(tok, "-") {
				if flagPart, valPart, ok := strings.Cut(tok, "="); ok {
					b.WriteString(paintTok(m, term.TokenInfo, flagPart) + paintTok(m, term.TokenMuted, "="+valPart))
				} else {
					b.WriteString(paintTok(m, term.TokenInfo, tok))
				}
			} else {
				b.WriteString(paintTok(m, term.TokenMuted, tok))
			}
			i = j
		}
	}
	return b.String()
}

func styleGlobalHead(head string, m term.Mode) string {
	first, rest := takeWord(head)
	if first == "" {
		return head
	}
	var styledFirst string
	switch {
	case strings.HasPrefix(first, "-") || strings.HasPrefix(first, "$"):
		styledFirst = paintBoldTok(m, term.TokenInfo, first)
	default:
		styledFirst = paintBoldTok(m, term.TokenAccent, first)
	}
	if rest == "" {
		return styledFirst
	}
	spaces, after := splitLeadingSpaces(rest)
	if after == "" {
		return styledFirst + spaces
	}
	return styledFirst + spaces + paintTok(m, term.TokenMuted, after)
}

func styleStanzaHeadLine(head string, m term.Mode, hasVerb bool) string {
	indent, rest := splitLeadingSpaces(head)
	if rest == "" {
		return head
	}
	var b strings.Builder
	b.WriteString(indent)
	pos := 0
	if hasVerb {
		verb, after := takeWord(rest)
		b.WriteString(paintBoldTok(m, term.TokenAccent, verb))
		rest = after
		// Highlight an immediate sub-verb (such as `seat enroll`, `power down`).
		sp, nextRest := splitLeadingSpaces(rest)
		if sub, afterSub := takeWord(nextRest); sub != "" && isSimpleWord(sub) {
			b.WriteString(sp)
			b.WriteString(paintBoldTok(m, term.TokenAccent, sub))
			rest = afterSub
		}
	}
	for pos < len(rest) {
		switch {
		case rest[pos] == ' ':
			j := pos
			for j < len(rest) && rest[j] == ' ' {
				j++
			}
			b.WriteString(rest[pos:j])
			pos = j
		case rest[pos] == '[':
			if end := matchingBracket(rest[pos:]); end >= 0 {
				b.WriteString(styleBracketSpan(rest[pos:pos+end+1], m))
				pos += end + 1
				continue
			}
			b.WriteString(paintTok(m, term.TokenMuted, "["))
			pos++
		case rest[pos] == '<':
			if end := strings.IndexByte(rest[pos:], '>'); end >= 0 {
				b.WriteString(paintTok(m, term.TokenMuted, rest[pos:pos+end+1]))
				pos += end + 1
				continue
			}
			b.WriteString(paintTok(m, term.TokenMuted, "<"))
			pos++
		case rest[pos] == '"':
			if end := strings.IndexByte(rest[pos+1:], '"'); end >= 0 {
				b.WriteString(paintTok(m, term.TokenMuted, rest[pos:pos+end+2]))
				pos += end + 2
				continue
			}
			b.WriteString(paintTok(m, term.TokenMuted, `"`))
			pos++
		default:
			j := pos
			for j < len(rest) && rest[j] != ' ' && rest[j] != '[' && rest[j] != '<' && rest[j] != '"' {
				j++
			}
			tok := rest[pos:j]
			if strings.HasPrefix(tok, "-") {
				b.WriteString(paintTok(m, term.TokenInfo, tok))
			} else {
				b.WriteString(paintTok(m, term.TokenMuted, tok))
			}
			pos = j
		}
	}
	return b.String()
}

func styleProseTokens(s string, m term.Mode) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		// Inline backticked command or identifier.
		if s[i] == '`' {
			if end := strings.IndexByte(s[i+1:], '`'); end >= 0 {
				b.WriteString(paintTok(m, term.TokenAccent, s[i:i+end+2]))
				i += end + 2
				continue
			}
		}
		// Angle-bracketed placeholder (<id>, <name>, <command>) when well-formed.
		if s[i] == '<' {
			if end := strings.IndexByte(s[i:], '>'); end > 1 && isPlaceholderInner(s[i+1:i+end]) {
				b.WriteString(paintTok(m, term.TokenMuted, s[i:i+end+1]))
				i += end + 1
				continue
			}
		}
		// Inline CLI flag (--context, -h) or $ENV_VAR at a word boundary.
		if (s[i] == '-' || s[i] == '$') && (i == 0 || s[i-1] == ' ' || s[i-1] == '(' || s[i-1] == '[') {
			tok, trail, n := takeProseFlagOrEnv(s[i:])
			if tok != "" {
				b.WriteString(paintTok(m, term.TokenInfo, tok))
				b.WriteString(trail)
				i += n
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func takeProseFlagOrEnv(s string) (tok, trail string, consumed int) {
	if strings.HasPrefix(s, "$") {
		j := 1
		for j < len(s) && ((s[j] >= 'A' && s[j] <= 'Z') || (s[j] >= '0' && s[j] <= '9') || s[j] == '_') {
			j++
		}
		if j >= 3 {
			return s[:j], "", j
		}
		return "", "", 0
	}
	if strings.HasPrefix(s, "--") {
		j := 2
		for j < len(s) && ((s[j] >= 'a' && s[j] <= 'z') || (s[j] >= '0' && s[j] <= '9') || s[j] == '-') {
			j++
		}
		if j > 2 && s[j-1] != '-' {
			return s[:j], "", j
		}
		return "", "", 0
	}
	if len(s) >= 2 && s[0] == '-' && ((s[1] >= 'a' && s[1] <= 'z') || (s[1] >= 'A' && s[1] <= 'Z')) {
		if len(s) == 2 || !isAlphaNumByte(s[2]) {
			return s[:2], "", 2
		}
	}
	return "", "", 0
}

func styleContextsEnrolledLine(s string, m term.Mode) string {
	const prefix = "contexts enrolled on this computer: "
	rest := s[len(prefix):]
	namesPart := rest
	parenPart := ""
	if idx := strings.Index(rest, " ("); idx >= 0 {
		namesPart = rest[:idx]
		parenPart = rest[idx:]
	}
	var b strings.Builder
	b.WriteString(paintTok(m, term.TokenMuted, prefix))
	parts := strings.Split(namesPart, ", ")
	for i, p := range parts {
		if i > 0 {
			b.WriteString(paintTok(m, term.TokenMuted, ", "))
		}
		if base, more, ok := strings.Cut(p, " and "); ok {
			b.WriteString(paintBoldTok(m, term.TokenTitle, base))
			b.WriteString(paintTok(m, term.TokenMuted, " and "+more))
		} else {
			b.WriteString(paintBoldTok(m, term.TokenTitle, p))
		}
	}
	if parenPart != "" {
		b.WriteString(styleProseTokens(parenPart, m))
	}
	return b.String()
}

func startsExitSentence(trimmed string) bool {
	if !strings.HasPrefix(trimmed, "exit ") {
		return false
	}
	rest := strings.TrimSpace(trimmed[len("exit "):])
	return rest != "" && rest[0] >= '0' && rest[0] <= '9'
}

func endsSentenceWithDot(trimmed string) bool {
	s := strings.TrimRight(trimmed, " ")
	return strings.HasSuffix(s, ".")
}

func paintExitCode(code string, m term.Mode, bold bool) string {
	paint := paintTok
	if bold {
		paint = paintBoldTok
	}
	switch code {
	case "0":
		return paint(m, term.TokenOK, code)
	case "1":
		return paint(m, term.TokenBroken, code)
	case "2":
		return paint(m, term.TokenWarn, code)
	case "3":
		return paint(m, term.TokenUnknown, code)
	default:
		return paint(m, term.TokenMuted, code)
	}
}

func styleExitSentenceLine(s, sep string, m term.Mode) string {
	var b strings.Builder
	i := 0
	expectCode := false
	if strings.HasPrefix(s, "exit ") {
		b.WriteString(paintTok(m, term.TokenMuted, "exit"))
		b.WriteString(" ")
		i = len("exit ")
		expectCode = true
	}
	for i < len(s) {
		if sep != "" && strings.HasPrefix(s[i:], sep) && (i == 0 || s[i-1] == ' ') &&
			(i+len(sep) == len(s) || s[i+len(sep)] == ' ') {
			b.WriteString(paintTok(m, term.TokenMuted, sep))
			i += len(sep)
			expectCode = true
			continue
		}
		if s[i] == ' ' {
			j := i
			for j < len(s) && s[j] == ' ' {
				j++
			}
			b.WriteString(s[i:j])
			i = j
			continue
		}
		j := i
		for j < len(s) && s[j] != ' ' {
			j++
		}
		tok := s[i:j]
		if expectCode && isDigitsOnly(tok) {
			b.WriteString(paintExitCode(tok, m, true))
			expectCode = false
		} else {
			expectCode = false
			b.WriteString(paintTok(m, term.TokenMuted, tok))
		}
		i = j
	}
	return b.String()
}

func isStandaloneHelpCommand(trimmed, prevTrimmed, toolName, stanzaVerb string, extraOpenings []string) bool {
	if trimmed == "" || len(strings.Fields(trimmed)) > 14 {
		return false
	}
	unquoted := stripDoubleQuotes(trimmed)
	for _, mark := range []string{". ", ", ", "; ", ": ", "? ", "! "} {
		if strings.Contains(unquoted, mark) {
			return false
		}
	}
	for _, end := range []string{".", ",", ":", ";", "?", "!"} {
		if strings.HasSuffix(strings.TrimRight(unquoted, " "), end) {
			return false
		}
	}
	for _, op := range append([]string{"sudo ", "ssh "}, extraOpenings...) {
		if op != "" && strings.HasPrefix(trimmed, op) {
			return true
		}
	}
	afterColon := strings.HasSuffix(prevTrimmed, ":")
	if toolName != "" && strings.HasPrefix(trimmed, toolName+" ") && afterColon {
		return true
	}
	// Example following a blank line after a colon-terminated lead (e.g. `owns:\n\n        nodectl reboot`).
	if toolName != "" && strings.HasPrefix(trimmed, toolName+" ") && prevTrimmed == "" && len(strings.Fields(trimmed)) <= 8 {
		return true
	}
	if stanzaVerb != "" && strings.HasPrefix(trimmed, stanzaVerb+" ") && afterColon {
		return true
	}
	return false
}

func splitNumberedStep(line string) (num, midSpaces, body string, ok bool) {
	indent, trimmed := splitLeadingSpaces(line)
	if len(indent) < 2 || trimmed == "" || trimmed[0] < '0' || trimmed[0] > '9' {
		return "", "", "", false
	}
	j := 0
	for j < len(trimmed) && trimmed[j] >= '0' && trimmed[j] <= '9' {
		j++
	}
	if j == 0 || j >= len(trimmed) {
		return "", "", "", false
	}
	sp, rest := splitLeadingSpaces(trimmed[j:])
	if len(sp) < 2 || rest == "" {
		return "", "", "", false
	}
	return trimmed[:j], sp, rest, true
}

func isHelpStanzaHead(l string) bool {
	return len(l) > 2 && l[0] == ' ' && l[1] == ' ' && l[2] >= 'a' && l[2] <= 'z'
}

func splitHelpInlineHead(l string) (head, desc string, ok bool) {
	if len(l) <= helpInlineDescCol || l[helpInlineDescCol-1] != ' ' {
		return l, "", false
	}
	if c := l[helpInlineDescCol]; c == ' ' || c == '[' || c == '<' || c == '-' || c == '(' {
		return l, "", false
	}
	return l[:helpInlineDescCol], l[helpInlineDescCol:], true
}

func splitAtColOrGap(s string, col int) (left, gap, right string, ok bool) {
	if len(s) > col && s[col-1] == ' ' && s[col] != ' ' {
		trimmedLeft := strings.TrimRight(s[:col], " ")
		return trimmedLeft, s[len(trimmedLeft):col], s[col:], true
	}
	return splitColumnGap(s)
}

func splitColumnGap(s string) (left, gap, right string, ok bool) {
	inQuotes := false
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '"' {
			inQuotes = !inQuotes
		}
		if !inQuotes && s[i] == ' ' && s[i+1] == ' ' {
			j := i
			for j < len(s) && s[j] == ' ' {
				j++
			}
			if j < len(s) {
				return s[:i], s[i:j], s[j:], true
			}
			return "", "", "", false
		}
	}
	return "", "", "", false
}

func splitLeadingSpaces(s string) (spaces, rest string) {
	i := 0
	for i < len(s) && s[i] == ' ' {
		i++
	}
	return s[:i], s[i:]
}

func takeWord(s string) (word, rest string) {
	i := 0
	for i < len(s) && s[i] != ' ' {
		i++
	}
	return s[:i], s[i:]
}

func matchingBracket(s string) int {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func startsUsageSyntax(trimmed, toolName string) bool {
	if trimmed == "" {
		return false
	}
	if startsFlagOrBracket(trimmed) {
		return true
	}
	return toolName != "" && strings.HasPrefix(trimmed, toolName+" ")
}

func startsFlagOrBracket(s string) bool {
	return len(s) > 0 && (s[0] == '[' || s[0] == '<' || s[0] == '-')
}

func isSimpleWord(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 && (r < 'a' || r > 'z') {
			return false
		}
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-') {
			return false
		}
	}
	return true
}

func isPlaceholderInner(s string) bool {
	if s == "" || len(s) > 32 {
		return false
	}
	for _, r := range s {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == ':' || r == '/') {
			return false
		}
	}
	return true
}

func isDigitsOnly(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isAlphaNumByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func stripDoubleQuotes(s string) string {
	var b strings.Builder
	inQ := false
	for i := 0; i < len(s); i++ {
		if s[i] == '"' {
			inQ = !inQ
			continue
		}
		if !inQ {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
