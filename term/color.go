package term

import (
	"strconv"
	"strings"
)

// Token identifies a semantic color role in the palette.
type Token int

const (
	TokenAccent  Token = iota // active spinner, transition, cursor
	TokenOK                   // done, ok, healthy
	TokenWarn                 // attention, drift, held, past budget
	TokenBroken               // broken, failed, refused, unhealthy
	TokenUnknown              // unread or unknown state (distinct violet/magenta)
	TokenInfo                 // waiting, secondary info
	TokenMuted                // dim metadata, headers, elapsed
	TokenRule                 // subtle horizontal dividers and tree connectors
	TokenTitle                // bold titles and section labels
)

// Palette maps each semantic Token to its ANSI SGR prefix at one ColorTier.
// Under ColorNone every field is empty.
type Palette struct {
	Accent, OK, Warn, Broken, Unknown, Info, Muted, Rule, Title string
}

// RGB formats a 24-bit foreground SGR sequence ("\033[38;2;R;G;Bm").
func RGB(r, g, b uint8) string {
	var buf [20]byte
	out := append(buf[:0], "\033[38;2;"...)
	out = strconv.AppendUint(out, uint64(r), 10)
	out = append(out, ';')
	out = strconv.AppendUint(out, uint64(g), 10)
	out = append(out, ';')
	out = strconv.AppendUint(out, uint64(b), 10)
	out = append(out, 'm')
	return string(out)
}

// ANSI256 formats a 256-color foreground SGR sequence ("\033[38;5;Nm").
func ANSI256(code uint8) string {
	var buf [12]byte
	out := append(buf[:0], "\033[38;5;"...)
	out = strconv.AppendUint(out, uint64(code), 10)
	out = append(out, 'm')
	return string(out)
}

var (
	palette16 = Palette{
		Accent:  Cyan,
		OK:      Green,
		Warn:    Yellow,
		Broken:  Red,
		Unknown: Magenta,
		Info:    Cyan,
		Muted:   Dim,
		Rule:    Dim,
		Title:   Bold,
	}
	palette256 = Palette{
		Accent:  ANSI256(81),
		OK:      ANSI256(78),
		Warn:    ANSI256(214),
		Broken:  ANSI256(203),
		Unknown: ANSI256(177),
		Info:    ANSI256(117),
		Muted:   ANSI256(245),
		Rule:    ANSI256(240),
		Title:   Bold + ANSI256(255),
	}
	paletteTrue = Palette{
		Accent:  RGB(56, 189, 248),
		OK:      RGB(52, 211, 153),
		Warn:    RGB(251, 191, 36),
		Broken:  RGB(248, 113, 113),
		Unknown: RGB(192, 132, 252),
		Info:    RGB(125, 211, 252),
		Muted:   RGB(148, 163, 184),
		Rule:    RGB(71, 85, 105),
		Title:   Bold + RGB(241, 245, 249),
	}
)

// Palette returns the semantic SGR set for tier t.
func (t ColorTier) Palette() Palette {
	switch t {
	case Color16:
		return palette16
	case Color256:
		return palette256
	case ColorTrue:
		return paletteTrue
	default:
		return Palette{}
	}
}

// PaletteFor returns the semantic palette for m's effective color tier.
func PaletteFor(m Mode) Palette {
	return m.EffectiveTier().Palette()
}

// FG returns the foreground SGR sequence for tok at tier, or "" at ColorNone.
func FG(tier ColorTier, tok Token) string {
	p := tier.Palette()
	switch tok {
	case TokenAccent:
		return p.Accent
	case TokenOK:
		return p.OK
	case TokenWarn:
		return p.Warn
	case TokenBroken:
		return p.Broken
	case TokenUnknown:
		return p.Unknown
	case TokenInfo:
		return p.Info
	case TokenMuted:
		return p.Muted
	case TokenRule:
		return p.Rule
	case TokenTitle:
		return p.Title
	default:
		return ""
	}
}

// BoldFG returns the bold foreground SGR sequence for tok at tier, or "" at
// ColorNone, avoiding duplicate Bold escapes when FG already includes Bold.
func BoldFG(tier ColorTier, tok Token) string {
	fg := FG(tier, tok)
	if fg == "" {
		return ""
	}
	if strings.Contains(fg, Bold) {
		return fg
	}
	return fg + Bold
}

// PaintToken wraps s in tok's SGR for m and Reset. Under ColorNone or when s
// is empty, s is returned untouched with zero escape bytes.
func PaintToken(m Mode, tok Token, s string) string {
	if s == "" {
		return ""
	}
	attr := FG(m.EffectiveTier(), tok)
	if attr == "" {
		return s
	}
	return attr + s + Reset
}

// ColorAttr returns s's tiered color SGR for m, or "" when color is off.
// Under Color16 it matches s.Attr() byte-for-byte.
func (s State) ColorAttr(m Mode) string {
	tier := m.EffectiveTier()
	if tier == ColorNone {
		return ""
	}
	p := tier.Palette()
	switch s {
	case OK, Done:
		return p.OK
	case Unknown:
		return p.Unknown
	case Warn, Drift, Held:
		return p.Warn
	case Broken, Refused, Failed:
		return p.Broken
	case Waiting:
		return p.Info
	case Transition:
		return p.Accent
	case Skipped:
		return p.Muted
	default:
		return p.Warn
	}
}
