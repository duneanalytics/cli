package output

import (
	"encoding/json"
	"fmt"

	"github.com/duneanalytics/duneapi-client-go/models"
	"github.com/spf13/cobra"
)

// DisplayResults renders a ResultsResponse as JSON or table based on cmd flags.
func DisplayResults(cmd *cobra.Command, resp *models.ResultsResponse) error {
	w := cmd.OutOrStdout()

	if FormatFromCmd(cmd) == FormatJSON {
		return PrintJSON(w, resp)
	}

	limit, _ := cmd.Flags().GetInt("limit")
	columns := resp.Result.Metadata.ColumnNames
	sourceRows := resp.Result.Rows
	totalRows := len(sourceRows)

	if limit > 0 && limit < totalRows {
		sourceRows = sourceRows[:limit]
	}
	rows := ResultRowsToStrings(sourceRows, columns)

	PrintTable(w, columns, rows)
	if limit > 0 && limit < totalRows {
		fmt.Fprintf(w, "\nShowing %d of %d rows\n", limit, totalRows)
	} else {
		fmt.Fprintf(w, "\n%d rows\n", totalRows)
	}
	return nil
}

// ResultRowsToStrings converts result rows to a string grid using column ordering.
func ResultRowsToStrings(rows []map[string]any, columns []string) [][]string {
	out := make([][]string, len(rows))
	for i, row := range rows {
		cells := make([]string, len(columns))
		for j, col := range columns {
			cells[j] = FormatValue(row[col])
		}
		out[i] = cells
	}
	return out
}

// FormatValue renders a decoded JSON value as text, with numbers written as in
// JSON output: 24123456, not the 2.4123456e+07 that %v prints for a float64.
func FormatValue(v any) string {
	return fmt.Sprintf("%v", jsonNumbers(v))
}

// jsonNumbers replaces every float64 in a decoded JSON value with its JSON text.
func jsonNumbers(v any) any {
	switch v := v.(type) {
	case float64:
		if b, err := json.Marshal(v); err == nil {
			return string(b)
		}
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = jsonNumbers(x)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[k] = jsonNumbers(x)
		}
		return out
	}
	return v
}
