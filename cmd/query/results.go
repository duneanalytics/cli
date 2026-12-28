package query

import (
	"fmt"
	"strconv"

	"github.com/duneanalytics/cli/cmdutil"
	"github.com/duneanalytics/cli/output"
	"github.com/spf13/cobra"
)

func newResultsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "results <query-id>",
		Short: "Show a saved query's latest stored result without running it",
		Long: `Show the rows of the latest completed run of a saved query's current SQL,
whoever started it (you, a schedule, or the API), and when that run happened.

This starts no execution and uses no execution credits, but the result can be
old: check "Executed at". When no run is stored for the current SQL, or the
stored result has expired, the command says so; run the query with
'dune query run <query-id>' to get a fresh result.

For a query with parameters, the stored run may have used other values than the
defaults. They are shown when they are the defaults or you started the run.

Dune withholds rows from enterprise datasets that are not available to AI tools;
the command then prints the reason and a dune.com link instead.

Examples:
  dune query results 12345
  dune query results 12345 --limit 1000 --offset 1000 -o json`,
		Args: cobra.ExactArgs(1),
		RunE: runResults,
	}
	cmd.Flags().Int("limit", 0, "maximum rows to return, up to 32000 (default 100)")
	cmd.Flags().Int("offset", 0, "rows to skip, for the next page")
	output.AddFormatFlag(cmd, "text")
	return cmd
}

// latestResult is what the Dune MCP's getLatestQueryResult tool returns.
type latestResult struct {
	executionResult
	QueryURL   string `json:"queryUrl"`
	ExecutedAt string `json:"executedAt"`
	Parameters []struct {
		Key   string `json:"key"`
		Value any    `json:"value"`
	} `json:"parameters"`
}

func runResults(cmd *cobra.Command, args []string) error {
	queryID, err := strconv.Atoi(args[0])
	if err != nil || queryID <= 0 {
		return fmt.Errorf("invalid query ID %q: must be a positive integer", args[0])
	}
	toolArgs := cmdutil.ToolArgs(cmd, map[string]string{"limit": "limit", "offset": "offset"})
	toolArgs["query_id"] = queryID

	var res latestResult
	raw, err := cmdutil.CallTool(cmd, "getLatestQueryResult", toolArgs, &res)
	if err != nil {
		return err
	}
	w := cmd.OutOrStdout()
	if output.FormatFromCmd(cmd) == output.FormatJSON {
		// A failed stored run still fails the command, so scripts see it.
		if err := output.PrintRawJSON(w, raw); err != nil {
			return err
		}
		return res.Err()
	}
	if err := res.Err(); err != nil {
		return err
	}
	// No stored run: the tool returns only the query and a notice.
	if res.State == "" {
		fmt.Fprintf(w, "%s\n%s\n", res.Notice, res.QueryURL)
		return nil
	}
	fmt.Fprintf(w, "Query:       %s\n", res.QueryURL)
	if res.ExecutedAt != "" {
		fmt.Fprintf(w, "Executed at: %s\n", res.ExecutedAt)
	}
	for _, p := range res.Parameters {
		fmt.Fprintf(w, "Parameter:   %s = %s\n", p.Key, output.FormatValue(p.Value))
	}
	fmt.Fprintln(w)
	printExecutionResult(w, res.executionResult)
	return nil
}
