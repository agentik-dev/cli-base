package live

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/agentik-dev/cli-base/prompt"
	"github.com/agentik-dev/cli-base/render"
	"github.com/agentik-dev/cli-base/term"
)

// Flags are a flow run's switches, including optional Voice selection.
type Flags struct {
	JSON       bool
	Plain      bool
	Accessible bool
	NoInput    bool
	Color      bool
	ASCII      bool
	Voice      string
}

// Ends aliases term.Ends.
type Ends = term.Ends

// Surface aliases term.Surface.
type Surface = term.Surface

// Surfaces re-exported from term.
const (
	Screen = term.Screen
	Plain  = term.Plain
	JSON   = term.JSON
)

// ColorTier aliases term.ColorTier.
type ColorTier = term.ColorTier

// Color tiers re-exported from term.
const (
	ColorNone = term.ColorNone
	Color16   = term.Color16
	Color256  = term.Color256
	ColorTrue = term.ColorTrue
)

// Voice selects the human prose register for a run.
type Voice string

// Known voices, with BLUF as the default.
const (
	BLUF      Voice = "bluf"
	ELI5      Voice = "eli5"
	Technical Voice = "technical"
)

// Voices lists the three standard voices in refusal order.
var Voices = []Voice{BLUF, ELI5, Technical}

// ChooseVoice resolves flag, else CLI_VOICE, else BLUF.
func ChooseVoice(flag string, getenv func(string) string) (Voice, error) {
	return ChooseVoiceWith(flag, "CLI_VOICE", getenv)
}

// ChooseVoiceWith resolves flag, else envVar, else BLUF, refusing unknown values.
func ChooseVoiceWith(flag, envVar string, getenv func(string) string) (Voice, error) {
	if envVar == "" {
		envVar = "CLI_VOICE"
	}
	from, v := "--voice", flag
	if v == "" && getenv != nil {
		from, v = envVar, getenv(envVar)
	}
	if v == "" {
		return BLUF, nil
	}
	for _, known := range Voices {
		if Voice(v) == known {
			return known, nil
		}
	}
	return "", NoVoice(from, v)
}

// NoVoice formats the refusal for an unknown voice value.
func NoVoice(from, v string) error {
	return fmt.Errorf("refused: %s %q names no voice; give one of bluf, eli5 or technical", from, v)
}

// Mode holds a flow run's resolved surface, redraw, prompt, color tier, and voice.
type Mode struct {
	Surface Surface
	Redraw  bool
	Prompt  bool
	Color   bool
	Tier    ColorTier
	ASCII   bool
	Voice   Voice
}

// TermMode returns the term.Mode projection of m.
func (m Mode) TermMode() term.Mode {
	return term.Mode{
		Surface: m.Surface,
		Redraw:  m.Redraw,
		Prompt:  m.Prompt,
		Color:   m.Color,
		Tier:    m.Tier,
		ASCII:   m.ASCII,
	}
}

// RenderMode aliases TermMode for callers migrating from render.Mode.
func (m Mode) RenderMode() term.Mode { return m.TermMode() }

// ChooseOpts customizes environment variable names for ChooseWith.
type ChooseOpts struct {
	AccessibleEnv string
	VoiceEnv      string
}

// Choose resolves a flow Mode using CLI_ACCESSIBLE and CLI_VOICE.
func Choose(f Flags, ends Ends, getenv func(string) string) (Mode, error) {
	return ChooseWith(f, ends, getenv, ChooseOpts{})
}

// ChooseWith resolves a flow Mode using custom environment variable names.
func ChooseWith(f Flags, ends Ends, getenv func(string) string, opts ChooseOpts) (Mode, error) {
	tm, err := term.ChooseWith(
		term.Flags{
			JSON:       f.JSON,
			Plain:      f.Plain,
			Accessible: f.Accessible,
			NoInput:    f.NoInput,
			Color:      f.Color,
			ASCII:      f.ASCII,
		},
		ends,
		getenv,
		term.ChooseOpts{AccessibleEnv: opts.AccessibleEnv},
	)
	if err != nil {
		return Mode{}, err
	}
	v, err := ChooseVoiceWith(f.Voice, opts.VoiceEnv, getenv)
	if err != nil {
		return Mode{}, err
	}
	return Mode{
		Surface: tm.Surface,
		Redraw:  tm.Redraw,
		Prompt:  tm.Prompt,
		Color:   tm.Color,
		Tier:    tm.Tier,
		ASCII:   tm.ASCII,
		Voice:   v,
	}, nil
}

// Outcome classifies how a multi-step flow run ended.
type Outcome int

// Flow outcomes.
const (
	Done Outcome = iota
	AtWait
	Listed
	Refused
	Held
	Interrupted
)

// Standard flow exit codes.
const (
	ExitDone        = 0
	ExitRefused     = 2
	ExitHeld        = 3
	ExitInterrupted = 130
)

