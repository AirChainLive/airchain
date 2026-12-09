package cli

import (
	"fmt"
	"io"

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
		Short:         "Validate a node manifest, airchain file or sub-chain against its JSON Schema",
		SilenceErrors: true,
		Long: `Validate parses an airchain document and checks it against the
JSON Schema for its kind:

  kind: Node       docs/spec/node-manifest.schema.json  (.manifest.airchain.yaml)
  kind: Airchain   docs/spec/airchain-spec.schema.json  (.airchain)
  kind: Subchain   docs/spec/subchain.schema.json       (.subchain.airchain.yaml)

The draft spec has one version: a document declares
metadata.manifestVersion "0.1", and any other value is refused with a
clear message.

This is the schema check. For an airchain file or sub-chain it does
not resolve the referenced node manifests, so the validation rules
that need them (airchain-spec.md Part 5) are not checked.

The three schemas are built into the CLI, as copies of the files in
docs/spec, so validate works in any directory. Pass --schema-path to
validate against one specific schema file instead, whatever the
document's kind.

Quality gates (--quality):
  Pass --quality to additionally run the registry publish-time
  quality gates documented in docs/spec/registry-api.md §10
  (description length, displayName non-triviality, license posture,
  immutable image-ref tag, etc.). They apply to the three kinds a
  registry publishes. A node manifest gets the node gates. A sub-chain
  gets the gates on its description, tags, homepage and spec.ui, and
  subchain_unpinned_ref, which warns about an inner ref wider than a
  patch range. An airchain file gets the gates on its description,
  tags and homepage, and airchain_unpinned_ref, which warns about a
  node or sub-chain ref that is not an exact version. The licence
  gates read a node manifest only: a licence belongs to a media
  function. Errors fail the command; warnings are advisory unless
  combined with --strict.

  For an airchain file, --quality first checks the metadata a registry
  requires on a published airchain and the schema leaves optional:
  metadata.publisher, version and description. A file that lacks one
  fails the command, and the gates are not run.

Exit codes:
  0   document is valid (and clean of quality errors when --quality is set)
  1   document failed validation, or quality gates surfaced errors`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := args[0]
			out := cmd.OutOrStdout()
			errOut := cmd.ErrOrStderr()

			res, err := validate.File(path, validate.Options{SchemaPath: schemaPath})
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}
			if !res.Valid {
				fmt.Fprintf(errOut, "✗ invalid: %s\n", path)
				for _, iss := range res.Issues {
					fmt.Fprintln(errOut, iss.String())
				}
				return NewExit(1, "%s failed validation", describeKind(res.Kind))
			}

			fmt.Fprintf(out, "✓ valid: %s\n", path)

			if !qualityFlag {
				return nil
			}
			// Only a document checked against one pinned --schema-path
			// can have a kind no registry publishes.
			if !validate.Published(res.Kind) {
				fmt.Fprintf(errOut, "  --quality skipped: the quality gates apply to node manifests, sub-chains and airchain files, not kind %s\n", res.Kind)
				return nil
			}

			// A registry requires metadata on a published airchain that
			// the chain schema leaves optional. It refuses a file
			// without it before it applies any gate, and so does this.
			if missing := validate.MissingPublishMetadata(res.Decoded); len(missing) > 0 {
				printMissingPublishMetadata(errOut, path, missing)
				return NewExit(1, "%s lacks metadata a registry requires on a published airchain", describeKind(res.Kind))
			}

			// quality.Check picks the gates by the document's kind.
			findings := quality.Check(res.Decoded)
			printFindings(out, errOut, findings)
			if quality.HasErrors(findings) {
				return NewExit(1, "%s failed quality gates", describeKind(res.Kind))
			}
			if strict && quality.HasWarnings(findings) {
				return NewExit(1, "%s has quality warnings (--strict)", describeKind(res.Kind))
			}
			return nil
		},
	}

	c.Flags().StringVar(&schemaPath, "schema-path", "",
		"validate against this schema file (default: the built-in schema for the document's kind)")
	c.Flags().BoolVar(&qualityFlag, "quality", false,
		"additionally run the registry publish-time quality gates (see docs/spec/registry-api.md §10)")
	c.Flags().BoolVar(&strict, "strict", false,
		"with --quality: treat warnings as errors")

	return c
}

// describeKind names a document kind for messages. A document with no
// kind was checked as a node manifest.
func describeKind(kind string) string {
	switch kind {
	case validate.KindAirchain:
		return "airchain file"
	case validate.KindSubchain:
		return "sub-chain"
	}
	return "manifest"
}

// printMissingPublishMetadata lists the metadata a registry requires on
// a published airchain that the file at path lacks.
func printMissingPublishMetadata(stderr io.Writer, path string, missing []validate.Issue) {
	fmt.Fprintf(stderr, "✗ missing publish metadata: %s\n", path)
	for _, iss := range missing {
		fmt.Fprintln(stderr, iss.String())
	}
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
