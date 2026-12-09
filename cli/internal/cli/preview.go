package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
)

// gst-launch-1.0 is the GStreamer pipeline launcher. mxl-info lists
// flows in an MXL domain. Both are runtime dependencies of `airchain
// preview` — the binary itself doesn't link MXL.
const (
	gstLaunchBin = "gst-launch-1.0"
	mxlInfoBin   = "mxl-info"
)

// installDocsURL points to the README for the dmf-mxl/mxl + gst-mxl-rs
// install path. We point users at upstream — MXL is community-owned
// (EBU/NABA).
const installDocsURL = "https://github.com/dmf-mxl/mxl#getting-started"

func newPreviewCmd() *cobra.Command {
	var (
		mxlDomain string
		audio     bool
		list      bool
		audioOut  bool
	)

	c := &cobra.Command{
		Use:   "preview [flow-id]",
		Short: "Open a native GStreamer window showing an MXL flow",
		Long: `preview opens a native GStreamer window displaying a live MXL flow.
Useful for end-to-end "is my pipeline alive?" checks against any MXL
flow the local domain exposes — including flows being written by the
mxl-examples quickstart nodes (test-pattern, file-loop, file-playlist).

Wraps the system 'gst-launch-1.0' binary with the gst-mxl-rs plugin
from the dmf-mxl/mxl project. Both must be on PATH (or GST_PLUGIN_PATH
for the plugin). The CLI shells out — no MXL-side code is linked into
the airchain binary itself, so the preview verb has no MXL build deps.

Examples:
  # List flows in the default domain (/dev/shm/mxl):
  airchain preview --list

  # Preview a video flow:
  airchain preview 5fbec3b1-1b0f-417d-9059-8b94a47197ed

  # Preview an audio flow (autoaudiosink, system speakers):
  airchain preview --audio b3bb5be7-9fe9-4324-a5bb-4c70e1084449

  # Different MXL domain (overrides $MXL_DOMAIN and ~/.airchain/mxl-domain):
  airchain preview --domain /tmp/my-domain <flow-id>

MXL domain resolution (highest priority first):
  1. --domain flag
  2. $MXL_DOMAIN environment variable
  3. ~/.airchain/mxl-domain (file contents are a path)
  4. /dev/shm/mxl (Linux default for shared-memory domains)
  5. /tmp/mxl (macOS / non-Linux fallback)

If gst-launch-1.0 or the gst-mxl-rs plugin are not found, the CLI
prints install instructions and exits non-zero rather than silently
failing.`,
		SilenceErrors: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if list {
				if len(args) != 0 {
					return fmt.Errorf("flag --list takes no positional arguments")
				}
				return nil
			}
			if len(args) != 1 {
				return fmt.Errorf("requires exactly 1 argument: the MXL flow id to preview (or pass --list)")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer cancel()

			domain := resolveMXLDomain(mxlDomain)

			if list {
				return runMXLList(ctx, cmd.OutOrStdout(), cmd.ErrOrStderr(), domain)
			}

			flowID := args[0]
			audioMode := audio || audioOut
			return runPreviewWindow(ctx, cmd.ErrOrStderr(), domain, flowID, audioMode)
		},
	}

	c.Flags().StringVar(&mxlDomain, "domain", "",
		"path to the MXL shared-memory domain (overrides $MXL_DOMAIN / ~/.airchain/mxl-domain)")
	c.Flags().BoolVar(&audio, "audio", false,
		"preview an audio flow instead of video (uses autoaudiosink)")
	c.Flags().BoolVar(&audioOut, "audio-out", false,
		"alias for --audio")
	c.Flags().BoolVar(&list, "list", false,
		"list all flows in the configured MXL domain (instead of opening a preview window)")

	return c
}

// resolveMXLDomain picks the MXL domain path per the documented
// resolution chain. The chain is intentionally permissive: most users
// running through docker-compose will have the domain auto-mounted at
// /dev/shm/mxl on Linux or /tmp/mxl on Darwin (which doesn't support
// /dev/shm).
func resolveMXLDomain(flag string) string {
	if flag != "" {
		return flag
	}
	if v := os.Getenv("MXL_DOMAIN"); v != "" {
		return v
	}
	if home, err := os.UserHomeDir(); err == nil {
		dotfile := filepath.Join(home, ".airchain", "mxl-domain")
		if data, err := os.ReadFile(dotfile); err == nil {
			if path := strings.TrimSpace(string(data)); path != "" {
				return path
			}
		}
	}
	// /dev/shm/mxl is the dmf-mxl/mxl docs convention; falls through
	// to /tmp/mxl on Darwin which doesn't have /dev/shm.
	if _, err := os.Stat("/dev/shm"); err == nil {
		return "/dev/shm/mxl"
	}
	return "/tmp/mxl"
}

