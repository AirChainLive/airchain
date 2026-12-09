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
		Short: "airchain — the airchain node registry CLI",
		Long: `airchain is the command-line client for the airchain node
registry and manifest format.

Commands:
  validate   Check a node manifest against the Node Manifest JSON Schema
             (docs/spec/node-manifest.schema.json, draft 0.1).
  inspect    Render a human-readable summary of a node manifest.
  search     Search the registry for nodes matching a query.
  pull       Fetch a manifest from the registry by ref.
  login      Save a PAT (Personal Access Token) for the registry.
  publish    Push a validated manifest to the registry.
  license    Manage local license tokens (accept / list / revoke / verify).
  preview    Open a native GStreamer window showing a live MXL flow.

The registry endpoint is configured via --registry, $AIRCHAIN_REGISTRY_URL,
or defaults to http://localhost:3000 (the docker-compose review surface).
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
