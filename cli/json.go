package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/signal"
	"syscall"
)

// DocumentJSON marshals v as indented JSON with HTML escaping disabled so shell
// metacharacters (`<path>`, `&`, `>`) stay copy-runnable.
func DocumentJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// EmitJSON writes doc as JSON to w and returns code (preserving non-zero fault
// or unknown exit codes, or returning ExitFail on encoding/write error).
func EmitJSON(w io.Writer, doc any, code int) int {
	b, err := DocumentJSON(doc)
	if err != nil {
		return ExitFail
	}
	if _, err := w.Write(b); err != nil {
		return ExitFail
	}
	return code
}

// SignalContext returns a context canceled on SIGINT or SIGTERM.
func SignalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}
