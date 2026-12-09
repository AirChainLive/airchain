package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/AirChainLive/airchain/cli/internal/registry"
)

func newSearchCmd() *cobra.Command {
	var registryURL string
	var insecure bool
	var asJSON bool
	var limit int
	var allowFallback bool
	var noFallback bool

	c := &cobra.Command{
		Use:           "search <query>",
		Short:         "Search the airchain registry for nodes",
		SilenceErrors: true,
		Long: `Search calls /api/v1/search?q=<query> on the configured registry
and prints a table of matching nodes (publisher/name, latest version,
trimmed description). The default page size is 20; pass --limit to
adjust (1–100 per spec §4.1).

Pagination: search returns a next_cursor when more results are
available. search prints up to --limit results from the first page,
followed by the next_cursor value when there are more.

Fallback: some registry deployments have not yet shipped /v1/search.
When the search endpoint returns 404 the CLI automatically falls
back to GET /api/v1/nodes with client-side substring filtering on
name + description + tags (the same fields the server-side full-
text search documents in spec §4.1). Pass --no-fallback to disable
the auto-fallback (e.g. for CI where you want a hard error).

Output:
  Default: a fixed-width table; description trimmed to 60 columns.
  --json:  raw NodeListResponse JSON from the registry.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			query := args[0]
			out := cmd.OutOrStdout()
			errOut := cmd.ErrOrStderr()

			client, err := newClientFromFlags(registryURL, insecure, false)
			if err != nil {
				return NewExit(1, "%s", err.Error())
			}

			perPage := limit
			if perPage <= 0 {
				perPage = 20
			}
			if perPage > 100 {
				perPage = 100
			}

			res, err := client.Search(registry.SearchOptions{Query: query, PerPage: perPage})
			if err != nil {
				if registry.IsNotFound(err) && !noFallback {
					fmt.Fprintln(errOut, "note: /v1/search returned 404; falling back to /v1/nodes with client-side filter")
					allowFallback = true
				} else {
					return NewExit(1, "%s", err.Error())
				}
			}

			if allowFallback {
				listed, err := client.List(registry.SearchOptions{PerPage: perPage})
				if err != nil {
					return NewExit(1, "fallback /v1/nodes failed: %s", err.Error())
				}
				listed.Items = clientFilter(listed.Items, query)
				res = listed
			}

			if asJSON {
				return printJSON(out, res)
			}
			return printSearchTable(out, res, query)
		},
	}

	addRegistryFlags(c, &registryURL, &insecure)
	c.Flags().BoolVar(&asJSON, "json", false, "emit raw JSON instead of the pretty table")
	c.Flags().IntVar(&limit, "limit", 20, "max results to return (1–100, default 20)")
	c.Flags().BoolVar(&noFallback, "no-fallback", false, "fail if /v1/search returns 404 instead of falling back to /v1/nodes")

	return c
}

// clientFilter is the substring filter used when /v1/search isn't
// deployed and we have to scan /v1/nodes ourselves. Mimics the
// documented full-text fields from spec §4.1: name + description + tags.
func clientFilter(items []registry.NodeListItem, query string) []registry.NodeListItem {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return items
	}
	var out []registry.NodeListItem
	for _, n := range items {
		if strings.Contains(strings.ToLower(n.Ref), q) ||
			strings.Contains(strings.ToLower(n.Name), q) ||
			strings.Contains(strings.ToLower(n.DisplayName), q) ||
			strings.Contains(strings.ToLower(n.Description), q) {
			out = append(out, n)
			continue
		}
		for _, tag := range n.Tags {
			if strings.Contains(strings.ToLower(tag), q) {
				out = append(out, n)
				break
			}
		}
	}
	return out
}

func printSearchTable(out io.Writer, res *registry.NodeListResponse, query string) error {
	if res == nil || len(res.Items) == 0 {
		fmt.Fprintf(out, "no nodes match %q\n", query)
		return nil
	}
	const descCol = 60
	// Compute ref column width so columns line up.
	refW := len("REF")
	verW := len("VERSION")
	for _, n := range res.Items {
		if l := len(n.Ref); l > refW {
			refW = l
		}
		if l := len(n.LatestVersion); l > verW {
			verW = l
		}
	}
	if refW > 40 {
		refW = 40
	}
	if verW > 12 {
		verW = 12
	}

	fmt.Fprintf(out, "%-*s  %-*s  %s\n", refW, "REF", verW, "VERSION", "DESCRIPTION")
	for _, n := range res.Items {
		desc := truncate(n.Description, descCol)
		fmt.Fprintf(out, "%-*s  %-*s  %s\n", refW, truncate(n.Ref, refW), verW, truncate(n.LatestVersion, verW), desc)
	}
	if res.Pagination.NextCursor != "" {
		fmt.Fprintf(out, "\n— more results available; pagination cursor: %s\n", res.Pagination.NextCursor)
	}
	return nil
}

func truncate(s string, max int) string {
	if max <= 0 {
		return ""
	}
	if len(s) <= max {
		return s
	}
	if max <= 1 {
		return s[:max]
	}
	return s[:max-1] + "…"
}

func printJSON(out io.Writer, v any) error {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return NewExit(1, "encode JSON: %s", err.Error())
	}
	return nil
}
