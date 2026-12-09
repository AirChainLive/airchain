package inspect

import (
	"strings"
	"testing"
)

func TestWrap_LongParagraphWraps(t *testing.T) {
	in := strings.Repeat("word ", 40)
	got := wrap(in, 30)
	for _, line := range strings.Split(got, "\n") {
		if len(line) > 35 { // small slop for the last word push
			t.Fatalf("expected no line longer than ~30 chars, got %q", line)
		}
	}
	if !strings.Contains(got, "\n") {
		t.Fatal("expected at least one wrap")
	}
}

func TestWrap_ShortParagraphPassesThrough(t *testing.T) {
	in := "short"
	got := wrap(in, 30)
	if got != in {
		t.Fatalf("expected pass-through %q, got %q", in, got)
	}
}

func TestWrap_PreservesParagraphBreaks(t *testing.T) {
	in := "para one\n\npara two"
	got := wrap(in, 30)
	if !strings.Contains(got, "\n\n") {
		t.Fatalf("expected blank-line separator preserved, got %q", got)
	}
}

func TestWrap_ZeroWidthIsNoOp(t *testing.T) {
	in := "anything goes"
	got := wrap(in, 0)
	if got != in {
		t.Fatalf("expected no-op, got %q", got)
	}
}

func TestOrDash(t *testing.T) {
	if got := orDash(""); got != "-" {
		t.Errorf("orDash empty → %q, want -", got)
	}
	if got := orDash("x"); got != "x" {
		t.Errorf("orDash non-empty → %q", got)
	}
}

func TestSummarizeIntegrations_StripsXKeysAndSorts(t *testing.T) {
	in := map[string]any{
		"nmos":       struct{}{},
		"mxl":        struct{}{},
		"x-acme-foo": struct{}{},
		"x-internal": struct{}{},
	}
	got := summarizeIntegrations(in)
	if got != "mxl, nmos" {
		t.Fatalf("unexpected: %q", got)
	}
}

func TestSummarizeIntegrations_NoneWhenAllVendor(t *testing.T) {
	got := summarizeIntegrations(map[string]any{"x-foo": struct{}{}})
	if got != "(none)" {
		t.Fatalf("unexpected: %q", got)
	}
}
