package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/AirChainLive/airchain/cli/internal/dockerauth"
	"github.com/AirChainLive/airchain/cli/internal/licenses"
	"github.com/AirChainLive/airchain/cli/internal/registry"
)

// newLicenseCmd is the parent command for license accept|list|revoke|verify.
func newLicenseCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "license",
		Short: "Manage stored license tokens for commercial nodes",
		Long: `License subcommands manage the local store of license tokens used
to gate commercial-node pulls (and OCI image pulls, where the registry proxies them).

Commands:
  accept   Verify a token with the registry and store it locally.
  list     Print stored licenses (and optionally fetch /me/licenses).
  revoke   Remove a license from the local store.
           (Server-side revocation is publisher-driven via the website.)
  verify   One-shot verify a token without storing.

Storage layout:
  Licenses live in licenses.toml alongside credentials.toml. On
  ` + "`license accept`" + ` the CLI also writes ~/.docker/config.json so a
  subsequent ` + "`docker pull`" + ` against the registry hostname uses the
  license token as the registry password.

  Path resolution mirrors credentials:
    1. $AIRCHAIN_LICENSES (explicit override)
    2. $XDG_CONFIG_HOME/airchain/licenses.toml when set
    3. ~/.config/airchain/licenses.toml on Linux / when ~/.config exists
    4. ~/.airchain/licenses.toml as a fallback`,
	}

	c.AddCommand(newLicenseAcceptCmd())
	c.AddCommand(newLicenseListCmd())
	c.AddCommand(newLicenseRevokeCmd())
	c.AddCommand(newLicenseVerifyCmd())

	return c
}

// ----- accept -------------------------------------------------------

