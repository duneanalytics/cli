package usage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/duneanalytics/cli/cmdutil"
	"github.com/duneanalytics/cli/output"
	"github.com/duneanalytics/duneapi-client-go/models"
	"github.com/spf13/cobra"
)

// NewUsageCmd returns the top-level "usage" command.
func NewUsageCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "usage",
		Short: "Show credit and resource usage for the authenticated Dune account",
		Long: "Show current-period credit usage, storage consumption, and billing period\n" +
			"boundaries for the authenticated user or team.\n\n" +
			"Displays:\n" +
			"  - Private queries and dashboards count\n" +
			"  - Storage bytes used vs. allowed\n" +
			"  - Credits used and included per billing period\n\n" +
			"Optionally filter by date range with --start-date and --end-date.\n\n" +
			"--group-by breaks the credits down by " + strings.Join(usageGroups, ", ") + ",\n" +
			"as in Usage > Activity on dune.com, and lists the costliest records. It covers the\n" +
			"current billing period, or --start-date to --end-date (UTC days, both included),\n" +
			"for at most 92 days.\n\n" +
			"Examples:\n" +
			"  dune usage\n" +
			"  dune usage --start-date 2025-01-01 --end-date 2025-06-01\n" +
			"  dune usage --group-by query --limit 20\n" +
			"  dune usage --group-by product,user --start-date 2026-11-01 --end-date 2026-11-30\n" +
			"  dune usage --output json",
		RunE: runUsage,
	}

	cmd.Flags().String("start-date", "", "filter usage from this date (YYYY-MM-DD format)")
	cmd.Flags().String("end-date", "", "filter usage up to this date (YYYY-MM-DD format)")
	cmd.Flags().StringSlice("group-by", nil, "break credits down by "+strings.Join(usageGroups, ", ")+" (comma-separated)")
	cmd.Flags().Int("limit", 0, "rows per breakdown and costliest records to list, 1-50 (default 10); needs --group-by")
	output.AddFormatFlag(cmd, "text")

	return cmd
}

func runUsage(cmd *cobra.Command, _ []string) error {
	client := cmdutil.ClientFromCmd(cmd)

	startDate, _ := cmd.Flags().GetString("start-date")
	endDate, _ := cmd.Flags().GetString("end-date")

	if err := validateDateFlag(startDate, "start-date"); err != nil {
		return err
	}
	if err := validateDateFlag(endDate, "end-date"); err != nil {
		return err
	}
	groupBy, _ := cmd.Flags().GetStringSlice("group-by")
	if cmd.Flags().Changed("limit") && len(groupBy) == 0 {
		return errors.New("--limit needs --group-by")
	}
	for i, g := range groupBy {
		// pflag keeps the space in "query, user".
		g = strings.TrimSpace(g)
		groupBy[i] = g
		if !slices.Contains(usageGroups, g) {
			return fmt.Errorf("invalid --group-by %q: use %s", g, strings.Join(usageGroups, ", "))
		}
	}

	var (
		resp *models.UsageResponse
		err  error
	)
	if startDate != "" || endDate != "" {
		resp, err = client.GetUsageForDates(startDate, endDate)
	} else {
		resp, err = client.GetUsage()
	}
	if err != nil {
		return err
	}
	// The REST API has no breakdown; the MCP tool getUsage does.
	var (
		bd  *breakdown
		raw json.RawMessage
	)
	if len(groupBy) > 0 {
		args := cmdutil.ToolArgs(cmd, map[string]string{"start-date": "start", "end-date": "end", "limit": "limit"})
		args["group_by"] = groupBy
		// A missing or null breakdown leaves bd nil: the plain summary prints.
		var res struct {
			Breakdown *breakdown `json:"breakdown"`
		}
		var err error
		if raw, err = cmdutil.CallTool(cmd, "getUsage", args, &res); err != nil {
			return err
		}
		bd = res.Breakdown
	}

	w := cmd.OutOrStdout()
	switch output.FormatFromCmd(cmd) {
	case output.FormatJSON:
		if bd == nil {
			return output.PrintJSON(w, resp)
		}
		// The MCP's camelCase keys, renamed to match the REST fields beside them.
		var tree struct {
			Breakdown any `json:"breakdown"`
		}
		if err := json.Unmarshal(raw, &tree); err != nil {
			return err
		}
		return output.PrintJSON(w, struct {
			*models.UsageResponse
			Breakdown any `json:"breakdown"`
		}{resp, snakeKeys(tree.Breakdown)})
	default:
		fmt.Fprintf(w, "Private Queries:      %d\n", resp.PrivateQueries)
		fmt.Fprintf(w, "Private Dashboards:   %d\n", resp.PrivateDashboards)
		fmt.Fprintf(w, "Storage Used:         %s / %s\n",
			output.FormatBytes(resp.BytesUsed), output.FormatBytes(resp.BytesAllowed))

		if len(resp.BillingPeriods) > 0 {
			fmt.Fprintln(w)
			columns := []string{"START DATE", "END DATE", "CREDITS USED", "CREDITS INCLUDED"}
			rows := make([][]string, len(resp.BillingPeriods))
			for i, bp := range resp.BillingPeriods {
				rows[i] = []string{
					bp.StartDate,
					bp.EndDate,
					fmt.Sprintf("%.2f", bp.CreditsUsed),
					fmt.Sprintf("%d", bp.CreditsIncluded),
				}
			}
			output.PrintTable(w, columns, rows)
		}
		if bd != nil {
			printBreakdown(w, bd)
		}
		return nil
	}
}

// usageGroups are the group_by values the Dune MCP's getUsage accepts.
var usageGroups = []string{"record_type", "product", "user", "query", "day"}