// Code returns the exit code for o.
func (o Outcome) Code() int {
	switch o {
	case Done, AtWait, Listed:
		return ExitDone
	case Held:
		return ExitHeld
	case Interrupted:
		return ExitInterrupted
	}
	return ExitRefused
}

// Event is one immutable log entry emitted across Screen, Plain, and JSON.
type Event struct {
	T             time.Time
	Seq           int
	Instance      string
	Step          string
	State         string
	StepState     string
	Line          string
	Fields        map[string]string
	ExtraFields   map[string]any
	DurationMS    *int64
	Code          string
	RPCCode       int
	Method        string
	MessageRaw    string
	RecoveryRaw   string
	TargetVersion string
	Answers       map[string]string
	TargetLines   []string
	Choice        *prompt.Choice
	Holds         any
}

// MS returns a pointer to n for Event.DurationMS (preserving 0).
func MS(n int64) *int64 { return &n }

// TimeLayout formats Event.T as UTC RFC 3339 with milliseconds.
const TimeLayout = "2006-01-02T15:04:05.000Z07:00"

// JSONOpts customizes domain-specific JSON field names in WriteJSONWith.
type JSONOpts struct {
	TargetVersionKey string // defaults to "target_version"
	TargetLinesKey   string // defaults to "target_lines"
}

type eventWire struct {
	T             string         `json:"t"`
	Seq           int            `json:"seq,omitempty"`
	Instance      string         `json:"instance"`
	Step          string         `json:"step"`
	State         string         `json:"state"`
	StepState     string         `json:"step_state,omitempty"`
	Line          string         `json:"line"`
	DurationMS    *int64         `json:"duration_ms,omitempty"`
	Fields        map[string]any `json:"fields"`
	Code          string         `json:"code,omitempty"`
	RPCCode       int            `json:"rpc_code,omitempty"`
	Method        string         `json:"method,omitempty"`
	MessageRaw    string         `json:"message_raw,omitempty"`
	RecoveryRaw   string         `json:"recovery_raw,omitempty"`
	TargetVersion string         `json:"target_version,omitempty"`
}

// WritePlain writes e.Line followed by a newline.
func WritePlain(w io.Writer, e Event) error {
	_, err := io.WriteString(w, e.Line+"\n")
	return err
}

// WriteJSON encodes e as one NDJSON line with HTML escaping disabled.
func WriteJSON(w io.Writer, e Event) error {
	return WriteJSONWith(w, e, JSONOpts{})
}

// WriteJSONWith encodes e as one NDJSON line using opts for domain key names.
func WriteJSONWith(w io.Writer, e Event, opts JSONOpts) error {
	fields := map[string]any{}
	for k, v := range e.Fields {
		fields[k] = v
	}
	for k, v := range e.ExtraFields {
		fields[k] = v
	}
	if e.Answers != nil {
		fields["answers"] = e.Answers
	}
	if e.TargetLines != nil {
		k := opts.TargetLinesKey
		if k == "" {
			k = "target_lines"
		}
		fields[k] = e.TargetLines
	}
	if e.Choice != nil {
		fields["choice"] = e.Choice
	}
	if e.Holds != nil {
		fields["holds"] = e.Holds
	}

	wire := eventWire{
		T:           e.T.UTC().Format(TimeLayout),
		Seq:         e.Seq,
		Instance:    e.Instance,
		Step:        e.Step,
		State:       e.State,
		StepState:   e.StepState,
		Line:        e.Line,
		DurationMS:  e.DurationMS,
		Fields:      fields,
		Code:        e.Code,
		RPCCode:     e.RPCCode,
		Method:      e.Method,
		MessageRaw:  e.MessageRaw,
		RecoveryRaw: e.RecoveryRaw,
	}

	customVerKey := opts.TargetVersionKey != "" && opts.TargetVersionKey != "target_version"
	if !customVerKey {
		wire.TargetVersion = e.TargetVersion
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		return enc.Encode(wire)
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(wire); err != nil {
		return err
	}
	if e.TargetVersion == "" {
		_, err := w.Write(buf.Bytes())
		return err
	}
	var kv bytes.Buffer
	kvEnc := json.NewEncoder(&kv)
	kvEnc.SetEscapeHTML(false)
	_ = kvEnc.Encode(opts.TargetVersionKey)
	keyJSON := strings.TrimSuffix(kv.String(), "\n")
	kv.Reset()
	_ = kvEnc.Encode(e.TargetVersion)
	valJSON := strings.TrimSuffix(kv.String(), "\n")

	line := strings.TrimSuffix(buf.String(), "}\n")
	_, err := io.WriteString(w, line+","+keyJSON+":"+valJSON+"}\n")
	return err
}

// Bytes formats n in decimal byte units (`999 B`, `1.5 kB`, `9.9 MB`, `1.2 GB`).
func Bytes(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d B", n)
	case n < 1000*1000:
		return fmt.Sprintf("%.1f kB", float64(n)/1e3)
	case n < 1000*1000*1000:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/1e9)
}

