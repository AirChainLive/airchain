package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/AirChainLive/airchain/cli/internal/catalog"
	"github.com/AirChainLive/airchain/cli/internal/inspect"
)

func newInspectCmd() *cobra.Command {
	var catalogDir string

	c := &cobra.Command{
		Use:           "inspect <file-or-ref>",
		Short:         "Render a human-readable summary of a node manifest",
		SilenceErrors: true,
		Long: `Inspect renders a friendly summary of an airchain node manifest.

Accepts either a file path (.manifest.airchain.yaml or .airchain) or a
ref of the form publisher/node (e.g. mxl-examples/test-pattern). Refs are
resolved against a local catalog directory; inspect does not fetch
from the registry (use "airchain pull" for that).

The default catalog dir is ./catalog, laid out as
<publisher>/<node>.manifest.airchain.yaml. Override with --catalog-dir.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			target := args[0]
			out := cmd.OutOrStdout()

			path, err := catalog.Resolve(target, catalogDir)
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}

			if err := inspect.File(path, out); err != nil {
				return NewExit(1, "%s", err.Error())
			}
			fmt.Fprintln(out)
			return nil
		},
	}

	c.Flags().StringVar(&catalogDir, "catalog-dir", "",
		"directory to resolve refs against (default: ./catalog)")

	return c
}
