package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/AirChainLive/airchain/cli/internal/licenses"
	"github.com/AirChainLive/airchain/cli/internal/manifestdigest"
	"github.com/AirChainLive/airchain/cli/internal/validate"
)

func newPullCmd() *cobra.Command {
	var registryURL string
	var insecure bool
	var output string
	var noValidate bool
	var schemaPath string
	var licenseToken string
	var strictLicense bool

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

License enforcement (a node manifest's metadata.license.kind):
  free          → pulled without further checks.
  commercial    → requires a license token. Either pass
                  --license-token <token> for a one-shot pull, or
                  ` + "`airchain license accept <token>`" + ` first to store one
                  that covers (publisher, name) via scope.
  unspecified   → LOCKED: treated exactly like
                  commercial, so a token is required. An undeclared
                  posture never leaks a commercial node.
  absent        → LOCKED as well: the registry reads a missing
                  metadata.license as unspecified and gates the pull,
                  so the CLI matches it instead of passing locally
                  and then failing with a registry 401.
  SPDX string   → a manifest carrying ` + "`license: Apache-2.0`" + ` or a
                  similar identifier is treated as ` + "`free`" + ` (open-source).

  A licence belongs to a media function. A sub-chain document and an
  airchain file carry none, and pull applies no licence check to one.
  Each node the document names carries its own licence, and pull
  checks none of them.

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

			// If a one-shot --license-token was passed, prefer it as
			// the bearer for this request — that way the registry's
			// visibility-filter expansion (D2a) treats this caller as
			// "the holder of <token>" and serves private manifests.
			//
			// Otherwise, if a stored license covers the (publisher,
			// name), use *that* token as the bearer. PAT login (set up
			// by newClientFromFlags) is preserved when no license
			// applies.
			oneShotToken := strings.TrimSpace(licenseToken)
			canonURL := licenses.CanonicalRegistryURL(client.BaseURL())
			storedMatches, lErr := licenses.FindCovering("", canonURL, publisher+"/"+name)
			if lErr != nil {
				fmt.Fprintf(errOut, "warning: load license store: %s\n", lErr.Error())
			}
			var bearerOverride string
			if oneShotToken != "" {
				bearerOverride = oneShotToken
			} else if len(storedMatches) > 0 {
				bearerOverride = storedMatches[0].Token
			}
			if bearerOverride != "" {
				client.SetToken(bearerOverride)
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

			// License enforcement runs AFTER validation so the user
			// gets the schema error first when both apply. The gate
			// reads metadata.license, the posture of a node manifest. A
			// licence belongs to a media function: a sub-chain and an
			// airchain carry none, so neither is gated, and pull checks
			// none of the licences of the nodes they name.
			var enforcement enforceResult
			if kind != validate.KindSubchain && kind != validate.KindAirchain {
				enforcement, err = enforceLicense(enforceArgs{
					publisher:     publisher,
					name:          name,
					license:       readManifestLicense(body),
					oneShotToken:  oneShotToken,
					storedMatches: storedMatches,
					strict:        strictLicense,
				})
				if err != nil {
					return err
				}
			}

			if sv != "" {
				fmt.Fprintf(errOut, "fetched %s/%s@%s (kind=%s, schema=%s, %d bytes)\n", publisher, name, version, kind, sv, len(body))
			} else {
				fmt.Fprintf(errOut, "fetched %s/%s@%s (kind=%s, %d bytes)\n", publisher, name, version, kind, len(body))
			}
			if enforcement.summary != "" {
				fmt.Fprintf(errOut, "%s\n", enforcement.summary)
			}
			if enforcement.warning != "" {
				fmt.Fprintf(errOut, "warning: %s\n", enforcement.warning)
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
	c.Flags().StringVar(&licenseToken, "license-token", "", "one-shot license token for a commercial or unspecified (locked) node (not stored)")
	c.Flags().BoolVar(&strictLicense, "strict-license", false, "escalate an unknown metadata.license.kind to a hard error (no effect on absent or unspecified licenses, which are always locked)")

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

// manifestLicense is the parsed shape of a node manifest's
// `metadata.license` across SPDX string and object forms. Exactly one of String /
// Kind will be non-empty when license is declared.
type manifestLicense struct {
	String   string // SPDX string form
	Kind     string // object form: free | commercial | unspecified
	Summary  string
	TermsURL string
	Contact  string
	// declared records whether `metadata.license` was present in the
	// manifest at all — distinguishes "absent" from "explicit unspecified".
	declared bool
}

// readManifestLicense parses just enough YAML to discover the
// metadata.license shape. Tolerates both the SPDX-string form and the
// object form via yaml.Node introspection.
func readManifestLicense(body []byte) manifestLicense {
	var top struct {
		Metadata struct {
			License yaml.Node `yaml:"license"`
		} `yaml:"metadata"`
	}
	if err := yaml.Unmarshal(body, &top); err != nil {
		return manifestLicense{}
	}
	n := top.Metadata.License
	if n.Kind == 0 {
		// not present
		return manifestLicense{}
	}
	out := manifestLicense{declared: true}
	switch n.Kind {
	case yaml.ScalarNode:
		// SPDX string.
		out.String = strings.TrimSpace(n.Value)
	case yaml.MappingNode:
		var obj struct {
			Kind     string `yaml:"kind"`
			Summary  string `yaml:"summary"`
			TermsURL string `yaml:"terms_url"`
			Contact  string `yaml:"contact"`
		}
		if err := n.Decode(&obj); err != nil {
			return out
		}
		out.Kind = strings.ToLower(strings.TrimSpace(obj.Kind))
		out.Summary = obj.Summary
		out.TermsURL = obj.TermsURL
		out.Contact = obj.Contact
	}
	return out
}

// enforceArgs is the input shape for enforceLicense.
type enforceArgs struct {
	publisher     string
	name          string
	license       manifestLicense
	oneShotToken  string
	storedMatches []licenses.StoredLicense
	strict        bool
}

// enforceResult is the printable summary + optional warning.
type enforceResult struct {
	summary string
	warning string
}

// enforceLicense applies the metadata.license.kind gate of a node
// manifest. Returns an *ExitError when the pull should be blocked.
//
// kind: unspecified and an absent metadata.license are both LOCKED:
// treated exactly like commercial, so a publisher who never declared a
// posture cannot leak a commercial node through an anonymous pull. The registry already reads
// absent as unspecified and gates the pull; the CLI matches it so a
// user never sees a local pass followed by a registry 401.
//
// A sub-chain document and an airchain file carry no licence and are
// never passed to this gate.
func enforceLicense(a enforceArgs) (enforceResult, error) {
	res := enforceResult{}
	const noun = "node"

	// SPDX string form — treated as "free"
	// semantically. Open-source license identifiers don't gate.
	if a.license.String != "" && a.license.Kind == "" {
		res.summary = fmt.Sprintf("License: %s (source license; no commercial gate)", a.license.String)
		return res, nil
	}

	kind := a.license.Kind
	if !a.license.declared {
		kind = "" // absent: locked, see below
	}

	switch kind {
	case "free":
		summary := "License: Free"
		if a.license.Summary != "" {
			summary += " — " + a.license.Summary
		}
		if a.license.TermsURL != "" {
			summary += fmt.Sprintf(" (terms %s)", a.license.TermsURL)
		}
		res.summary = summary
		return res, nil

	case "commercial", "unspecified", "":
		// We need either a one-shot token OR a stored license that
		// covers (publisher, name).
		lead := fmt.Sprintf("This is a commercial %s.", noun)
		posture := "Commercial"
		switch kind {
		case "unspecified":
			lead = fmt.Sprintf("This %s's license posture is unspecified, which is locked and treated as commercial.", noun)
			posture = "Unspecified (locked; treated as commercial)"
		case "":
			lead = fmt.Sprintf("This %s declares no license (metadata.license is absent), which is locked and treated as commercial.", noun)
			posture = "Not declared (locked; treated as commercial)"
		}
		if a.oneShotToken == "" && len(a.storedMatches) == 0 {
			contact := ""
			if a.license.Contact != "" {
				contact = fmt.Sprintf(" Publisher contact: %s.", a.license.Contact)
			}
			ref := a.publisher + "/" + a.name
			return res, NewExit(1,
				"%s Get a license from the publisher and run `airchain license accept <token>`.%s\n  Alternatively, pass --license-token <token> for a one-shot pull of %s.",
				lead, contact, ref)
		}

		summary := "License: " + posture
		if a.license.Summary != "" {
			summary += " — " + a.license.Summary
		}
		if a.license.TermsURL != "" {
			summary += fmt.Sprintf(" (terms %s)", a.license.TermsURL)
		}
		switch {
		case a.oneShotToken != "":
			summary += fmt.Sprintf(" (acquired via --license-token %s)", licenses.DerivePrefix(a.oneShotToken))
		case len(a.storedMatches) > 0:
			summary += fmt.Sprintf(" (acquired via stored token %s)", a.storedMatches[0].Prefix)
		}
		res.summary = summary
		return res, nil

	default:
		// Unknown kind — be conservative-but-friendly: warn, surface
		// the value, allow the pull. Strict mode escalates to error.
		msg := fmt.Sprintf("License kind=%q is unknown to this CLI.", kind)
		if a.strict {
			return res, NewExit(1, "%s\n  --strict-license is set; refusing to pull.", msg)
		}
		res.warning = msg
		return res, nil
	}
}