// snakeKeys renames every object key in a decoded JSON value with snakeCase.
func snakeKeys(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[snakeCase(k)] = snakeKeys(x)
		}
		return out
	case []any:
		for i, x := range v {
			v[i] = snakeKeys(x)
		}
	}
	return v
}

// breakdown is the breakdown the Dune MCP's getUsage returns for group_by.
type breakdown struct {
	PeriodStart          string          `json:"periodStart"`
	PeriodEnd            string          `json:"periodEnd"`
	TotalCredits         float64         `json:"totalCredits"`
	RecordCount          int64           `json:"recordCount"`
	ByRecordType         []spend         `json:"byRecordType,omitempty"`
	ByProduct            []spend         `json:"byProduct,omitempty"`
	ByUser               []spend         `json:"byUser,omitempty"`
	ByQuery              []spend         `json:"byQuery,omitempty"`
	ByDay                []spend         `json:"byDay,omitempty"`
	MostExpensiveRecords []expensiveItem `json:"mostExpensiveRecords"`
}

type usageUser struct {
	ID     int64   `json:"id"`
	Handle *string `json:"handle"`
}

// spend is one row of a breakdown; only the field of its group is set.
type spend struct {
	RecordType *string    `json:"recordType,omitempty"`
	Product    *string    `json:"product,omitempty"`
	User       *usageUser `json:"user,omitempty"`
	QueryID    *int64     `json:"queryId,omitempty"`
	QueryName  *string    `json:"queryName,omitempty"`
	Date       string     `json:"date,omitempty"`
	Credits    float64    `json:"credits"`
	Records    int64      `json:"records"`
}

type expensiveItem struct {
	Timestamp   string     `json:"timestamp"`
	RecordType  *string    `json:"recordType"`
	Product     *string    `json:"product"`
	Credits     float64    `json:"credits"`
	User        *usageUser `json:"user"`
	QueryID     *int64     `json:"queryId"`
	QueryName   *string    `json:"queryName"`
	ExecutionID *string    `json:"executionId"`
}

func printBreakdown(w io.Writer, b *breakdown) {
	fmt.Fprintf(w, "\nCredits from %s to %s UTC: %.2f in %d records\n",
		formatMinute(b.PeriodStart), formatMinute(b.PeriodEnd), b.TotalCredits, b.RecordCount)
	groups := []struct {
		title string
		rows  []spend
		key   func(spend) []string
		cols  []string
	}{
		{"record type", b.ByRecordType, func(s spend) []string { return []string{orDash(s.RecordType)} }, []string{"RECORD TYPE"}},
		{"product", b.ByProduct, func(s spend) []string { return []string{orDash(s.Product)} }, []string{"PRODUCT"}},
		{"user", b.ByUser, func(s spend) []string { return []string{userName(s.User)} }, []string{"USER"}},
		{"query", b.ByQuery, func(s spend) []string { return []string{idOrDash(s.QueryID), orDash(s.QueryName)} }, []string{"QUERY ID", "QUERY"}},
		{"day", b.ByDay, func(s spend) []string { return []string{s.Date} }, []string{"DAY"}},
	}
	for _, g := range groups {
		if g.rows == nil {
			continue
		}
		fmt.Fprintf(w, "\nBy %s:\n", g.title)
		rows := make([][]string, len(g.rows))
		for i, s := range g.rows {
			rows[i] = append(g.key(s), fmt.Sprintf("%.2f", s.Credits), fmt.Sprintf("%d", s.Records))
		}
		output.PrintTable(w, append(g.cols, "CREDITS", "RECORDS"), rows)
	}
	if len(b.MostExpensiveRecords) > 0 {
		fmt.Fprintln(w, "\nCostliest records:")
		rows := make([][]string, len(b.MostExpensiveRecords))
		for i, r := range b.MostExpensiveRecords {
			rows[i] = []string{formatMinute(r.Timestamp), orDash(r.Product), orDash(r.RecordType), fmt.Sprintf("%.2f", r.Credits),
				userName(r.User), idOrDash(r.QueryID), orDash(r.ExecutionID)}
		}
		output.PrintTable(w, []string{"TIME (UTC)", "PRODUCT", "RECORD TYPE", "CREDITS", "USER", "QUERY ID", "EXECUTION ID"}, rows)
	}
}

// formatMinute shows an ISO timestamp to the minute. The period end is exclusive, so
// --end-date 2026-11-30 shows as 2026-12-01 00:00.
func formatMinute(ts string) string {
	ts = strings.Replace(ts, "T", " ", 1)
	if len(ts) > 16 {
		return ts[:16]
	}
	return ts
}

func orDash(s *string) string {
	if s == nil {
		return "-"
	}
	return *s
}

func idOrDash(n *int64) string {
	if n == nil {
		return "-"
	}
	return fmt.Sprintf("%d", *n)
}

// userName is the user's handle; system records, such as storage, have none.
func userName(u *usageUser) string {
	if u == nil {
		return "system"
	}
	if u.Handle == nil {
		return fmt.Sprintf("user %d", u.ID)
	}
	return *u.Handle
}

func validateDateFlag(value, name string) error {
	if value == "" {
		return nil
	}
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return fmt.Errorf("invalid --%s: expected YYYY-MM-DD format", name)
	}
	return nil
}

// snakeCase turns a camelCase key into snake_case, e.g. mostExpensiveRecords to
// most_expensive_records. It assumes no acronyms: queryID would become
// query_i_d. Every key getUsage's breakdown sends today is plain camelCase.
func snakeCase(k string) string {
	var b strings.Builder
	for i, r := range k {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}
