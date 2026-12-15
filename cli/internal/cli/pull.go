package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/AirChainLive/airchain/cli/internal/manifest"
	"github.com/AirChainLive/airchain/cli/internal/manifestdigest"
	"github.com/AirChainLive/airchain/cli/internal/validate"
)

func newPullCmd() *cobra.Command {
	var registryURL string
	var insecure bool
	var output string
	var noValidate bool
	var schemaPath string

	c := &cobra.Command{
		Use:           "pull <publisher>/<name>[@<version>]",
		Short:         "Fetch a node manifest, a sub-chain or an airchain file from the registry",
		SilenceErrors: true,
		Long: `Pull resolves a ref against the configured registry and writes
the document YAML to stdout (default) or to a file (--output).

The ref names a node manifest (kind: Node), a sub-chain document
(kind: Subchain) or an airchain file (kind: Airchain). All three live
in one <publisher>/<name> namespace and come from the same registry
endpoints. Pull prints the kind of the document it fetched.

Ref forms:
  acme/compositor               # shorthand for acme/compositor@latest
  acme/compositor@latest        # latest version that is not yanked
  acme/compositor@0.1.1         # exact version
  acme/compositor@^0.1          # semver range, latest matching
  acme/compositor@0.1.x         # partial wildcard

The name alone is a command-line shorthand: pull asks the registry for
@latest. A ref in an airchain file always carries a version (spec Part 4).

Validation:
  By default the fetched document is validated against the JSON
  Schema for its kind before being written, with the schemas built
  into the CLI: node-manifest.schema.json for kind Node,
  subchain.schema.json for kind Subchain and airchain-spec.schema.json
  for kind Airchain (copies of the files in docs/spec). A document of
  any other kind is refused. Pass --no-validate to skip, or
  --schema-path <file> to validate against a specific schema file.

  When the ref was resolved (@latest or a range), the kind in the
  resolve response must be the kind of the fetched document. A
  mismatch fails the pull, with or without --no-validate.

Login:
  Pull sends the token that 'airchain login' stored for the registry,
  when there is one. A private document needs the token of a member of
  the publisher or of a person the publisher gave access. A token with
  the read scope is enough.

Licence label (a node manifest's metadata.license.kind):
  Pull prints the kind on stderr: Free, Commercial or Unspecified. For
  Commercial and Unspecified it also prints the publisher's contact from
  the manifest. A manifest with no metadata.license, and one that names
  only the source licence (an SPDX identifier), is Unspecified. The
  label never stops a pull. A sub-chain document and an airchain file
  carry no licence, and pull prints no label for one.

Configuration:
  --registry / $AIRCHAIN_REGISTRY_URL controls the registry URL;
  default is https://airchain.live.
  --insecure permits plain http:// to non-loopback hosts.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := args[0]
			out := cmd.OutOrStdout()
			errOut := cmd.ErrOrStderr()

			publisher, name, version, err := parseRef(ref)
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}

			client, err := newClientFromFlags(registryURL, insecure, false)
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}

			// Resolve to an exact version when not pinned, or when the
			// caller used a range / wildcard. The resolve response carries
			// the manifest digest, which the fetched bytes must match, and
			// the kind, which the fetched document must have.
			var wantDigest, resolvedKind string
			if version == "" {
				// A ref always carries a version specifier (spec Part 4,
				// registry-api §4.5); the bare name is a CLI shorthand.
				version = "latest"
			}
			if version == "latest" || strings.ContainsAny(version, "^~xX*") {
				resolveRef := publisher + "/" + name + "@" + version
				resolved, err := client.Resolve(resolveRef)
				if err != nil {
					return NewExit(1, "resolve %s: %s", resolveRef, err.Error())
				}
				version = resolved.Version
				wantDigest = resolved.ManifestDigest
				resolvedKind = resolved.Kind
				if version == "" {
					return NewExit(1, "resolve %s: registry returned empty version", resolveRef)
				}
			}

			body, sv, err := client.FetchManifestYAML(publisher, name, version)
			if err != nil {
				return NewExit(1, "fetch manifest: %s", err.Error())
			}
			if wantDigest != "" {
				if err := manifestdigest.Verify(body, wantDigest); err != nil {
					return NewExit(1, "%s/%s@%s: %s", publisher, name, version, err.Error())
				}
			}

			// A ref names a node manifest, a sub-chain or an airchain.
			// The document says which, and its kind picks the schema.
			kind := documentKind(body)
			if !noValidate {
				kind, err = validateBytes(body, schemaPath)
				if err != nil {
					return NewExit(1, "validation failed for %s/%s@%s: %s\n  re-run with --no-validate to bypass",
						publisher, name, version, err.Error())
				}
			}
			if resolvedKind != "" && resolvedKind != kind {
				return NewExit(1, "%s/%s@%s: the registry resolved the ref as kind %s but served a document of kind %s",
					publisher, name, version, resolvedKind, kind)
			}

			if sv != "" {
				fmt.Fprintf(errOut, "fetched %s/%s@%s (kind=%s, schema=%s, %d bytes)\n", publisher, name, version, kind, sv, len(body))
			} else {
				fmt.Fprintf(errOut, "fetched %s/%s@%s (kind=%s, %d bytes)\n", publisher, name, version, kind, len(body))
			}
			// metadata.license is the posture of a media function. A
			// sub-chain and an airchain carry none.
			if kind != validate.KindSubchain && kind != validate.KindAirchain {
				fmt.Fprintln(errOut, licenceLabel(readMetadata(body)))
			}

			if output == "" {
				_, err := out.Write(body)
				return err
			}
			if err := os.WriteFile(output, body, 0o644); err != nil {
				return NewExit(1, "write %s: %s", output, err.Error())
			}
			fmt.Fprintf(errOut, "wrote %s\n", output)
			return nil
		},
	}

	addRegistryFlags(c, &registryURL, &insecure)
	c.Flags().StringVarP(&output, "output", "o", "", "write the document to a file (default: stdout)")
	c.Flags().BoolVar(&noValidate, "no-validate", false, "skip local schema validation of the fetched document")
	c.Flags().StringVar(&schemaPath, "schema-path", "", "validate against a specific schema file (default: the built-in schema for the document's kind)")

	return c
}

// parseRef splits "<publisher>/<name>[@<version>]" into its parts.
func parseRef(ref string) (publisher, name, version string, err error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", "", "", fmt.Errorf("empty ref")
	}
	at := strings.IndexByte(ref, '@')
	if at >= 0 {
		version = ref[at+1:]
		ref = ref[:at]
	}
	slash := strings.IndexByte(ref, '/')
	if slash <= 0 || slash == len(ref)-1 {
		return "", "", "", fmt.Errorf("malformed ref %q (expected <publisher>/<name>[@<version>])", ref)
	}
	publisher = ref[:slash]
	name = ref[slash+1:]
	if strings.ContainsAny(publisher+name, "/ ") {
		return "", "", "", fmt.Errorf("malformed ref: extra path segments in %q", ref)
	}
	return publisher, name, strings.TrimSpace(version), nil
}

// validateBytes runs the schema validator over a fetched document by
// writing it to a temp file (validate.File reads from disk, so this is
// the simplest reuse path), and returns the document's kind. A registry
// serves node manifests, sub-chains and airchains; a valid document of
// any other kind is an error.
//
// The schema is picked by the fetched document's kind.
func validateBytes(body []byte, schemaPath string) (string, error) {
	tmp, err := os.CreateTemp("", "airchain-pull-*.yaml")
	if err != nil {
		return "", fmt.Errorf("temp: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("temp write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("temp close: %w", err)
	}
	res, err := validate.File(tmp.Name(), validate.Options{SchemaPath: schemaPath})
	if err != nil {
		return "", err
	}
	if !res.Valid {
		var b strings.Builder
		for i, iss := range res.Issues {
			if i > 0 {
				b.WriteString("; ")
			}
			b.WriteString(iss.String())
		}
		return "", fmt.Errorf("%s invalid: %s", describeKind(res.Kind), strings.TrimSpace(b.String()))
	}
	if !validate.Published(res.Kind) {
		return "", fmt.Errorf("document invalid: kind %q, expected Node, Subchain or Airchain", res.Kind)
	}
	return res.Kind, nil
}

// documentKind reads the top-level kind of a fetched document without
// validating it. A document that declares no kind is read as a node
// manifest, as the validator reads it.
func documentKind(body []byte) string {
	var top struct {
		Kind string `yaml:"kind"`
	}
	if err := yaml.Unmarshal(body, &top); err != nil || top.Kind == "" {
		return validate.KindNode
	}
	return top.Kind
}

// readMetadata reads the metadata of a fetched node manifest. The
// document may have skipped validation, so a field of the wrong type is
// left empty.
func readMetadata(body []byte) manifest.Metadata {
	var doc struct {
		Metadata manifest.Metadata `yaml:"metadata"`
	}
	_ = yaml.Unmarshal(body, &doc)
	return doc.Metadata
}

// licenceLabel renders the licence posture of a node manifest for a
// person (node-manifest.md section 9.1): the kind with the publisher's
// summary and terms and, for any kind but free, whom to ask. Any
// posture other than free and commercial reads as unspecified: an
// absent metadata.license, and the string form, which names only the
// source licence.
func licenceLabel(md manifest.Metadata) string {
	lic := md.StructuredLicense()
	if lic == nil {
		lic = &manifest.MetadataLicense{}
	}

	var label, use string
	switch lic.Kind {
	case "free":
		label = "License: Free"
	case "commercial":
		label = "License: Commercial"
		use = "use needs an agreement with the publisher"
	default:
		label = "License: Unspecified"
		use = "the publisher has not said who may use this node; treat it as commercial"
	}
	if src := md.SourceLicense(); src != "" {
		label += fmt.Sprintf(" (source licence %s)", src)
	}
	if lic.Summary != "" {
		label += " — " + lic.Summary
	}
	if lic.TermsURL != "" {
		label += fmt.Sprintf(" (terms %s)", lic.TermsURL)
	}
	if use == "" {
		return label
	}
	contact := lic.Contact
	if contact == "" {
		contact = "none in the manifest"
	}
	return fmt.Sprintf("%s\n  %s\n  contact: %s", label, use, contact)
}
