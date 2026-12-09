package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/AirChainLive/airchain/cli/internal/licenses"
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
		Use:           "pull <publisher>/<node>[@<version>]",
		Short:         "Fetch a node manifest from the registry",
		SilenceErrors: true,
		Long: `Pull resolves a ref against the configured registry and writes
the manifest YAML to stdout (default) or to a file (--output).

Ref forms:
  acme/compositor               # latest stable version (uses /v1/resolve)
  acme/compositor@0.1.1         # exact version
  acme/compositor@^0.1          # semver range, latest matching
  acme/compositor@0.1.x         # partial wildcard

Validation:
  By default the fetched manifest is validated against the local
  Node Manifest schema (docs/spec/node-manifest.schema.json) before
  being written. Pass --no-validate to skip, or --schema-path <file>
  to validate against a specific schema file.

License enforcement (metadata.license.kind):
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

Configuration:
  --registry / $AIRCHAIN_REGISTRY_URL controls the registry URL;
  default is http://localhost:3000 (the docker-compose surface).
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
			// caller used a range / wildcard.
			if version == "" || strings.ContainsAny(version, "^~xX*") {
				resolveRef := publisher + "/" + name
				if version != "" {
					resolveRef = resolveRef + "@" + version
				}
				resolved, err := client.Resolve(resolveRef)
				if err != nil {
					return NewExit(1, "resolve %s: %s", resolveRef, err.Error())
				}
				version = resolved.Version
				if version == "" {
					return NewExit(1, "resolve %s: registry returned empty version", resolveRef)
				}
			}

			body, sv, err := client.FetchManifestYAML(publisher, name, version)
			if err != nil {
				return NewExit(1, "fetch manifest: %s", err.Error())
			}

			if !noValidate {
				if err := validateBytes(body, schemaPath); err != nil {
					return NewExit(1, "validation failed for %s/%s@%s: %s\n  re-run with --no-validate to bypass",
						publisher, name, version, err.Error())
				}
			}

			// License enforcement runs AFTER validation so the user
			// gets the schema error first when both apply.
			lic := readManifestLicense(body)
			enforcement, err := enforceLicense(enforceArgs{
				publisher:     publisher,
				name:          name,
				license:       lic,
				oneShotToken:  oneShotToken,
				storedMatches: storedMatches,
				strict:        strictLicense,
			})
			if err != nil {
				return err
			}

			if sv != "" {
				fmt.Fprintf(errOut, "fetched %s/%s@%s (schema=%s, %d bytes)\n", publisher, name, version, sv, len(body))
			} else {
				fmt.Fprintf(errOut, "fetched %s/%s@%s (%d bytes)\n", publisher, name, version, len(body))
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
	c.Flags().StringVarP(&output, "output", "o", "", "write manifest to a file (default: stdout)")
	c.Flags().BoolVar(&noValidate, "no-validate", false, "skip local schema validation of the fetched manifest")
	c.Flags().StringVar(&schemaPath, "schema-path", "", "validate against a specific schema (default: route by metadata.manifestVersion)")
	c.Flags().StringVar(&licenseToken, "license-token", "", "one-shot license token for a commercial or unspecified (locked) node (not stored)")
	c.Flags().BoolVar(&strictLicense, "strict-license", false, "escalate an unknown metadata.license.kind to a hard error (no effect on absent or unspecified licenses, which are always locked)")

	return c
}

// parseRef splits "<publisher>/<node>[@<version>]" into its parts.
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

// validateBytes runs the schema validator over an in-memory manifest
// blob by writing it to a temp file (validate.File reads from disk,
// so this is the simplest reuse path).
//
// The temp file lives in the system tmp dir where no schema is
// present, so the discovery walk is also started from cwd (see
// schemaOptions); the schema itself is routed by the fetched
// manifest's declared manifestVersion.
func validateBytes(body []byte, schemaPath string) error {
	tmp, err := os.CreateTemp("", "airchain-pull-*.yaml")
	if err != nil {
		return fmt.Errorf("temp: %w", err)
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("temp write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("temp close: %w", err)
	}
	res, err := validate.File(tmp.Name(), schemaOptions(schemaPath))
	if err != nil {
		return err
	}
	if !res.Valid {
		var b strings.Builder
		for i, iss := range res.Issues {
			if i > 0 {
				b.WriteString("; ")
			}
			b.WriteString(iss.String())
		}
		return fmt.Errorf("manifest invalid: %s", strings.TrimSpace(b.String()))
	}
	return nil
}

// manifestLicense is the parsed shape of `metadata.license` across
// SPDX string and object forms. Exactly one of String /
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

// enforceLicense applies the metadata.license.kind gate. Returns an
// *ExitError when the pull should be blocked.
//
// kind: unspecified and an absent metadata.license are both LOCKED:
// treated exactly like commercial, so a publisher who never declared a
// posture cannot leak a commercial node through an anonymous pull. The registry already reads
// absent as unspecified and gates the pull; the CLI matches it so a
// user never sees a local pass followed by a registry 401.
func enforceLicense(a enforceArgs) (enforceResult, error) {
	res := enforceResult{}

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
		lead := "This is a commercial node."
		posture := "Commercial"
		switch kind {
		case "unspecified":
			lead = "This node's license posture is unspecified, which is locked and treated as commercial."
			posture = "Unspecified (locked; treated as commercial)"
		case "":
			lead = "This node declares no license (metadata.license is absent), which is locked and treated as commercial."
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
