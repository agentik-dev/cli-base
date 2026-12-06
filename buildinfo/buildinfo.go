// Package buildinfo holds a binary's link-stamped version, commit, and build
// timestamp alongside the Go toolchain release that compiled it.
//
// Stamp values at build time with -ldflags:
//
//	-X github.com/agentik-dev/cli-base/buildinfo.Version=0.1.0
//	-X github.com/agentik-dev/cli-base/buildinfo.Commit=a1b2c3d4e5f6
//	-X github.com/agentik-dev/cli-base/buildinfo.Built=2026-12-06T00:00:00Z
package buildinfo

import (
	"fmt"
	"runtime"
)

var (
	// Version is the semantic version stamped by the build, or "dev" when built
	// with a plain go build.
	Version = "dev"

	// Commit is the short git commit SHA stamped by the build, or "unknown".
	Commit = "unknown"

	// Built is the UTC RFC 3339 build timestamp stamped by the build, or "unknown".
	Built = "unknown"
)

// Go returns the Go toolchain version that compiled this binary.
func Go() string { return runtime.Version() }

// Summary formats the canonical single-line version banner:
// `<toolName> <Version> (<Commit>, <Go>)`.
func Summary(toolName string) string {
	return fmt.Sprintf("%s %s (%s, %s)", toolName, Version, Commit, Go())
}

// Document is the structured `--json` payload for a tool's `version` verb.
type Document struct {
	Schema  string `json:"schema"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Commit  string `json:"commit"`
	Built   string `json:"built"`
	Go      string `json:"go"`
}

// Current returns the populated version Document for toolName. When schema is
// empty, it defaults to `<toolName>-version/v1`.
func Current(toolName, schema string) Document {
	if schema == "" {
		schema = toolName + "-version/v1"
	}
	return Document{
		Schema:  schema,
		Name:    toolName,
		Version: Version,
		Commit:  Commit,
		Built:   Built,
		Go:      Go(),
	}
}