// runMXLList invokes `mxl-info -d <domain> -l` so the user can see
// what flows exist in the domain. mxl-info is a separate dmf-mxl/mxl
// binary; we shell out to keep the airchain CLI free of MXL deps.
func runMXLList(ctx context.Context, stdout, stderr io.Writer, domain string) error {
	if err := requireBinary(mxlInfoBin); err != nil {
		fmt.Fprintln(stderr, err)
		return NewExit(2, "")
	}
	cmd := exec.CommandContext(ctx, mxlInfoBin, "-d", domain, "-l")
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		// mxl-info exits non-zero when the domain doesn't exist or is
		// empty. Surface a friendlier hint.
		if _, statErr := os.Stat(domain); os.IsNotExist(statErr) {
			fmt.Fprintf(stderr,
				"MXL domain %q does not exist. Start an airchain quickstart compose stack first, or pass --domain pointing to a populated MXL directory.\n",
				domain)
			return NewExit(1, "")
		}
		fmt.Fprintf(stderr, "mxl-info failed: %v\n", err)
		return NewExit(1, "")
	}
	return nil
}

// runPreviewWindow shells out to gst-launch-1.0 with an mxlsrc-based
// pipeline. We compose two pipeline shapes — video and audio — and
// keep the GStreamer process alive in the foreground; SIGINT
// propagates via the context.
func runPreviewWindow(ctx context.Context, stderr io.Writer, domain, flowID string, audio bool) error {
	if err := requireBinary(gstLaunchBin); err != nil {
		fmt.Fprintln(stderr, err)
		return NewExit(2, "")
	}

	// Pipeline composition. video-flow-id and audio-flow-id are the
	// two ways the gst-mxl-rs mxlsrc element distinguishes between
	// formats — the element only accepts one of them per instance.
	// Property names verified against
	// rust/gst-mxl-rs/src/mxlsrc/imp.rs (the README's "video-id" /
	// "audio-id" naming is out of date).
	var args []string
	if audio {
		args = []string{
			"-q",
			"mxlsrc",
			fmt.Sprintf("domain=%s", domain),
			fmt.Sprintf("audio-flow-id=%s", flowID),
			"!", "audioconvert",
			"!", "audioresample",
			"!", "autoaudiosink",
		}
	} else {
		args = []string{
			"-q",
			"mxlsrc",
			fmt.Sprintf("domain=%s", domain),
			fmt.Sprintf("video-flow-id=%s", flowID),
			"!", "videoconvert",
			"!", "autovideosink",
			"sync=false",
		}
	}

	fmt.Fprintf(stderr, "→ gst-launch-1.0 %s\n", strings.Join(args, " "))
	fmt.Fprintln(stderr, "  (Ctrl-C to exit)")

	cmd := exec.CommandContext(ctx, gstLaunchBin, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = stderr

	if err := cmd.Run(); err != nil {
		// If the context was cancelled (user Ctrl-C), don't treat that
		// as an error from our perspective — it's the documented exit
		// path.
		if ctx.Err() != nil {
			return nil
		}
		// gst-launch returns non-zero for many reasons. Try to
		// disambiguate the most common one: plugin not found.
		if pluginErr := checkMxlPlugin(); pluginErr != nil {
			fmt.Fprintln(stderr, pluginErr)
		}
		fmt.Fprintf(stderr, "gst-launch-1.0 exited: %v\n", err)
		return NewExit(1, "")
	}
	return nil
}

// requireBinary verifies a binary is on PATH and returns a friendly
// error mentioning where to install it if not.
func requireBinary(name string) error {
	if _, err := exec.LookPath(name); err != nil {
		return fmt.Errorf("required binary %q not found on PATH.\n  Install GStreamer 1.x and the gst-mxl-rs plugin from %s",
			name, installDocsURL)
	}
	return nil
}

// checkMxlPlugin runs `gst-inspect-1.0 mxlsrc` and returns a
// human-friendly error if the plugin isn't discoverable. Called only
// after gst-launch-1.0 fails, so this is a best-effort diagnosis.
func checkMxlPlugin() error {
	inspector, err := exec.LookPath("gst-inspect-1.0")
	if err != nil {
		return nil // can't diagnose; gst-launch error stands
	}
	cmd := exec.Command(inspector, "mxlsrc")
	if err := cmd.Run(); err == nil {
		return nil
	}
	return fmt.Errorf(
		"the gst-mxl-rs plugin (mxlsrc element) was not found by GStreamer.\n"+
			"  Build it from %s and set GST_PLUGIN_PATH to the directory containing libgstmxl.so",
		installDocsURL)
}
