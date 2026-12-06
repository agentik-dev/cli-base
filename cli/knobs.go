package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Knob declares a single configuration input following the precedence contract:
// explicit flag > environment variable > documented default.
type Knob struct {
	Flag    string // Flag name without leading "--", e.g. "config"
	Env     string // Environment variable name, e.g. "NODECTL_CONFIG"
	Default string // Documented default ("~/" expanded when !IsName)
	What    string // Noun phrase used in refusals, e.g. "config file"
	Tool    string // CLI binary name used in refusals, e.g. "nodectl"
	IsName  bool   // True when value is an identifier rather than a filesystem path
}

// Setting is a resolved Knob carrying both its effective Value and Source
// ("--" + Flag, Env, or "default").
type Setting struct {
	Knob
	Value  string
	Source string
}

// KnobRefusal is a structured refusal error that unwraps to the underlying OS error.
type KnobRefusal struct {
	Text string
	Err  error
}

func (r *KnobRefusal) Error() string { return r.Text }
func (r *KnobRefusal) Unwrap() error { return r.Err }

// Resolve resolves k using os.Getenv.
func (k Knob) Resolve(flagVal string, flagSet bool) Setting {
	return k.ResolveEnv(flagVal, flagSet, os.Getenv)
}

// ResolveEnv resolves k using the supplied getenv function (or nil for empty env).
func (k Knob) ResolveEnv(flagVal string, flagSet bool, getenv func(string) string) Setting {
	expand := func(v string) string {
		if k.IsName {
			return v
		}
		return expandHome(v, getenv)
	}
	if flagSet {
		return Setting{Knob: k, Value: expand(flagVal), Source: "--" + k.Flag}
	}
	if k.Env != "" && getenv != nil {
		if v := getenv(k.Env); v != "" {
			return Setting{Knob: k, Value: expand(v), Source: k.Env}
		}
	}
	return Setting{Knob: k, Value: expand(k.Default), Source: "default"}
}

// ResolveList resolves a repeatable flag > colon-separated env var > defaults
// using os.Getenv.
func ResolveList(flagVals []string, envName string, defaults []string) ([]string, string) {
	return ResolveListEnv(flagVals, envName, defaults, os.Getenv)
}

// ResolveListEnv resolves a repeatable flag > colon-separated env var > defaults
// using getenv.
func ResolveListEnv(flagVals []string, envName string, defaults []string, getenv func(string) string) ([]string, string) {
	if len(flagVals) > 0 {
		out := make([]string, len(flagVals))
		for i, v := range flagVals {
			out[i] = expandHome(v, getenv)
		}
		return out, "flag"
	}
	if envName != "" && getenv != nil {
		if raw := getenv(envName); raw != "" {
			var out []string
			for _, p := range strings.Split(raw, ":") {
				if p != "" {
					out = append(out, expandHome(p, getenv))
				}
			}
			if len(out) > 0 {
				return out, envName
			}
		}
	}
	out := make([]string, len(defaults))
	for i, v := range defaults {
		out[i] = expandHome(v, getenv)
	}
	return out, "default"
}

func expandHome(p string, getenv func(string) string) string {
	if !strings.HasPrefix(p, "~/") && p != "~" {
		return p
	}
	home := ""
	if getenv != nil {
		home = getenv("HOME")
	}
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil || home == "" {
			return p
		}
	}
	if p == "~" {
		return home
	}
	return filepath.Join(home, p[2:])
}

// Origin formats how s was chosen for human-readable refusals.
func (s Setting) Origin() string {
	if s.Source == "default" {
		return fmt.Sprintf("default; set --%s or %s to override", s.Flag, s.Env)
	}
	return "from " + s.Source
}

func (s Setting) refusalPrefix(verb string) string {
	if s.Tool != "" && verb != "" {
		return s.Tool + " " + verb + ": "
	}
	if s.Tool != "" {
		return s.Tool + ": "
	}
	if verb != "" {
		return verb + ": "
	}
	return ""
}

// RequireDir verifies that s.Value exists and is a directory, returning a
// recovery-naming *KnobRefusal on failure.
func (s Setting) RequireDir(verb string) error {
	what := s.What
	if what == "" {
		what = "directory"
	}
	if s.Value == "" {
		return &KnobRefusal{
			Text: fmt.Sprintf("%s%s is empty (%s)", s.refusalPrefix(verb), what, s.Origin()),
		}
	}
	info, err := os.Stat(s.Value)
	if err != nil {
		return &KnobRefusal{
			Text: fmt.Sprintf("%scannot read %s %s (%s): %v", s.refusalPrefix(verb), what, s.Value, s.Origin(), err),
			Err:  err,
		}
	}
	if !info.IsDir() {
		return &KnobRefusal{
			Text: fmt.Sprintf("%s%s %s is not a directory (%s)", s.refusalPrefix(verb), what, s.Value, s.Origin()),
		}
	}
	return nil
}

// RequireFile verifies that s.Value exists and is a regular file (not a
// directory), returning a recovery-naming *KnobRefusal on failure.
func (s Setting) RequireFile(verb string) error {
	what := s.What
	if what == "" {
		what = "file"
	}
	if s.Value == "" {
		return &KnobRefusal{
			Text: fmt.Sprintf("%s%s is empty (%s)", s.refusalPrefix(verb), what, s.Origin()),
		}
	}
	info, err := os.Stat(s.Value)
	if err != nil {
		return &KnobRefusal{
			Text: fmt.Sprintf("%scannot read %s %s (%s): %v", s.refusalPrefix(verb), what, s.Value, s.Origin(), err),
			Err:  err,
		}
	}
	if info.IsDir() {
		return &KnobRefusal{
			Text: fmt.Sprintf("%s%s %s is a directory, expected a file (%s)", s.refusalPrefix(verb), what, s.Value, s.Origin()),
		}
	}
	return nil
}
