package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/AirChainLive/airchain/cli/internal/credentials"
	"github.com/AirChainLive/airchain/cli/internal/registry"
)

// resolveRegistryURL picks the registry URL with this precedence:
//  1. --registry flag value (already read into the caller's local var)
//  2. $AIRCHAIN_REGISTRY_URL
//  3. registry.DefaultRegistryURL (https://airchain.live)
func resolveRegistryURL(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	if env := os.Getenv("AIRCHAIN_REGISTRY_URL"); env != "" {
		return env
	}
	return registry.DefaultRegistryURL
}

// addRegistryFlags adds the common --registry / --insecure flags used
// by every command that hits the network.
func addRegistryFlags(c *cobra.Command, registryURL *string, insecure *bool) {
	c.Flags().StringVar(registryURL, "registry", "",
		"registry base URL (default: $AIRCHAIN_REGISTRY_URL or "+registry.DefaultRegistryURL+")")
	c.Flags().BoolVar(insecure, "insecure", false,
		"allow plain http:// non-loopback registry URLs (default: https only)")
}

// newClientFromFlags resolves the URL, loads credentials for the
// matching host (if any), and returns a configured Client.
//
// requireAuth=true returns an error when no token is on disk for the
// resolved host.
func newClientFromFlags(registryFlag string, insecure bool, requireAuth bool) (*registry.Client, error) {
	url := resolveRegistryURL(registryFlag)

	// Load creds first so we can pre-populate the token before constructing.
	store, err := credentials.Load("")
	if err != nil {
		return nil, fmt.Errorf("load credentials: %w", err)
	}

	c, err := registry.New(registry.Options{BaseURL: url, AllowHTTP: insecure})
	if err != nil {
		return nil, err
	}
	if entry, ok := store.Get(c.Host()); ok {
		c.SetToken(entry.Token)
	}
	if requireAuth && !c.Authenticated() {
		return nil, fmt.Errorf("not logged in to %s; run `airchain login --registry %s` first", c.Host(), url)
	}
	return c, nil
}
