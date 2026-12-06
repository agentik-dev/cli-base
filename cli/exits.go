package cli

// Standard exit codes shared across portfolio CLIs.
const (
	ExitOK      = 0 // Conformant / success
	ExitFail    = 1 // Confirmed fault or failed action
	ExitUsage   = 2 // Usage, flag, or precondition refusal
	ExitUnknown = 3 // Unverified / unreachable state (unknown is never 0)
)

// Exits holds the exit code table for an App.
type Exits struct {
	OK      int
	Fail    int
	Usage   int
	Unknown int
}

// DefaultExits is the canonical four-code exit table (0, 1, 2, 3).
var DefaultExits = Exits{
	OK:      ExitOK,
	Fail:    ExitFail,
	Usage:   ExitUsage,
	Unknown: ExitUnknown,
}

func (e Exits) normalized() Exits {
	out := e
	if out.Fail == 0 {
		out.Fail = ExitFail
	}
	if out.Usage == 0 {
		out.Usage = ExitUsage
	}
	if out.Unknown == 0 {
		out.Unknown = ExitUnknown
	}
	return out
}

// Grade maps confirmed failure and unknown booleans to an exit code. Confirmed
// failure outranks unknown; unknown is never OK.
func (e Exits) Grade(fail, unknown bool) int {
	n := e.normalized()
	switch {
	case fail:
		return n.Fail
	case unknown:
		return n.Unknown
	default:
		return n.OK
	}
}

// Grade maps confirmed failure and unknown booleans using DefaultExits.
func Grade(fail, unknown bool) int {
	return DefaultExits.Grade(fail, unknown)
}
