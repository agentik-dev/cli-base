package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// ErrNoTerminal indicates that a write confirmation was requested without an
// interactive terminal.
var ErrNoTerminal = errors.New("interactive terminal required for confirmation")

// StdinIsTerminal reports whether os.Stdin is a character device; tests may
// override it.
var StdinIsTerminal = func() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// OpenTTY opens the controlling terminal (`/dev/tty`) for out-of-band
// interactive confirmation even when stdin/stdout are piped; tests may override it.
var OpenTTY = func() (*os.File, error) {
	return os.OpenFile("/dev/tty", os.O_RDWR, 0)
}

// NoTTYRefusal returns a clear refusal explaining that destructive writes
// require typing target at a terminal and intentionally offer no -y/--yes bypass.
func NoTTYRefusal(verb, target string) string {
	head := verb
	if head == "" {
		head = "write"
	}
	return fmt.Sprintf(
		"refused: %s requires interactive confirmation on a terminal (type %q to proceed; there is no -y or --yes bypass)",
		head, target,
	)
}

// NoTerminalRefusal aliases NoTTYRefusal.
func NoTerminalRefusal(verb, target string) string {
	return NoTTYRefusal(verb, target)
}

// ConfirmWrite prompts on w and reads a line from os.Stdin, requiring
// StdinIsTerminal() to be true and the typed line to match target.
func ConfirmWrite(w io.Writer, target string) error {
	return ConfirmWriteFrom(os.Stdin, w, StdinIsTerminal(), target)
}

// ConfirmWriteFrom prompts on w and reads a line from r, requiring isTTY and
// an exact match with target.
func ConfirmWriteFrom(r io.Reader, w io.Writer, isTTY bool, target string) error {
	if target == "" {
		return errors.New("confirmation target must not be empty")
	}
	if !isTTY {
		return ErrNoTerminal
	}
	if w != nil {
		if _, err := fmt.Fprintf(w, "Type %s to confirm: ", target); err != nil {
			return err
		}
	}
	sc := bufio.NewScanner(r)
	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			return err
		}
		return fmt.Errorf("confirmation aborted before %q was entered", target)
	}
	got := strings.TrimSpace(sc.Text())
	if got != target {
		return fmt.Errorf("confirmation did not match %q (got %q); nothing changed", target, got)
	}
	return nil
}

// ConfirmWriteTTY opens `/dev/tty` via OpenTTY, prompts there, and verifies
// that the operator typed target.
func ConfirmWriteTTY(target string) error {
	tty, err := OpenTTY()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNoTerminal, err)
	}
	defer tty.Close()
	return ConfirmWriteFrom(tty, tty, true, target)
}
