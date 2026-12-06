package prompt

import (
	"strconv"
	"unicode/utf8"

	"github.com/agentik-dev/cli-base/term"
)

// KeyKind classifies a decoded keypress for Selector.
type KeyKind int

// Key kinds recognized by ReadKey and Selector.
const (
	KeyNone  KeyKind = iota
	KeyRune          // printable character in Key.Rune
	KeyUp            // up arrow
	KeyDown          // down arrow
	KeyEnter         // Enter (CR or LF)
	KeyBack          // Backspace or Delete
	KeyLeave         // Esc alone or Ctrl-C (0x03)
)

// KeyCtrlC aliases KeyLeave for callers checking interrupt/cancel keys.
const KeyCtrlC = KeyLeave

// Key is one decoded key event.
type Key struct {
	Kind KeyKind
	Rune rune
}

// ReadKey decodes the key starting at first; next supplies subsequent bytes
// within the escape timeout (returning ok == false on timeout/EOF).
func ReadKey(first byte, next func() (byte, bool)) Key {
	switch {
	case first == '\r' || first == '\n':
		return Key{Kind: KeyEnter}
	case first == 0x7f || first == 0x08:
		return Key{Kind: KeyBack}
	case first == 0x03:
		return Key{Kind: KeyLeave}
	case first == 0x1b:
		b, ok := next()
		if !ok {
			return Key{Kind: KeyLeave}
		}
		if b != '[' && b != 'O' {
			return Key{}
		}
		for {
			c, ok := next()
			switch {
			case !ok:
				return Key{}
			case c == 'A':
				return Key{Kind: KeyUp}
			case c == 'B':
				return Key{Kind: KeyDown}
			case c >= 0x40 && c <= 0x7e:
				return Key{}
			}
		}
	case first < 0x20:
		return Key{}
	case first < utf8.RuneSelf:
		return Key{Kind: KeyRune, Rune: rune(first)}
	}
	n := 0
	switch {
	case first&0xe0 == 0xc0:
		n = 2
	case first&0xf0 == 0xe0:
		n = 3
	case first&0xf8 == 0xf0:
		n = 4
	default:
		return Key{}
	}
	buf := []byte{first}
	for len(buf) < n {
		c, ok := next()
		if !ok {
			return Key{}
		}
		buf = append(buf, c)
	}
	r, _ := utf8.DecodeRune(buf)
	if r == utf8.RuneError {
		return Key{}
	}
	return Key{Kind: KeyRune, Rune: r}
}

// Selector drives interactive arrow/number/free-text selection over a Menu
// without touching terminal state directly.
type Selector struct {
	menu Menu
	at   int
	text []rune
}

// NewSelector constructs a Selector positioned on m.Default (clamped to valid
// options).
func NewSelector(m Menu) *Selector {
	s := &Selector{menu: m, at: m.Default}
	s.clamp()
	return s
}

func (s *Selector) clamp() {
	switch {
	case len(s.menu.Options) == 0:
		s.at = -1
	case s.at < 0:
		s.at = 0
	case s.at >= len(s.menu.Options):
		s.at = len(s.menu.Options) - 1
	}
}

// Menu returns the Menu currently held by s.
func (s *Selector) Menu() Menu { return s.menu }

// Reset updates the Menu while preserving the highlighted option by Value (or
// Text when Value is empty) and keeping any typed text.
func (s *Selector) Reset(m Menu) {
	was := s.at
	if was >= 0 && was < len(s.menu.Options) {
		o := s.menu.Options[was]
		for i, n := range m.Options {
			if o.Value != "" && n.Value == o.Value || o.Value == "" && n.Text == o.Text {
				was = i
				break
			}
		}
	}
	s.menu, s.at = m, was
	s.clamp()
}

func (s *Selector) typed() bool { return s.menu.Free != "" }

// Key feeds one key into s, returning the chosen answer string (1-based option
// index or free-text value) when done, or leave == true on Esc/Ctrl-C.
func (s *Selector) Key(k Key) (answer string, done, leave bool) {
	move := func(by int) {
		if len(s.text) > 0 {
			s.text = nil
			return
		}
		if s.at >= 0 {
			s.at = max(0, min(len(s.menu.Options)-1, s.at+by))
		}
	}
	switch k.Kind {
	case KeyLeave:
		return "", false, true
	case KeyUp:
		move(-1)
	case KeyDown:
		move(1)
	case KeyEnter:
		switch {
		case len(s.text) > 0:
			return string(s.text), true, false
		case s.at >= 0:
			return strconv.Itoa(s.at + 1), true, false
		}
	case KeyBack:
		if len(s.text) > 0 {
			s.text = s.text[:len(s.text)-1]
		}
	case KeyRune:
		switch {
		case s.typed():
			s.text = append(s.text, k.Rune)
		case k.Rune == 'k':
			move(-1)
		case k.Rune == 'j':
			move(1)
		case k.Rune >= '1' && k.Rune <= '9' && int(k.Rune-'0') <= len(s.menu.Options):
			return string(k.Rune), true, false
		}
	}
	return "", false, false
}

// Lines renders the selector's current screen lines at width.
func (s *Selector) Lines(g term.GlyphSet, width int) []string {
	m := s.menu
	m.Default = s.at
	if len(s.text) == 0 {
		return m.Lines(g, width)
	}
	m.Default, m.Note = -1, ""
	return append(m.Lines(g, width), "  "+g.Cursor+" "+string(s.text))
}
