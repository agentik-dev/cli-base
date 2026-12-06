package buildinfo

import (
	"runtime"
	"strings"
	"testing"
)

func TestSummaryAndCurrent(t *testing.T) {
	got := Summary("nodectl")
	want := "nodectl dev (unknown, " + runtime.Version() + ")"
	if got != want {
		t.Fatalf("Summary() = %q, want %q", got, want)
	}
	doc := Current("nodectl", "")
	if doc.Schema != "nodectl-version/v1" || doc.Name != "nodectl" || doc.Version != "dev" || !strings.HasPrefix(doc.Go, "go") {
		t.Fatalf("Current() = %+v", doc)
	}
	custom := Current("nodectl", "custom/v2")
	if custom.Schema != "custom/v2" {
		t.Fatalf("custom schema = %q, want custom/v2", custom.Schema)
	}
}