// Rate formats bytes per second over d (`2.0 MB/s`), or "" when d <= 0.
func Rate(n int64, d time.Duration) string {
	if d <= 0 {
		return ""
	}
	return Bytes(int64(float64(n)/d.Seconds())) + "/s"
}

// WriterOpts customizes Writer behavior for a consumer CLI.
type WriterOpts struct {
	// ClosePrefix, when non-empty, prints as a header line above Close's
	// closing paragraph on Screen.
	ClosePrefix string
	// CommandOpenings lists consumer command prefixes kept whole in footers.
	CommandOpenings []string
	// JSONOpts customizes NDJSON event keys when Surface == JSON.
	JSONOpts JSONOpts
}

// Writer manages append-only log lines above an in-place redrawing footer.
type Writer struct {
	out    io.Writer
	m      Mode
	width  func() int
	opts   WriterOpts
	footer []string
	region *Live
}

// NewWriter constructs a flow Writer for m.
func NewWriter(out io.Writer, m Mode, width func() int) *Writer {
	return NewWriterWith(out, m, width, WriterOpts{})
}

// NewWriterWith constructs a flow Writer with consumer WriterOpts.
func NewWriterWith(out io.Writer, m Mode, width func() int, opts WriterOpts) *Writer {
	if width == nil {
		width = func() int { return term.DefaultWidth }
	}
	w := &Writer{out: out, m: m, width: width, opts: opts}
	w.region = NewLive(out, term.Mode{
		Surface: term.Screen,
		Redraw:  w.redraws(),
		Color:   w.m.Color,
		Tier:    w.m.Tier,
		ASCII:   w.m.ASCII,
	}, w.at, w.redraws())
	return w
}

// Mode returns the flow Mode this Writer was constructed with.
func (w *Writer) Mode() Mode { return w.m }

// Spin returns the underlying Live region's monotonic frame counter.
func (w *Writer) Spin() int { return w.region.Spin }

// Region returns the underlying Live region driving terminal footer redraws.
func (w *Writer) Region() *Live { return w.region }

func (w *Writer) at() int {
	if n := w.width(); n >= term.MinWidth {
		return n
	}
	return term.DefaultWidth
}

func (w *Writer) redraws() bool { return w.m.Surface == Screen && w.m.Redraw }

// Log records one immutable event line above any active footer.
func (w *Writer) Log(e Event) error {
	switch {
	case w.m.Surface == JSON:
		return WriteJSONWith(w.out, e, w.opts.JSONOpts)
	case !w.redraws():
		return WritePlain(w.out, e)
	}
	return w.region.Draw(render.Frame{Log: strings.Split(e.Line, "\n"), Foot: w.fit()})
}

// Footer updates and redraws the ephemeral footer lines on redrawing screens.
func (w *Writer) Footer(lines ...string) {
	w.footer = append([]string(nil), lines...)
	if !w.redraws() {
		return
	}
	_ = w.region.Draw(render.Frame{Foot: w.fit()})
}

// Ask displays question in the footer and shows the cursor for user input.
func (w *Writer) Ask(question string) {
	w.Footer(question)
	if w.redraws() {
		_, _ = io.WriteString(w.out, ShowCursor)
	}
}

// Typed hides the cursor after Ask, optionally erasing an echoed input line,
// and clears the footer.
func (w *Writer) Typed(echoed bool) {
	if !w.redraws() {
		return
	}
	s := HideCursor
	if echoed {
		s += term.Up(1) + term.EraseLine
	}
	_, _ = io.WriteString(w.out, s)
	w.Footer()
}

// Close clears the footer and, on Screen, writes any closing paragraph below
// the log (preceded by ClosePrefix when configured).
func (w *Writer) Close(paragraph ...string) error {
	var text []string
	if w.m.Surface == Screen && len(paragraph) > 0 {
		joined := strings.Join(paragraph, "\n")
		if w.opts.ClosePrefix != "" {
			joined = w.opts.ClosePrefix + "\n" + joined
		}
		text = strings.Split(joined, "\n")
	}
	w.footer = nil
	if w.redraws() {
		if len(text) > 0 {
			return w.region.Close(render.Frame{Log: text})
		}
		return w.region.Clear()
	}
	if len(text) == 0 {
		return nil
	}
	_, err := io.WriteString(w.out, strings.Join(text, "\n")+"\n")
	return err
}

func (w *Writer) fit() []string {
	width := w.at()
	wopts := term.WrapOpts{CommandOpenings: w.opts.CommandOpenings}
	out := make([]string, 0, len(w.footer))
	for _, l := range w.footer {
		if term.Measure(l) > width && !term.OpensCommandWith(l, wopts) {
			head, tail := term.CutAt(l, width-1)
			l = head + term.Ellipsis + tail
		}
		out = append(out, l)
	}
	return out
}

// ShowCursor restores cursor visibility on redrawing screens.
func (w *Writer) ShowCursor() {
	if w.redraws() {
		_, _ = io.WriteString(w.out, ShowCursor)
	}
}
