package output

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResultRowsToStrings(t *testing.T) {
	tests := []struct {
		name, value, want string
	}{
		{"block number", `24123456`, "24123456"},
		{"round number", `20000000`, "20000000"},
		{"negative", `-1766900000`, "-1766900000"},
		{"decimal", `1234567.89`, "1234567.89"},
		{"small decimal", `0.00001234`, "0.00001234"},
		{"beyond 1e21, as in JSON output", `1e21`, "1e+21"},
		{"array", `[24123456, "a"]`, "[24123456 a]"},
		{"nested object", `{"b": [{"n": 24123456}], "a": 1}`, "map[a:1 b:[map[n:24123456]]]"},
		{"zero", `0`, "0"},
		{"string", `"24123456"`, "24123456"},
		{"empty string", `""`, ""},
		{"bool", `true`, "true"},
		{"null", `null`, "<nil>"},
		{"empty array", `[]`, "[]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Rows reach the table decoded from JSON, with every number a float64.
			var row map[string]any
			require.NoError(t, json.Unmarshal([]byte(`{"v": `+tt.value+`}`), &row))
			assert.Equal(t, [][]string{{tt.want}}, ResultRowsToStrings([]map[string]any{row}, []string{"v"}))
		})
	}
}
