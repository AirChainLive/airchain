package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/AirChainLive/airchain/cli/internal/registry"
	"github.com/AirChainLive/airchain/cli/internal/validate"
)

// The ranges of limit and offset on /v1/search (registry-api.md §4.6).
const (
	searchDefaultLimit = 20
	searchMaxLimit     = 50
	searchMaxOffset    = 10000
)

func newSearchCmd() *cobra.Command {
	var registryURL string
	var insecure bool
	var asJSON bool
	var kind string
	var limit int
	var offset int
	var noFallback bool

	c := &cobra.Command{
		Use:           "search <query>",
		Short:         "Search the registry for nodes, sub-chains and airchains",
		SilenceErrors: true,
		Long: `Search sends the query to /api/v1/search on the configured registry
(registry-api §4.6) and prints one row per hit: ref, kind, latest
version and description. It searches nodes, sub-chains and airchains,
and KIND says which one a hit is: Node, Subchain or Airchain. --kind
restricts the search to one of them.

The registry matches the query against name, display name, description
and tags. A query of several words, quoted as one argument, finds the
documents that match every word. The query can carry the inline filters
of §4.6, for example tag:video or role:transform.

Pagination: --limit is the page size, 1 to 50, default 20. --offset is
the number of hits to skip, 0 to 10000. When a further page exists, the
line after the table gives the --offset to ask for next.

Fallback: when the registry answers 404 for /v1/search, the CLI asks
its node list, /api/v1/nodes (registry-api §4.1), with the same query,
--kind and --limit, and says so on stderr. The node list matches the
query as one substring, reads no inline filters, puts the newest first
and takes no offset, so --offset fails there. Pass --no-fallback to
fail on the 404 instead (e.g. in CI).

Output:
  Default: a table; the description is trimmed to 60 columns. VERSION
           is the highest version that is not yanked, or "-" when the
           registry gives none.
  --json:  the registry's answer, unchanged.`,
		Example: `  airchain search compositor
  airchain search pattern --kind Airchain
  airchain search "test pattern" --limit 50 --offset 50`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := args[0]
			out := cmd.OutOrStdout()
			errOut := cmd.ErrOrStderr()

			if kind != "" && !validate.Published(kind) {
				return NewExit(1, "--kind %q: must be Node, Subchain or Airchain", kind)
			}
			if limit < 1 || limit > searchMaxLimit {
				return NewExit(1, "--limit %d: must be 1 to %d", limit, searchMaxLimit)
			}
			if offset < 0 || offset > searchMaxOffset {
				return NewExit(1, "--offset %d: must be 0 to %d", offset, searchMaxOffset)
			}

			client, err := newClientFromFlags(registryURL, insecure, false)
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}

			res, err := client.Search(registry.SearchOptions{Query: query, Kind: kind, Limit: limit, Offset: offset})
			if registry.IsNotFound(err) && !noFallback {
				if offset > 0 {
					return NewExit(1, "the registry answers 404 for /v1/search, and its node list takes no --offset")
				}
				fmt.Fprintln(errOut, "note: the registry answers 404 for /v1/search; falling back to its node list, /v1/nodes")
				return searchNodeList(out, client, query, kind, limit, asJSON)
			}
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}

			if asJSON {
				return printRaw(out, res.Raw)
			}
			if len(res.Items) == 0 {
				printNoResults(out, query, offset)
				return nil
			}
			printSearchTable(out, res.Items)
			if res.HasMore && res.NextOffset != nil {
				fmt.Fprintf(out, "\nMore results: run the same command with --offset %d\n", *res.NextOffset)
			}
			return nil
		},
	}

	addRegistryFlags(c, &registryURL, &insecure)
	c.Flags().BoolVar(&asJSON, "json", false, "print the registry's JSON answer instead of the table")
	c.Flags().StringVar(&kind, "kind", "", "search one kind only: Node, Subchain or Airchain (default: every kind)")
	c.Flags().IntVar(&limit, "limit", searchDefaultLimit, "max results to return, 1 to 50")
	c.Flags().IntVar(&offset, "offset", 0, "results to skip, 0 to 10000")
	c.Flags().BoolVar(&noFallback, "no-fallback", false, "fail if /v1/search returns 404 instead of falling back to /v1/nodes")

	return c
}

// searchNodeList answers a search from the first page of the node list
// (§4.1), for a registry that serves no /v1/search. The list filters by
// q and kind itself. It pages by cursor, so no --offset leads to its
// next page.
func searchNodeList(out io.Writer, client *registry.Client, query, kind string, limit int, asJSON bool) error {
	res, err := client.List(registry.ListOptions{Query: query, Kind: kind, PerPage: limit})
	if err != nil {
		return NewExit(1, "fallback /v1/nodes failed: %s", err.Error())
	}
	if asJSON {
		return printRaw(out, res.Raw)
	}
	if len(res.Items) == 0 {
		printNoResults(out, query, 0)
		return nil
	}
	printSearchTable(out, res.Items)
	if res.Pagination.NextCursor != "" {
		fmt.Fprintf(out, "\nMore results: the node list takes no --offset; raise --limit (up to %d) or narrow the query\n", searchMaxLimit)
	}
	return nil
}

func printNoResults(out io.Writer, query string, offset int) {
	if offset > 0 {
		fmt.Fprintf(out, "no results for %q at --offset %d\n", query, offset)
		return
	}
	fmt.Fprintf(out, "no results for %q\n", query)
}

func printSearchTable(out io.Writer, items []registry.NodeListItem) {
	const descCol = 60
	// Compute the column widths so columns line up.
	refW := len("REF")
	kindW := len("KIND")
	verW := len("VERSION")
	for _, n := range items {
		refW = max(refW, len(n.Ref))
		kindW = max(kindW, len(orDash(n.Kind)))
		verW = max(verW, len(orDash(n.LatestVersion)))
	}
	refW = min(refW, 40)
	verW = min(verW, 12)

	fmt.Fprintf(out, "%-*s  %-*s  %-*s  %s\n", refW, "REF", kindW, "KIND", verW, "VERSION", "DESCRIPTION")
	for _, n := range items {
		fmt.Fprintf(out, "%-*s  %-*s  %-*s  %s\n",
			refW, truncate(n.Ref, refW),
			kindW, orDash(n.Kind),
			verW, truncate(orDash(n.LatestVersion), verW),
			truncate(n.Description, descCol))
	}
}

// orDash stands in for a value the registry does not give, such as the
// latest version of a node whose versions are all yanked.
func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// truncate cuts s to max characters, the last one an ellipsis. It
// counts characters, not bytes, so it never cuts one in half.
func truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 1 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}

// printRaw writes a registry's JSON answer as it came, on a line of its
// own.
func printRaw(out io.Writer, raw json.RawMessage) error {
	if _, err := fmt.Fprintf(out, "%s\n", raw); err != nil {
		return NewExit(1, "write JSON: %s", err.Error())
	}
	return nil
}
