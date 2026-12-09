package cli

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/AirChainLive/airchain/cli/internal/quality"
	"github.com/AirChainLive/airchain/cli/internal/registry"
	"github.com/AirChainLive/airchain/cli/internal/validate"
)

func newPublishCmd() *cobra.Command {
	var registryURL string
	var insecure bool
	var publisher string
	var node string
	var dryRun bool
	var schemaPath string
	var strict bool
	var skipQuality bool

	c := &cobra.Command{
		Use:           "publish <manifest-file>",
		Short:         "Publish a node manifest to the registry",
		SilenceErrors: true,
		Long: `Publish validates a manifest YAML file against the local Node
Manifest schema (docs/spec/node-manifest.schema.json; see 'airchain
validate --help'), then POSTs it to
/api/v1/nodes/{publisher}/{name}/versions per registry-api §5.1.

Publisher + node are read from metadata.publisher and metadata.name
in the manifest unless --publisher / --node override them.

The X-Airchain-Schema-Version header is "0.1", the only version the
draft spec defines.

--dry-run validates locally and prints what would be sent without
making the request.

Quality gates:
  Before contacting the registry, the CLI runs the publish-time
  quality gates documented in docs/spec/registry-api.md §10
  (description length, displayName non-triviality, license posture,
  immutable image-ref tag, etc.). Errors fail the command BEFORE
  any network I/O — the registry would reject them anyway, but the
  local check gives faster feedback. Warnings are advisory; pass
  --strict to treat them as errors. Pass --no-quality to skip the
  pre-flight (the server still applies its own gates on a real
  publish).

Authentication:
  Reads the PAT for the configured registry from
  ~/.config/airchain/credentials.toml (or $XDG_CONFIG_HOME /
  ~/.airchain). Run 'airchain login' first.

Failures:
  4xx errors are surfaced verbatim including the spec-§7 details
  (per-field schema violations on 422, etc.). On 409 (version
  collision) the CLI prints a clear "bump your manifest version"
  hint.`,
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
			// The schema is routed by the manifest's declared
			// manifestVersion and discovered from cwd first, so a
			// manifest outside the repo still resolves (see
			// schemaOptions).
			res, err := validate.File(path, schemaOptions(schemaPath))
			if err != nil {
				return NewExit(1, "validate: %s", err.Error())
			}
			if !res.Valid {
				fmt.Fprintf(errOut, "✗ invalid: %s\n", path)
				for _, iss := range res.Issues {
					fmt.Fprintln(errOut, iss.String())
				}
				return NewExit(1, "manifest failed local validation; refusing to publish")
			}

			// Quality gates (registry-api §10). Run unless explicitly
			// skipped. The server applies the same rules; failing
			// locally short-circuits a 422 round-trip.
			var findings []quality.Finding
			if !skipQuality {
				findings = quality.Check(res.Decoded)
				printFindings(out, errOut, findings)
				if quality.HasErrors(findings) {
					return NewExit(1, "manifest failed publish-time quality gates; refusing to publish")
				}
				if strict && quality.HasWarnings(findings) {
					return NewExit(1, "manifest has quality warnings (--strict); refusing to publish")
				}
			}

			// Pull publisher + name out of the manifest so the user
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
				return NewExit(1, "no publisher: pass --publisher or set metadata.publisher in the manifest")
			}
			if node == "" {
				return NewExit(1, "no node name: pass --node or set metadata.name in the manifest")
			}

			if dryRun {
				fmt.Fprintf(out, "DRY RUN — would POST to %s/api/v1/nodes/%s/%s/versions\n",
					resolveRegistryURL(registryURL), publisher, node)
				fmt.Fprintf(out, "  metadata.version: %s\n", meta.version)
				fmt.Fprintf(out, "  X-Airchain-Schema-Version: %s\n", registry.SchemaVersion)
				fmt.Fprintf(out, "  Content-Type: application/yaml\n")
				fmt.Fprintf(out, "  body bytes: %d\n", len(body))
				return nil
			}

			client, err := newClientFromFlags(registryURL, insecure, true)
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}

			fmt.Fprintf(out, "publishing %s/%s@%s to %s ...\n", publisher, node, meta.version, client.BaseURL())

			resp, err := client.Publish(registry.PublishOptions{
				Publisher:    publisher,
				Name:         node,
				ManifestYAML: body,
			})
			if err != nil {
				if registry.IsConflict(err) {
					return NewExit(1, "%s\n  hint: bump metadata.version in your manifest — the registry rejects republishes and out-of-order versions (spec §5.1.5)", err.Error())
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
			if resp.ManifestURL != "" {
				fmt.Fprintf(out, "  manifest: %s\n", resp.ManifestURL)
			}
			if resp.ManifestSHA256 != "" {
				fmt.Fprintf(out, "  sha256:   %s\n", resp.ManifestSHA256)
			}
			for _, w := range resp.Warnings {
				fmt.Fprintf(errOut, "warning [%s]: %s\n", w.Code, w.Message)
			}
			return nil
		},
	}

	addRegistryFlags(c, &registryURL, &insecure)
	c.Flags().StringVar(&publisher, "publisher", "", "publisher slug (default: metadata.publisher)")
	c.Flags().StringVar(&node, "node", "", "node name (default: metadata.name)")
	c.Flags().BoolVar(&dryRun, "dry-run", false, "validate + print what would be sent without making the request")
	c.Flags().StringVar(&schemaPath, "schema-path", "", "validate against a specific schema file (default: docs/spec/node-manifest.schema.json, found by walking up)")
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
