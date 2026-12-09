package cli

import "testing"

// TestResolveRegistryURL: --registry wins, then $AIRCHAIN_REGISTRY_URL,
// then the public registry.
func TestResolveRegistryURL(t *testing.T) {
	t.Setenv("AIRCHAIN_REGISTRY_URL", "")
	if got, want := resolveRegistryURL(""), "https://airchain.live"; got != want {
		t.Errorf("default = %s, want %s", got, want)
	}
	t.Setenv("AIRCHAIN_REGISTRY_URL", "https://registry.example")
	if got, want := resolveRegistryURL(""), "https://registry.example"; got != want {
		t.Errorf("with the variable set = %s, want %s", got, want)
	}
	if got, want := resolveRegistryURL("https://other.example"), "https://other.example"; got != want {
		t.Errorf("with --registry = %s, want %s", got, want)
	}
}
