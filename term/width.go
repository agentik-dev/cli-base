package term

import (
	"os"
	"strconv"
)

const (
	// EraseLine returns to column 0 and erases the entire line.
	EraseLine = "\r\033[2K"
	// EraseDown returns to column 0 and erases from the cursor row down.
	EraseDown = "\r\033[J"
	// DefaultWidth is the fallback terminal width when none can be read.
	DefaultWidth = 80
	// MinWidth is the minimum trusted terminal width; smaller readings use DefaultWidth.
	MinWidth = 40
)

// Up formats the CSI cursor-up escape for n rows.
func Up(n int) string { return "\033[" + strconv.Itoa(n) + "A" }

// Width resolves the active display width: COLUMNS override (>= MinWidth), else
// columns() (>= MinWidth), else DefaultWidth.
func Width(columnsEnv string, columns func() int) int {
	if n, err := strconv.Atoi(columnsEnv); err == nil && n >= MinWidth {
		return n
	}
	if columns != nil {
		if n := columns(); n >= MinWidth {
			return n
		}
	}
	return DefaultWidth
}

// Terminal abstracts terminal geometry, character-device detection, and
// environment lookup so callers and tests can substitute deterministic fakes.
type Terminal interface {
	Columns() int
	IsTerminal() Ends
	Getenv(key string) string
}

// System returns the real OS terminal backed by TIOCGWINSZ on stdout, character
// device checks on stdout/stdin, and the caller-provided getenv function.
func System(getenv func(string) string) Terminal { return system{getenv: getenv} }

type system struct{ getenv func(string) string }

func (system) Columns() int { return TerminalColumns() }

func (system) IsTerminal() Ends {
	return Ends{Stdout: charDevice(os.Stdout), Stdin: charDevice(os.Stdin)}
}

func (s system) Getenv(key string) string {
	if s.getenv == nil {
		return ""
	}
	return s.getenv(key)
}

func charDevice(f *os.File) bool {
	if f == nil {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// TermWidth resolves the display width for t via the standard width ladder.
func TermWidth(t Terminal) int {
	if t == nil {
		return DefaultWidth
	}
	return Width(t.Getenv("COLUMNS"), t.Columns)
}
