package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/AirChainLive/airchain/cli/internal/quality"
	"github.com/AirChainLive/airchain/cli/internal/validate"
)

func newValidateCmd() *cobra.Command {
	var schemaPath string
	var qualityFlag bool
	var strict bool

	c := &cobra.Command{
		Use:           "validate <file>",
		Short:         "Validate an airchain manifest against the current Node Manifest JSON Schema",
		SilenceErrors: true,
		Long: `Validate parses a .manifest.airchain.yaml (or .airchain) file and
checks it against the airchain Node Manifest JSON Schema,
docs/spec/node-manifest.schema.json. The draft spec has one version:
a manifest declares metadata.manifestVersion "0.1", and any other
value is refused with a clear message.

The schema is auto-discovered by walking up from the working
directory, then from the manifest's directory, looking for
docs/spec/node-manifest.schema.json. Override with --schema-path to
validate against a specific schema file.

Quality gates (--quality):
  Pass --quality to additionally run the airchain.live publish-time
  quality gates documented in docs/spec/registry-api.md §10
  (description length, displayName non-triviality, license posture,
  immutable image-ref tag, etc.). Errors fail the command; warnings
  are advisory unless combined with --strict.

Exit codes:
  0   manifest is valid (and clean of quality errors when --quality is set)
  1   manifest failed validation, or quality gates surfaced errors`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := args[0]
			out := cmd.OutOrStdout()
			errOut := cmd.ErrOrStderr()

			// Mirror publish.go: also search from cwd so a manifest
			// outside the airchain repo (a test temp dir, a downstream
			// author running from a checkout) still finds the schema.
			res, err := validate.File(path, schemaOptions(schemaPath))
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}
			if !res.Valid {
				fmt.Fprintf(errOut, "✗ invalid: %s\n", path)
				for _, iss := range res.Issues {
					fmt.Fprintln(errOut, iss.String())
				}
				return NewExit(1, "manifest failed validation")
			}

			fmt.Fprintf(out, "✓ valid: %s\n", path)

			if !qualityFlag {
				return nil
			}

			findings := quality.Check(res.Decoded)
			printFindings(out, errOut, findings)
			if quality.HasErrors(findings) {
				return NewExit(1, "manifest failed quality gates")
			}
			if strict && quality.HasWarnings(findings) {
				return NewExit(1, "manifest has quality warnings (--strict)")
			}
			return nil
		},
	}

	c.Flags().StringVar(&schemaPath, "schema-path", "",
		"validate against this schema file (default: docs/spec/node-manifest.schema.json, found by walking up)")
	c.Flags().BoolVar(&qualityFlag, "quality", false,
		"additionally run airchain.live publish-time quality gates (see docs/spec/registry-api.md §10)")
	c.Flags().BoolVar(&strict, "strict", false,
		"with --quality: treat warnings as errors")

	return c
}

// schemaOptions builds the validate.Options every command shares: an
// explicit --schema-path pins one schema file; otherwise the schema is
// discovered by walking up from the working directory first, then from
// the manifest's own directory.
func schemaOptions(schemaPath string) validate.Options {
	opts := validate.Options{SchemaPath: schemaPath}
	if schemaPath == "" {
		if cwd, err := os.Getwd(); err == nil {
			opts.SearchDir = cwd
		}
	}
	return opts
}

// printFindings renders quality.Finding entries with the same symbol set
// the publish command uses: ✗ for errors (stderr), ⚠ for warnings
// (stderr). Errors land on stderr so they don't interleave with the
// "✓ valid" line on stdout.
func printFindings(stdout, stderr io.Writer, findings []quality.Finding) {
	for _, f := range findings {
		switch f.Severity {
		case quality.SeverityError:
			fmt.Fprintf(stderr, "✗ %s — %s\n", f.Code, f.Message)
		case quality.SeverityWarning:
			fmt.Fprintf(stderr, "⚠ %s — %s\n", f.Code, f.Message)
		default:
			fmt.Fprintf(stdout, "  %s — %s\n", f.Code, f.Message)
		}
	}
}
