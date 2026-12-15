package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/AirChainLive/airchain/cli/internal/credentials"
	"github.com/AirChainLive/airchain/cli/internal/registry"
)

func newLoginCmd() *cobra.Command {
	var registryURL string
	var insecure bool
	var deviceFlow bool
	var token string
	var noValidate bool

	c := &cobra.Command{
		Use:           "login",
		Short:         "Authenticate against a registry",
		SilenceErrors: true,
		Long: `Login persists a Personal Access Token (PAT) for the configured
registry into ~/.config/airchain/credentials.toml (mode 0600), then
validates the token by calling /v1/me.

Create the token on the registry first (how you sign in to the
registry's pages is the registry's choice), then:

  $ airchain login --registry https://registry.example
  Personal access token: <pasted>

A token with the read scope is enough to search and pull. Publishing
needs publish:write.

Without --registry the CLI uses its configured default registry.
The token is read from stdin when not piped via --token. The file is
keyed by the registry hostname so you can be logged into several
registries (a public one, your own, a local docker compose) at once.

Device-flow mode (--device-flow) is reserved: the registry API
(registry-api.md §3) defines PATs for programmatic clients and leaves
interactive sign-in to each registry, so device flow is not
implemented. Run with --device-flow to see the placeholder.

Path resolution:
  1. $AIRCHAIN_CREDENTIALS (explicit override)
  2. $XDG_CONFIG_HOME/airchain/credentials.toml when set
  3. ~/.config/airchain/credentials.toml otherwise`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if deviceFlow {
				// Spec §3.2 only covers PAT. Device flow is a TODO until
				// the registry actually exposes a device-code endpoint.
				return NewExit(2, "device-flow login is not implemented (registry-api §3 defines PATs for programmatic clients); use the default PAT flow")
			}

			out := cmd.OutOrStdout()
			errOut := cmd.ErrOrStderr()

			url := resolveRegistryURL(registryURL)
			client, err := registry.New(registry.Options{BaseURL: url, AllowHTTP: insecure})
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}

			pat := strings.TrimSpace(token)
			if pat == "" {
				p, err := readToken(cmd.InOrStdin(), out, fmt.Sprintf("Personal access token for %s: ", client.Host()))
				if err != nil {
					return NewExit(1, "%s", err.Error())
				}
				pat = p
			}
			if pat == "" {
				return NewExit(1, "no token provided")
			}
			client.SetToken(pat)

			if !noValidate {
				me, err := client.GetMe()
				if err != nil {
					return NewExit(1, "validate token: %s", err.Error())
				}
				if me.GitHubLogin != "" {
					fmt.Fprintf(out, "✓ authenticated as %s on %s\n", me.GitHubLogin, client.Host())
				} else {
					fmt.Fprintf(out, "✓ token validated on %s\n", client.Host())
				}
			} else {
				fmt.Fprintf(errOut, "warning: --no-validate skips the /v1/me check; the saved token may be wrong\n")
			}

			store, err := credentials.Load("")
			if err != nil {
				return NewExit(1, "load credentials: %s", err.Error())
			}
			// First login becomes the default automatically.
			isDefault := store.DefaultHost() == "" || store.DefaultHost() == client.Host()
			store.Set(client.Host(), credentials.Entry{Token: pat}, isDefault)

			path, err := credentials.DefaultPath()
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}
			if err := credentials.Save(path, store); err != nil {
				return NewExit(1, "save credentials: %s", err.Error())
			}
			fmt.Fprintf(out, "saved credentials to %s (mode 0600)\n", path)
			return nil
		},
	}

	addRegistryFlags(c, &registryURL, &insecure)
	c.Flags().BoolVar(&deviceFlow, "device-flow", false, "use device-code OAuth flow (not implemented)")
	c.Flags().StringVar(&token, "token", "", "PAT to save (default: read from stdin)")
	c.Flags().BoolVar(&noValidate, "no-validate", false, "skip the /v1/me validation roundtrip")

	return c
}

// readToken prints prompt to out and reads a single line from in.
// We intentionally do not silence the terminal: a) PATs are typically
// pasted from a clipboard, not typed; b) raw terminal manipulation is
// fragile across SSH and CI; c) the token is saved unmasked anyway.
// Operators who want noecho can pipe via --token or stdin.
func readToken(in io.Reader, out io.Writer, prompt string) (string, error) {
	if f, ok := out.(*os.File); ok {
		fmt.Fprint(f, prompt)
	} else {
		fmt.Fprint(out, prompt)
	}
	r := bufio.NewReader(in)
	line, err := r.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("read token: %w", err)
	}
	return strings.TrimSpace(line), nil
}
