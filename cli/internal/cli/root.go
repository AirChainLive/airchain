// Package cli wires Cobra commands for the airchain binary.
package cli

import (
	"github.com/spf13/cobra"
)

// Execute builds the root command tree and runs it. The version string
// is injected from main so ldflags-based release builds carry it through.
func Execute(version string) error {
	root := newRoot(version)
	return root.Execute()
}

func newRoot(version string) *cobra.Command {
	root := &cobra.Command{
		Use:   "airchain",
		Short: "airchain — the airchain registry CLI",
		Long: `airchain is the command-line client for airchain registries and
the documents they hold: node manifests, sub-chains and airchain files.

Commands:
  validate   Check a node manifest, an airchain file or a sub-chain
             against the JSON Schema for its kind (docs/spec, draft 0.1).
  inspect    Render a human-readable summary of a node manifest or an
             airchain file.
  search     Search the registry for nodes matching a query.
  pull       Fetch a node manifest, a sub-chain or an airchain file from
             the registry by ref.
  login      Save a PAT (Personal Access Token) for the registry.
  publish    Push a validated node manifest, sub-chain or airchain file
             to the registry.
  license    Manage local license tokens (accept / list / revoke / verify).
  preview    Open a native GStreamer window showing a live MXL flow.

The registry is the one --registry names, else the one
$AIRCHAIN_REGISTRY_URL names, else the public registry at
https://airchain.live.
See docs/spec/registry-api.md for the wire contract.`,
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: false,
	}

	root.AddCommand(newValidateCmd())
	root.AddCommand(newInspectCmd())
	root.AddCommand(newSearchCmd())
	root.AddCommand(newPullCmd())
	root.AddCommand(newLoginCmd())
	root.AddCommand(newPublishCmd())
	root.AddCommand(newLicenseCmd())
	root.AddCommand(newPreviewCmd())

	return root
}
