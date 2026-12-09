package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// resolveMXLDomain is the pure-logic core of `airchain preview` —
// flag overrides env overrides dotfile overrides platform default.
// Test it in isolation so we don't need a real MXL domain on disk.
func TestResolveMXLDomain_FlagWins(t *testing.T) {
	t.Setenv("MXL_DOMAIN", "/should-not-win")
	if got := resolveMXLDomain("/explicit/flag"); got != "/explicit/flag" {
		t.Fatalf("flag should win; got %q", got)
	}
}

func TestResolveMXLDomain_EnvWins(t *testing.T) {
	t.Setenv("MXL_DOMAIN", "/from/env")
	if got := resolveMXLDomain(""); got != "/from/env" {
		t.Fatalf("env should win when no flag; got %q", got)
	}
}

func TestResolveMXLDomain_DotfileWins(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("MXL_DOMAIN", "")
	if err := os.MkdirAll(filepath.Join(dir, ".airchain"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".airchain", "mxl-domain"),
		[]byte("/from/dotfile\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := resolveMXLDomain(""); got != "/from/dotfile" {
		t.Fatalf("dotfile should win when no flag/env; got %q", got)
	}
}

func TestResolveMXLDomain_DefaultFallback(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("MXL_DOMAIN", "")
	// No dotfile written. Result depends on whether /dev/shm exists
	// (Linux) vs not (macOS) — both are valid; we just check it
	// resolves to one of them.
	got := resolveMXLDomain("")
	if got != "/dev/shm/mxl" && got != "/tmp/mxl" {
		t.Fatalf("default should be /dev/shm/mxl or /tmp/mxl; got %q", got)
	}
}

// TestPreviewCmd_RejectsNoArgsWithoutList ensures the cobra Args
// validator catches misuse before any side effects.
func TestPreviewCmd_RejectsNoArgsWithoutList(t *testing.T) {
	c := newPreviewCmd()
	c.SetArgs([]string{})
	c.SetOut(&bytes.Buffer{})
	c.SetErr(&bytes.Buffer{})
	err := c.Execute()
	if err == nil {
		t.Fatal("expected error when no args and no --list")
	}
	if !strings.Contains(err.Error(), "requires exactly 1 argument") {
		t.Fatalf("expected friendly arg error; got %v", err)
	}
}

func TestPreviewCmd_RejectsListWithPositional(t *testing.T) {
	c := newPreviewCmd()
	c.SetArgs([]string{"--list", "some-flow-id"})
	c.SetOut(&bytes.Buffer{})
	c.SetErr(&bytes.Buffer{})
	err := c.Execute()
	if err == nil {
		t.Fatal("expected error when --list combined with positional")
	}
	if !strings.Contains(err.Error(), "takes no positional arguments") {
		t.Fatalf("expected --list exclusivity error; got %v", err)
	}
}

// requireBinary should produce a hint pointing at the dmf-mxl/mxl
// install docs when the binary is absent. We test with a clearly-
// fake binary name that won't exist on any PATH.
func TestRequireBinary_MissingPointsAtDocs(t *testing.T) {
	err := requireBinary("airchain-preview-test-not-a-real-binary-xyz123")
	if err == nil {
		t.Fatal("expected error for missing binary")
	}
	if !strings.Contains(err.Error(), installDocsURL) {
		t.Fatalf("error should reference install docs URL %q; got %v",
			installDocsURL, err)
	}
}
