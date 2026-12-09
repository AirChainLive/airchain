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
		Short:         "Render a human-readable summary of a node manifest or an airchain file",
		SilenceErrors: true,
		Long: `Inspect renders a friendly summary of a node manifest (kind: Node)
or of an airchain file (kind: Airchain).

For an airchain file the summary gives its name, version and
publisher, the nodes and the sub-chain instances with their refs, the
connections, the open inputs, the parameters and the secrets it names,
with what uses each and what each is for. It resolves no ref: it prints
what the file says.

Accepts either a file path (.manifest.airchain.yaml, .airchain) or a
ref of the form publisher/name (e.g. example/test-pattern,
example/quickstart). Refs are resolved against a local catalog
directory; inspect does not fetch from the registry (use "airchain
pull" for that).

Given a sub-chain (kind: Subchain) inspect prints no summary and exits
1 with a message that names the kind. Use "airchain validate" to check
one.

The default catalog dir is ./catalog, laid out as
<publisher>/<name>.manifest.airchain.yaml for a node manifest and
<publisher>/<name>.airchain for an airchain file. Override with
--catalog-dir.`,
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