func newLicenseAcceptCmd() *cobra.Command {
	var registryURL string
	var insecure bool

	c := &cobra.Command{
		Use:           "accept <token>",
		Short:         "Verify a license token and persist it locally",
		SilenceErrors: true,
		Long: `Accept verifies the given plaintext token via
POST /api/v1/license/verify and, on success, stores the token in
licenses.toml plus mirrors it into ~/.docker/config.json so future
docker pulls can authenticate against the registry hostname.

The token is the literal value the publisher gave you (looks like
"airchain_lic_<base32...>"). Verification is anonymous: you do NOT
need to be logged in for accept.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			token := strings.TrimSpace(args[0])
			if token == "" {
				return NewExit(1, "empty license token")
			}
			out := cmd.OutOrStdout()
			errOut := cmd.ErrOrStderr()

			client, err := registry.New(registry.Options{
				BaseURL:   resolveRegistryURL(registryURL),
				AllowHTTP: insecure,
			})
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}

			resp, err := client.VerifyLicense(registry.VerifyLicenseRequest{Token: token})
			if err != nil {
				if ae, ok := asAPIError(err); ok {
					return NewExit(1, "verify failed: %s", ae.Error())
				}
				return NewExit(1, "verify failed: %s", err.Error())
			}
			if !resp.Valid {
				reason := resp.Reason
				if reason == "" {
					reason = "INVALID"
				}
				return NewExit(1, "registry rejected token: %s", reason)
			}

			canonURL := licenses.CanonicalRegistryURL(client.BaseURL())
			expiresAt := parseLicenseTime(deref(resp.License.ExpiresAt))
			stored := licenses.StoredLicense{
				RegistryURL: canonURL,
				Token:       token,
				Prefix:      pickPrefix(resp.License.Prefix, token),
				ScopeKind:   resp.Scope.Kind,
				Publisher:   pickPublisher(resp.Scope, resp.License),
				NodeRef:     resp.Scope.NodeRef,
				ExpiresAt:   expiresAt,
				CreatedAt:   time.Now().UTC(),
			}
			if stored.ScopeKind == "" {
				return NewExit(1, "registry response missing scope.kind; refusing to store")
			}
			if err := licenses.Add("", stored); err != nil {
				return NewExit(1, "save license: %s", err.Error())
			}

			// Mirror into ~/.docker/config.json so docker pull works
			// once the OCI proxy is up. Don't fail the whole accept
			// if this part trips — the local store is the load-bearing
			// piece.
			host, hostErr := dockerauth.HostFromRegistryURL(client.BaseURL())
			if hostErr == nil {
				if dErr := dockerauth.WriteAirchainAuth("", host, token); dErr != nil {
					fmt.Fprintf(errOut, "warning: docker config writeback failed: %s\n", dErr.Error())
				}
			} else {
				fmt.Fprintf(errOut, "warning: could not derive docker host: %s\n", hostErr.Error())
			}

			scopeStr := stored.ScopeKind
			pubStr := stored.Publisher
			expStr := "never"
			if stored.ExpiresAt != nil {
				expStr = stored.ExpiresAt.Format("2006-01-02")
			}
			line := fmt.Sprintf("Stored license: scope=%s publisher=%s", scopeStr, pubStr)
			if stored.NodeRef != "" {
				line += fmt.Sprintf(" node=%s", stored.NodeRef)
			}
			line += fmt.Sprintf(" expires=%s", expStr)
			fmt.Fprintln(out, line)

			pullRef := stored.NodeRef
			if pullRef == "" && stored.Publisher != "" {
				pullRef = stored.Publisher + "/<name>"
			}
			if pullRef == "" {
				pullRef = "<publisher>/<name>"
			}
			fmt.Fprintf(out, "You can now `airchain pull %s` for nodes covered by this license.\n", pullRef)
			return nil
		},
	}

	addRegistryFlags(c, &registryURL, &insecure)
	return c
}

// pickPrefix prefers the registry-supplied prefix (so it matches what
// the dashboard surfaces) and falls back to deriving from the token.
func pickPrefix(serverPrefix, token string) string {
	if strings.TrimSpace(serverPrefix) != "" {
		return serverPrefix
	}
	return licenses.DerivePrefix(token)
}

// pickPublisher prefers Scope.Publisher, then License.Publisher.
func pickPublisher(scope registry.LicenseScope, info registry.LicenseInfo) string {
	if scope.Publisher != "" {
		return scope.Publisher
	}
	return info.Publisher
}

// deref returns the value of p, or "" if p is nil.
func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// parseLicenseTime tolerates RFC3339 with and without seconds, and
// returns nil for empty / unparseable values.
func parseLicenseTime(raw string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02",
	} {
		if t, err := time.Parse(layout, raw); err == nil {
			t = t.UTC()
			return &t
		}
	}
	return nil
}

// ----- list ---------------------------------------------------------

func newLicenseListCmd() *cobra.Command {
	var registryURL string
	var insecure bool
	var asJSON bool
	var remote bool

	c := &cobra.Command{
		Use:           "list",
		Short:         "List stored license tokens",
		SilenceErrors: true,
		Long: `List prints stored license tokens as a table. Use --remote to
also fetch /api/v1/me/licenses (requires being logged in) and append
recipient-of licenses the registry has on file.

--json emits {local: [...], remote: [...]} — handy for scripting.`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			errOut := cmd.ErrOrStderr()

			local, err := licenses.Load("")
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}

			var remoteItems []registry.MyLicenseItem
			if remote {
				client, err := newClientFromFlags(registryURL, insecure, false)
				if err != nil {
					return NewExit(1, "%s", err.Error())
				}
				if !client.Authenticated() {
					fmt.Fprintf(errOut, "warning: --remote requested but no PAT for %s; skipping /me/licenses\n", client.Host())
				} else {
					resp, err := client.GetMyLicenses()
					if err != nil {
						fmt.Fprintf(errOut, "warning: /me/licenses failed: %s\n", err.Error())
					} else {
						remoteItems = resp.Items
					}
				}
			}

			if asJSON {
				return printJSON(out, map[string]any{
					"local":  local,
					"remote": remoteItems,
				})
			}
			printLocalLicenseTable(out, local)
			if remote {
				fmt.Fprintln(out)
				fmt.Fprintln(out, "--- remote (server-side recipient-of licenses) ---")
				printRemoteLicenseTable(out, remoteItems)
			}
			return nil
		},
	}

	addRegistryFlags(c, &registryURL, &insecure)
	c.Flags().BoolVar(&asJSON, "json", false, "emit JSON instead of the pretty table")
	c.Flags().BoolVar(&remote, "remote", false, "also fetch /me/licenses from the registry")
	return c
}

func printLocalLicenseTable(out io.Writer, list []licenses.StoredLicense) {
	if len(list) == 0 {
		fmt.Fprintln(out, "no stored licenses")
		return
	}
	fmt.Fprintf(out, "%-12s  %-10s  %-24s  %-12s  %-7s  %s\n",
		"PUBLISHER", "SCOPE", "NODE", "EXPIRES", "STATUS", "PREFIX")
	for _, l := range list {
		node := l.NodeRef
		if node == "" {
			node = "*"
		}
		exp := "never"
		if l.ExpiresAt != nil {
			exp = l.ExpiresAt.Format("2006-01-02")
		}
		status := "active"
		if !l.Active() {
			status = "expired"
		}
		fmt.Fprintf(out, "%-12s  %-10s  %-24s  %-12s  %-7s  %s\n",
			truncate(l.Publisher, 12),
			truncate(l.ScopeKind, 10),
			truncate(node, 24),
			truncate(exp, 12),
			status,
			l.Prefix,
		)
	}
}

func printRemoteLicenseTable(out io.Writer, list []registry.MyLicenseItem) {
	if len(list) == 0 {
		fmt.Fprintln(out, "no remote licenses")
		return
	}
	fmt.Fprintf(out, "%-12s  %-10s  %-24s  %-12s  %-9s  %s\n",
		"PUBLISHER", "SCOPE", "NODE", "EXPIRES", "STATUS", "PREFIX")
	for _, l := range list {
		node := l.Scope.NodeRef
		if node == "" {
			node = "*"
		}
		exp := "never"
		if l.ExpiresAt != "" {
			if t := parseLicenseTime(l.ExpiresAt); t != nil {
				exp = t.Format("2006-01-02")
			} else {
				exp = l.ExpiresAt
			}
		}
		fmt.Fprintf(out, "%-12s  %-10s  %-24s  %-12s  %-9s  %s\n",
			truncate(l.Publisher, 12),
			truncate(l.Scope.Kind, 10),
			truncate(node, 24),
			truncate(exp, 12),
			truncate(l.Status, 9),
			l.Prefix,
		)
	}
}

// ----- revoke -------------------------------------------------------

func newLicenseRevokeCmd() *cobra.Command {
	c := &cobra.Command{
		Use:           "revoke <prefix>",
		Short:         "Remove a license from the local store",
		SilenceErrors: true,
		Long: `Revoke removes the matching license from the local store and
clears the corresponding ~/.docker/config.json entry when no other
licenses remain for that registry.

This is LOCAL ONLY — the token remains valid on the server until the
publisher revokes it via the website.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			prefix := strings.TrimSpace(args[0])
			if prefix == "" {
				return NewExit(1, "empty prefix")
			}
			out := cmd.OutOrStdout()
			errOut := cmd.ErrOrStderr()

			removed, ok, err := licenses.Remove("", prefix)
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}
			if !ok {
				return NewExit(1, "No stored license matches prefix '%s'.", prefix)
			}

			// Clean up the docker entry IF no other licenses remain
			// for that registry.
			n, cErr := licenses.CountForRegistry("", removed.RegistryURL)
			if cErr != nil {
				fmt.Fprintf(errOut, "warning: count remaining licenses: %s\n", cErr.Error())
			} else if n == 0 {
				if host, hErr := dockerauth.HostFromRegistryURL(removed.RegistryURL); hErr == nil {
					if dErr := dockerauth.RemoveAirchainAuth("", host); dErr != nil {
						fmt.Fprintf(errOut, "warning: docker config cleanup failed: %s\n", dErr.Error())
					}
				}
			}

			fmt.Fprintf(out, "Removed local license %s (publisher=%s, scope=%s).\n",
				removed.Prefix, removed.Publisher, removed.ScopeKind)
			fmt.Fprintln(out, "Local store cleared. The token remains valid on the server until the publisher revokes it.")
			return nil
		},
	}
	return c
}

