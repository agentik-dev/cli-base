package live

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/agentik-dev/cli-base/render"
	"github.com/agentik-dev/cli-base/term"
)

func TestLiveSyncFramingStaleFreezeAndUnknownStillness(t *testing.T) {
	var buf bytes.Buffer
	m := term.Mode{Surface: term.Screen, Redraw: true, Color: true, Tier: term.ColorTrue}
	lv := NewLive(&buf, m, func() int { return 80 }, true)

	f := render.Frame{
		Title:  "Reconciling cluster",
		Status: "running",
		Step:   render.Clock{Done: 1, Total: 3},
		Timer:  "4s",
		Rows: []render.Row{
			{State: term.OK, Cells: []string{"tls", "verified", "1s"}, Closed: true},
			{State: term.Transition, Cells: []string{"migrate", "applying schema", "3s"}, Live: true, Clock: render.Clock{Done: 2, Total: 5, Unit: "tables"}},
			{State: term.Unknown, Cells: []string{"audit", "ignored", "0s"}, Live: true},
		},
	}
	if err := lv.Draw(f); err != nil {
		t.Fatal(err)
	}
	raw := buf.String()
	if strings.Count(raw, SyncBegin) != 1 || strings.Count(raw, SyncEnd) != 1 {
		t.Fatalf("expected balanced DEC 2026 sync framing, got %q", raw)
	}
	if !strings.Contains(raw, HideCursor) {
		t.Fatalf("expected HideCursor on first live draw")
	}
	vis := term.Visible(raw)
	if !strings.Contains(vis, "? audit") || !strings.Contains(vis, "unknown") {
		t.Fatalf("Unknown row must render still '? ... unknown', got:\n%s", vis)
	}

	// Stale read freezes active row spinner into static progress mark (·).
	f.Stale = true
	lines := lv.Lines(f)
	if !strings.HasPrefix(term.Visible(lines[2]), "· migrate") {
		t.Fatalf("stale active row should freeze to static progress mark, got %q", term.Visible(lines[2]))
	}

	buf.Reset()
	if err := lv.Close(f); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), ShowCursor) {
		t.Fatalf("expected ShowCursor on Close")
	}
}

func TestByteProgressBoundedAndUnbounded(t *testing.T) {
	m := term.Mode{Surface: term.Screen, Redraw: true, ASCII: true}
	unbounded := ByteProgress(1_500_000, 0, 3*time.Second, m, 80)
	if strings.Contains(unbounded, "#") || strings.Contains(unbounded, "left") {
		t.Fatalf("unbounded ByteProgress drew bar or ETA: %q", unbounded)
	}
	bounded := ByteProgress(5_000_000, 10_000_000, 5*time.Second, m, 80)
	if !strings.Contains(bounded, "#") || !strings.Contains(bounded, "5.0 MB of 10.0 MB") || !strings.Contains(bounded, "5s left") {
		t.Fatalf("bounded ByteProgress unexpected: %q", bounded)
	}
}

func TestEventJSONCustomKeysAndWriterParity(t *testing.T) {
	at := time.Date(2026, 10, 20, 11, 31, 5, 0, time.UTC)
	var js bytes.Buffer
	err := WriteJSONWith(&js, Event{
		T:             at,
		Seq:           3,
		Instance:      "wf-1",
		Step:          "pair",
		State:         "refused",
		Line:          "refused",
		DurationMS:    MS(1250),
		Code:          "seat_replaced",
		RPCCode:       -32010,
		Method:        "Node.Facts",
		MessageRaw:    "m",
		RecoveryRaw:   "r",
		TargetVersion: "0.4.0",
		Answers:       map[string]string{"route": "2"},
		TargetLines:   []string{"one"},
	}, JSONOpts{TargetVersionKey: "peer_version", TargetLinesKey: "peer_lines"})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"t":"2026-10-20T11:31:05.000Z","seq":3,"instance":"wf-1","step":"pair","state":"refused","line":"refused",` +
		`"duration_ms":1250,"fields":{"answers":{"route":"2"},"peer_lines":["one"]},"code":"seat_replaced","rpc_code":-32010,` +
		`"method":"Node.Facts","message_raw":"m","recovery_raw":"r","peer_version":"0.4.0"}` + "\n"
	if js.String() != want {
		t.Fatalf("WriteJSONWith =\n%s\nwant\n%s", js.String(), want)
	}

	var screenBuf, plainBuf bytes.Buffer
	sw := NewWriterWith(&screenBuf, Mode{Surface: Screen, Redraw: true, Voice: BLUF}, func() int { return 80 }, WriterOpts{ClosePrefix: "nodectl bluf"})
	pw := NewWriter(&plainBuf, Mode{Surface: Plain, Voice: BLUF}, func() int { return 80 })
	sw.Footer("push  2s")
	pw.Footer("push  2s")
	ev := Event{T: at, Instance: "wf-1", Step: "push", State: "done", Line: "pushed 9.9 MB in 5s"}
	if err := sw.Log(ev); err != nil {
		t.Fatal(err)
	}
	if err := pw.Log(ev); err != nil {
		t.Fatal(err)
	}
	_ = sw.Close("cluster ready.")
	_ = pw.Close("cluster ready.")
	if plainBuf.String() != "pushed 9.9 MB in 5s\n" {
		t.Fatalf("Plain writer = %q", plainBuf.String())
	}
	if !strings.Contains(screenBuf.String(), "nodectl bluf") || !strings.Contains(screenBuf.String(), "cluster ready.") {
		t.Fatalf("Screen writer close missing prefix/paragraph: %q", screenBuf.String())
	}
}
