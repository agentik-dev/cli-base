//go:build !darwin && !linux

package term

// TerminalColumns returns 0 ("no answer") on platforms without TIOCGWINSZ,
// causing Width to fall back cleanly to COLUMNS or DefaultWidth.
func TerminalColumns() int { return 0 }
