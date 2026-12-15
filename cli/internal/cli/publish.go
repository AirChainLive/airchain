package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/AirChainLive/airchain/cli/internal/manifestdigest"
	"github.com/AirChainLive/airchain/cli/internal/quality"
	"github.com/AirChainLive/airchain/cli/internal/registry"
	"github.com/AirChainLive/airchain/cli/internal/validate"
)

func newPublishCmd() *cobra.Command {
	var registryURL string
	var insecure bool
	var publisher string
	var node string
	var private bool
	var dryRun bool
	var schemaPath string
	var strict bool
	var skipQuality bool

	c := &cobra.Command{
		Use:           "publish <file>",
		Short:         "Publish a node manifest, a sub-chain or an airchain file to the registry",
		SilenceErrors: true,
		Long: `Publish validates a node manifest (kind: Node), a sub-chain
document (kind: Subchain) or an airchain file (kind: Airchain) against
the local JSON Schema for its kind (see 'airchain validate --help'),
then POSTs it to /api/v1/nodes/{publisher}/{name}/versions per
registry-api §5.1. A sub-chain and an airchain file go to the same
endpoint as a node manifest: the kind in the document tells the
registry which one it is. A document of any other kind is refused.

A registry requires metadata.publisher, version and description on a
published airchain. The chain schema leaves them optional, so publish
checks them itself and refuses a file that lacks one, with or without
--no-quality.

Publisher and name are read from metadata.publisher and metadata.name
in the document unless --publisher / --node override them.

The X-Airchain-Schema-Version header is "0.1", the only version the
draft spec defines.

--private creates the node, sub-chain or airchain private with its first
version: outsiders get a 404 for it. Without the flag a new one is public
when its publisher is. On a later version of a public one the registry
refuses the flag, and nothing is published.

--dry-run validates locally and prints what would be sent without
making the request.

Quality gates:
  Before contacting the registry, the CLI runs the publish-time
  quality gates documented in docs/spec/registry-api.md §10
  (description length, displayName non-triviality, license posture,
  immutable image-ref tag, etc.). A sub-chain gets the gates that
  apply to a sub-chain, and subchain_unpinned_ref. An airchain file
  gets the gates that apply to an airchain, and airchain_unpinned_ref
  (see 'airchain validate --help'). The licence gates read a node
  manifest only. Errors fail the command BEFORE
  any network I/O — the registry would reject them anyway, but the
  local check gives faster feedback. Warnings are advisory; pass
  --strict to treat them as errors. Pass --no-quality to skip the
  pre-flight (the server still applies its own gates on a real
  publish).

Authentication:
  Reads the PAT for the configured registry from
  ~/.config/airchain/credentials.toml (or under $XDG_CONFIG_HOME
  when set). Run 'airchain login' first.

Failures:
  4xx errors are surfaced verbatim including the spec-§7 details
  (per-field schema violations on 422, etc.). On 409 (version
  collision) the CLI prints a clear "bump your manifest version"
  hint. On a 409 that carries KIND_MISMATCH the name is already
  published as another kind, and the CLI says so: a name keeps the
  kind of its first version.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := args[0]
			out := cmd.OutOrStdout()
			errOut := cmd.ErrOrStderr()

			body, err := os.ReadFile(path)
			if err != nil {
				return NewExit(1, "read manifest: %s", err.Error())
			}

			// Local validation comes first — never POST a manifest we
			// know is invalid; the server will just 422 us anyway and
			// it costs less to fail early.
			//
			// The schema is the built-in one for the document's kind,
			// unless --schema-path names one.
			res, err := validate.File(path, validate.Options{SchemaPath: schemaPath})
			if err != nil {
				return NewExit(1, "validate: %s", err.Error())
			}
			if !res.Valid {
				fmt.Fprintf(errOut, "✗ invalid: %s\n", path)
				for _, iss := range res.Issues {
					fmt.Fprintln(errOut, iss.String())
				}
				return NewExit(1, "%s failed local validation; refusing to publish", describeKind(res.Kind))
			}
			// Only a document checked against one pinned --schema-path
			// can be valid and have a kind no registry publishes.
			if !validate.Published(res.Kind) {
				return NewExit(1, "publish takes a node manifest (kind: Node), a sub-chain (kind: Subchain) or an airchain file (kind: Airchain), not kind %q", res.Kind)
			}
			// A registry requires metadata on a published airchain that
			// the chain schema leaves optional. This is validation, not
			// a quality gate, so --no-quality does not skip it.
			if missing := validate.MissingPublishMetadata(res.Decoded); len(missing) > 0 {
				printMissingPublishMetadata(errOut, path, missing)
				return NewExit(1, "%s lacks metadata a registry requires on a published airchain; refusing to publish", describeKind(res.Kind))
			}

			// Quality gates (registry-api §10). Run unless explicitly
			// skipped. quality.Check picks the gates by the document's
			// kind. The server applies the same rules; failing
			// locally short-circuits a 422 round-trip.
			var findings []quality.Finding
			if !skipQuality {
				findings = quality.Check(res.Decoded)
				printFindings(out, errOut, findings)
				if quality.HasErrors(findings) {
					return NewExit(1, "%s failed publish-time quality gates; refusing to publish", describeKind(res.Kind))
				}
				if strict && quality.HasWarnings(findings) {
					return NewExit(1, "%s has quality warnings (--strict); refusing to publish", describeKind(res.Kind))
				}
			}

			// Pull publisher + name out of the document so the user
			// can `airchain publish foo.yaml` without flag noise.
			meta, err := readManifestIdentity(path)
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}
			if publisher == "" {
				publisher = meta.publisher
			}
			if node == "" {
				node = meta.name
			}
			if publisher == "" {
				return NewExit(1, "no publisher: pass --publisher or set metadata.publisher in the document")
			}
			if node == "" {
				return NewExit(1, "no name: pass --node or set metadata.name in the document")
			}

			// The request is the same for every kind: one endpoint, the
			// file's bytes as the body. The kind travels in the body.
			if dryRun {
				fmt.Fprintf(out, "DRY RUN — would POST to %s/api/v1/nodes/%s/%s/versions\n",
					resolveRegistryURL(registryURL), publisher, node)
				fmt.Fprintf(out, "  metadata.version: %s\n", meta.version)
				fmt.Fprintf(out, "  X-Airchain-Schema-Version: %s\n", registry.SchemaVersion)
				fmt.Fprintf(out, "  Content-Type: application/yaml\n")
				fmt.Fprintf(out, "  body bytes: %d\n", len(body))
				if private {
					fmt.Fprintf(out, "  visibility: private\n")
				}
				return nil
			}

			client, err := newClientFromFlags(registryURL, insecure, true)
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}

			fmt.Fprintf(out, "publishing %s/%s@%s to %s ...\n", publisher, node, meta.version, client.BaseURL())

			opts := registry.PublishOptions{
				Publisher:    publisher,
				Name:         node,
				ManifestYAML: body,
			}
			if private {
				opts.Visibility = "private"
			}
			resp, err := client.Publish(opts)
			if err != nil {
				if registry.IsKindMismatch(err) {
					return NewExit(1, "%s\n  hint: %s/%s is already published as another kind. A name keeps the kind of its first version, so publish this %s under another name", err.Error(), publisher, node, describeKind(res.Kind))
				}
				if registry.IsVisibilityMismatch(err) {
					return NewExit(1, "%s\n  hint: %s/%s is public, and nothing was published. --private counts for a first version; set an existing one private on its manage page or with PATCH /v1/nodes/%s/%s (registry-api.md §5.2)", err.Error(), publisher, node, publisher, node)
				}
				if registry.IsConflict(err) {
					return NewExit(1, "%s\n  hint: bump metadata.version in your manifest — the registry rejects republishes and out-of-order versions (registry-api.md §5.1)", err.Error())
				}
				if ae, ok := asAPIError(err); ok && len(ae.Details) > 0 {
					var b strings.Builder
					b.WriteString(ae.Error())
					b.WriteString("\n  details:")
					for _, d := range ae.Details {
						if d.Path != "" {
							fmt.Fprintf(&b, "\n    %s — %s", d.Path, d.Message)
						} else {
							fmt.Fprintf(&b, "\n    %s", d.Message)
						}
					}
					return NewExit(1, "%s", b.String())
				}
				return NewExit(1, "%s", err.Error())
			}

			fmt.Fprintf(out, "✓ published %s\n", resp.Ref)
			if private {
				if resp.Visibility == "private" {
					fmt.Fprintf(out, "  visibility: private\n")
				} else {
					fmt.Fprintf(errOut, "warning: the registry did not confirm that %s/%s is private; check its page\n", publisher, node)
				}
			}
			if resp.ManifestURL != "" {
				fmt.Fprintf(out, "  manifest: %s\n", resp.ManifestURL)
			}
			if resp.ManifestDigest != "" {
				fmt.Fprintf(out, "  digest:   %s\n", resp.ManifestDigest)
				// The registry computes the digest from the canonical form
				// (registry-api.md); a different local value means one
				// side canonicalizes wrongly.
				if local, err := manifestdigest.Digest(body); err == nil && local != resp.ManifestDigest {
					fmt.Fprintf(errOut, "warning: registry digest %s differs from the local digest %s\n", resp.ManifestDigest, local)
				}
			}
			if resp.URL != "" {
				fmt.Fprintf(out, "  page:     %s\n", resp.URL)
			}
			for _, w := range resp.Warnings {
				fmt.Fprintf(errOut, "warning [%s]: %s\n", w.Code, w.Message)
			}
			return nil
		},
	}

	addRegistryFlags(c, &registryURL, &insecure)
	c.Flags().StringVar(&publisher, "publisher", "", "publisher slug (default: metadata.publisher)")
	c.Flags().StringVar(&node, "node", "", "node, sub-chain or airchain name (default: metadata.name)")
	c.Flags().BoolVar(&private, "private", false, "create it private: only the publisher's members and holders of a licence for it see it (first version only)")
	c.Flags().BoolVar(&dryRun, "dry-run", false, "validate + print what would be sent without making the request")
	c.Flags().StringVar(&schemaPath, "schema-path", "", "validate against a specific schema file (default: the built-in schema for the document's kind)")
	c.Flags().BoolVar(&strict, "strict", false, "treat publish-time quality warnings as errors")
	c.Flags().BoolVar(&skipQuality, "no-quality", false, "skip the publish-time quality pre-flight (the server will still apply its gates)")

	return c
}

type manifestIdentity struct {
	publisher string
	name      string
	version   string
}

// readManifestIdentity peeks at metadata.publisher / metadata.name /
// metadata.version without going through the schema validator (we've
// already validated by the time we call this).
func readManifestIdentity(path string) (manifestIdentity, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return manifestIdentity{}, fmt.Errorf("read manifest: %w", err)
	}
	var doc struct {
		Metadata struct {
			Publisher string `yaml:"publisher"`
			Name      string `yaml:"name"`
			Version   string `yaml:"version"`
			Ref       string `yaml:"ref"`
		} `yaml:"metadata"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return manifestIdentity{}, fmt.Errorf("parse manifest: %w", err)
	}
	out := manifestIdentity{
		publisher: doc.Metadata.Publisher,
		name:      doc.Metadata.Name,
		version:   doc.Metadata.Version,
	}
	// Some manifests put the publisher only in metadata.ref (e.g. "acme/foo").
	if out.publisher == "" && doc.Metadata.Ref != "" {
		if slash := strings.IndexByte(doc.Metadata.Ref, '/'); slash > 0 {
			out.publisher = doc.Metadata.Ref[:slash]
			if out.name == "" {
				out.name = doc.Metadata.Ref[slash+1:]
			}
		}
	}
	return out, nil
}

func asAPIError(err error) (*registry.APIError, bool) {
	var ae *registry.APIError
	if errors.As(err, &ae) {
		return ae, true
	}
	return nil, false
}