// ----- verify -------------------------------------------------------

func newLicenseVerifyCmd() *cobra.Command {
	var registryURL string
	var insecure bool
	var nodeRef string
	var asJSON bool

	c := &cobra.Command{
		Use:           "verify <token>",
		Short:         "One-shot verify a license token against the registry",
		SilenceErrors: true,
		Long: `Verify hits POST /api/v1/license/verify and prints the result
without storing anything. Pass --node <publisher>/<name> to run a
scope check (the registry will return invalid+reason when the token
doesn't cover that ref).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			token := strings.TrimSpace(args[0])
			if token == "" {
				return NewExit(1, "empty token")
			}
			out := cmd.OutOrStdout()

			client, err := registry.New(registry.Options{
				BaseURL:   resolveRegistryURL(registryURL),
				AllowHTTP: insecure,
			})
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}
			resp, err := client.VerifyLicense(registry.VerifyLicenseRequest{
				Token:   token,
				NodeRef: strings.TrimSpace(nodeRef),
			})
			if err != nil {
				if ae, ok := asAPIError(err); ok {
					if asJSON {
						_ = json.NewEncoder(out).Encode(map[string]any{
							"valid":  false,
							"error":  ae,
							"reason": ae.Code,
						})
						return NewExit(1, "verify failed")
					}
					return NewExit(1, "verify failed: %s", ae.Error())
				}
				return NewExit(1, "verify failed: %s", err.Error())
			}

			if asJSON {
				return printJSON(out, resp)
			}
			if resp.Valid {
				fmt.Fprintf(out, "✓ valid (scope=%s publisher=%s",
					resp.Scope.Kind, resp.Scope.Publisher)
				if resp.Scope.NodeRef != "" {
					fmt.Fprintf(out, " node=%s", resp.Scope.NodeRef)
				}
				if exp := deref(resp.License.ExpiresAt); exp != "" {
					fmt.Fprintf(out, " expires=%s", exp)
				}
				fmt.Fprintln(out, ")")
				return nil
			}
			reason := resp.Reason
			if reason == "" {
				reason = "INVALID"
			}
			return NewExit(1, "✗ invalid: %s", reason)
		},
	}

	addRegistryFlags(c, &registryURL, &insecure)
	c.Flags().StringVar(&nodeRef, "node", "", "scope-check the token against <publisher>/<name>")
	c.Flags().BoolVar(&asJSON, "json", false, "emit raw verify response as JSON")
	return c
}
