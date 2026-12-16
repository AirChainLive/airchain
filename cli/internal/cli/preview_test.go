package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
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

// What gst-launch-1.0 -q prints on stderr when the user closes the
// preview window, taken from runs on Ubuntu 24.04: with xvimagesink,
// and with glimagesink, where mxlsrc reports the stopped stream too.
var windowClosedStderr = map[string]string{
	"xvimagesink": `ERROR: from element /GstPipeline:pipeline0/GstAutoVideoSink:autovideosink0/GstXvImageSink:autovideosink0-actual-sink-xvimage: Output window was closed
Additional debug info:
../sys/xvimage/xvimagesink.c(586): gst_xv_image_sink_handle_xevents (): /GstPipeline:pipeline0/GstAutoVideoSink:autovideosink0/GstXvImageSink:autovideosink0-actual-sink-xvimage
`,
	"glimagesink": `ERROR: from element /GstPipeline:pipeline0/GstAutoVideoSink:autovideosink0/GstGLImageSinkBin:autovideosink0-actual-sink-glimage/GstGLImageSink:sink: Quit requested
Additional debug info:
../ext/gl/gstglimagesink.c(1909): gst_glimage_sink_show_frame (): /GstPipeline:pipeline0/GstAutoVideoSink:autovideosink0/GstGLImageSinkBin:autovideosink0-actual-sink-glimage/GstGLImageSink:sink
ERROR: from element /GstPipeline:pipeline0/GstRsMxlSrc:rsmxlsrc0: Internal data stream error.
Additional debug info:
../libs/gst/base/gstbasesrc.c(3177): gst_base_src_loop (): /GstPipeline:pipeline0/GstRsMxlSrc:rsmxlsrc0:
streaming stopped, reason error (-5)
`,
}

// fakeGstLaunch puts a gst-launch-1.0 on PATH that prints stderr and
// exits with code. PATH holds nothing else, so no real GStreamer tool
// takes part in the test.
func fakeGstLaunch(t *testing.T, stderr string, code int) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for gst-launch-1.0 is a shell script")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "stderr.txt")
	if err := os.WriteFile(out, []byte(stderr), 0o644); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\nwhile IFS= read -r line; do echo \"$line\" >&2; done < '" + out + "'\nexit " + string(rune('0'+code)) + "\n"
	if err := os.WriteFile(filepath.Join(dir, gstLaunchBin), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

// Closing the preview window is a normal way to end a preview:
// gst-launch-1.0 exits 1 and reports an error, the CLI returns nil and
// prints neither.
func TestRunPreviewWindow_ClosedWindowIsANormalEnd(t *testing.T) {
	for sink, report := range windowClosedStderr {
		t.Run(sink, func(t *testing.T) {
			fakeGstLaunch(t, report, 1)
			var stderr bytes.Buffer
			if err := runPreviewWindow(context.Background(), &stderr, "/dev/shm/mxl", "flow-id", false); err != nil {
				t.Fatalf("a closed window should end the preview without an error; got %v", err)
			}
			for _, unwanted := range []string{"ERROR", "Additional debug info", "imagesink.c", "streaming stopped", "exited"} {
				if strings.Contains(stderr.String(), unwanted) {
					t.Errorf("stderr should not hold %q; got:\n%s", unwanted, stderr.String())
				}
			}
			if !strings.Contains(stderr.String(), "close the window or press Ctrl-C") {
				t.Errorf("stderr should say how to end the preview; got:\n%s", stderr.String())
			}
		})
	}
}

// Any other failure of gst-launch-1.0 stays a failure, and its own
// words reach the user.
func TestRunPreviewWindow_OtherFailureIsReported(t *testing.T) {
	const failure = "WARNING: erroneous pipeline: no element \"mxlsrc\"\n"
	fakeGstLaunch(t, failure, 1)
	var stderr bytes.Buffer
	err := runPreviewWindow(context.Background(), &stderr, "/dev/shm/mxl", "flow-id", false)
	var exit *ExitError
	if !errors.As(err, &exit) || exit.Code != 1 {
		t.Fatalf("expected exit code 1; got %v", err)
	}
	for _, wanted := range []string{strings.TrimSpace(failure), "gst-launch-1.0 exited"} {
		if !strings.Contains(stderr.String(), wanted) {
			t.Errorf("stderr should hold %q; got:\n%s", wanted, stderr.String())
		}
	}
}

// The filter sees stderr in pieces of any size. It passes on what
// comes before the report of a closed window and drops the rest.
func TestClosedWindowFilter(t *testing.T) {
	const before = "WARNING: from element /GstPipeline:pipeline0/GstMxlSrc:mxlsrc0: late\n"
	for _, size := range []int{1, 7, 4096} {
		var out bytes.Buffer
		f := &closedWindowFilter{out: &out}
		in := []byte(before + windowClosedStderr["glimagesink"])
		for len(in) > 0 {
			n := min(size, len(in))
			if _, err := f.Write(in[:n]); err != nil {
				t.Fatal(err)
			}
			in = in[n:]
		}
		f.Flush()
		if !f.closed {
			t.Errorf("pieces of %d: the closed window went unseen", size)
		}
		if out.String() != before {
			t.Errorf("pieces of %d: got %q, want %q", size, out.String(), before)
		}
	}

	// A sink error with other words is no closed window, and a last
	// line without a newline is passed on.
	var out bytes.Buffer
	f := &closedWindowFilter{out: &out}
	const other = "ERROR: from element /GstPipeline:pipeline0/GstXvImageSink:sink: Could not open display"
	_, _ = f.Write([]byte(other))
	f.Flush()
	if f.closed || out.String() != other {
		t.Errorf("got closed=%v and %q, want the line passed on", f.closed, out.String())
	}
}
