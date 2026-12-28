package query_test

import (
	"testing"

	"github.com/duneanalytics/cli/dunemcp/dunemcptest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func runResults(fake *dunemcptest.Fake, args ...string) (string, error) {
	root, buf := newMCPRoot(fake)
	root.SetArgs(append([]string{"query", "results"}, args...))
	err := root.Execute()
	return buf.String(), err
}

func TestResultsShowsStoredRunWithItsAge(t *testing.T) {
	fake := &dunemcptest.Fake{Results: map[string]string{"getLatestQueryResult": `{"queryId":42,
		"queryUrl":"https://dune.com/queries/42","executedAt":"2026-11-29T08:00:00Z",
		"parameters":[{"key":"chain","value":"base"}],"executionId":"01E","state":"COMPLETED",
		"resultMetadata":{"columns":[{"name":"n"}],"totalRowCount":3},"data":{"rows":[{"n":7}]}}`}}
	out, err := runResults(fake, "42", "--limit", "1")
	require.NoError(t, err)
	// Only the flags the user set are sent, so the server's defaults apply to the rest.
	assert.JSONEq(t, `{"query_id":42,"limit":1}`, fake.Last().Args)
	assert.Contains(t, out, "Executed at: 2026-11-29T08:00:00Z")
	assert.Contains(t, out, "Parameter:   chain = base")
	assert.Contains(t, out, "1 of 3 rows")
}

func TestResultsPrintsLargeNumbersInFull(t *testing.T) {
	fake := &dunemcptest.Fake{Results: map[string]string{"getLatestQueryResult": `{"queryId":42,
		"queryUrl":"https://dune.com/queries/42","parameters":[{"key":"min_block","value":24000000}],
		"executionId":"01E","state":"COMPLETED","resultMetadata":{"columns":[{"name":"block_number"}],
		"totalRowCount":1},"data":{"rows":[{"block_number":24123456}]}}`}}
	out, err := runResults(fake, "42")
	require.NoError(t, err)
	assert.Contains(t, out, "Parameter:   min_block = 24000000\n")
	assert.Contains(t, out, "block_number\n24123456\n")
}

func TestResultsWithoutStoredRunPrintsTheNotice(t *testing.T) {
	fake := &dunemcptest.Fake{Results: map[string]string{"getLatestQueryResult": `{"queryId":42,
		"queryUrl":"https://dune.com/queries/42","notice":"This query has no stored result for its current SQL."}`}}
	out, err := runResults(fake, "42")
	require.NoError(t, err)
	assert.Equal(t, "This query has no stored result for its current SQL.\nhttps://dune.com/queries/42\n", out)
}

func TestResultsWithheldRowsShowTheNotice(t *testing.T) {
	fake := &dunemcptest.Fake{Results: map[string]string{"getLatestQueryResult": `{"queryId":42,
		"queryUrl":"https://dune.com/queries/42","executedAt":"2026-11-29T08:00:00Z","executionId":"01E",
		"state":"COMPLETED","notice":"Rows withheld: licensed dataset. See https://dune.com/queries/42"}`}}
	out, err := runResults(fake, "42")
	require.NoError(t, err)
	assert.Contains(t, out, "Rows withheld: licensed dataset")
	assert.NotContains(t, out, "0 of 0 rows")
}

func TestResultsFailedRunIsAnError(t *testing.T) {
	fake := &dunemcptest.Fake{Results: map[string]string{"getLatestQueryResult": `{"queryId":42,
		"executionId":"01E","state":"FAILED","errorMessage":"line 1: syntax error"}`}}
	_, err := runResults(fake, "42")
	assert.EqualError(t, err, "execution 01E failed: line 1: syntax error")

	// -o json prints the result and still fails, so scripts see the failure.
	out, err := runResults(fake, "42", "-o", "json")
	assert.EqualError(t, err, "execution 01E failed: line 1: syntax error")
	assert.Contains(t, out, `"state": "FAILED"`)
}

func TestResultsRejectsBadQueryID(t *testing.T) {
	fake := &dunemcptest.Fake{}
	_, err := runResults(fake, "abc")
	require.Error(t, err)
	assert.Empty(t, fake.Calls)
}
