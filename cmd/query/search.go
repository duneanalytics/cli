package query

import (
	"fmt"

	"github.com/duneanalytics/cli/cmdutil"
	"github.com/duneanalytics/cli/output"
	"github.com/spf13/cobra"
)

func newSearchCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "search",
		Short: "Find saved Dune queries by name, or list your own",
		Long: "Find saved queries whose name contains the given text (not case-sensitive), to get\n" +
			"a query ID to run, edit, or chart. Results include public queries and the private\n" +
			"queries you or your team can access; --owned-only keeps only the ones the API key's\n" +
			"user or team owns, and --folder-id keeps only the queries in a folder or its\n" +
			"subfolders.\n\n" +
			"Without --query, lists the queries the API key's user or team owns, newest first;\n" +
			"--owned-only then changes nothing.\n\n" +
			"Examples:\n" +
			"  dune query search\n" +
			"  dune query search --query \"dex volume\"\n" +
			"  dune query search --query stablecoin --owned-only --limit 50 -o json\n" +
			"  dune query search --query volume --folder-id <folder-id>",
		Args: cobra.NoArgs,
		RunE: runSearch,
	}
	cmd.Flags().String("query", "", "text to find in the query name; omit to list your own queries, newest first")
	cmd.Flags().Bool("owned-only", false, "only return queries owned by the API key's user or team")
	cmd.Flags().String("folder-id", "", "only return queries in this folder or its subfolders (see 'dune folder list')")
	cmd.Flags().Int("limit", 20, "maximum number of queries to return (1-50)")
	output.AddFormatFlag(cmd, "text")
	return cmd
}

func runSearch(cmd *cobra.Command, _ []string) error {
	args := cmdutil.ToolArgs(cmd, map[string]string{"query": "search_string", "folder-id": "folder_id", "limit": "limit"})
	if owned, _ := cmd.Flags().GetBool("owned-only"); owned {
		args["scope"] = "owned_only"
	}
	var res struct {
		Results []struct {
			QueryID int    `json:"query_id"`
			Name    string `json:"name"`
			Owner   struct {
				Handle string `json:"handle"`
			} `json:"owner"`
		} `json:"results"`
	}
	raw, err := cmdutil.CallTool(cmd, "searchDuneQueries", args, &res)
	if err != nil {
		return err
	}
	w := cmd.OutOrStdout()
	if output.FormatFromCmd(cmd) == output.FormatJSON {
		return output.PrintRawJSON(w, raw)
	}
	if len(res.Results) == 0 {
		fmt.Fprintln(w, "No queries found.")
		return nil
	}
	rows := make([][]string, len(res.Results))
	for i, r := range res.Results {
		rows[i] = []string{fmt.Sprintf("%d", r.QueryID), r.Name, r.Owner.Handle}
	}
	output.PrintTable(w, []string{"QUERY_ID", "NAME", "OWNER"}, rows)
	return nil
}
