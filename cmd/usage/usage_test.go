package usage_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/duneanalytics/cli/cmd/usage"
	"github.com/duneanalytics/cli/cmdutil"
	"github.com/duneanalytics/cli/dunemcp/dunemcptest"
	"github.com/duneanalytics/duneapi-client-go/dune"
	"github.com/duneanalytics/duneapi-client-go/models"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockClient struct {
	dune.DuneClient
	getUsageFn         func() (*models.UsageResponse, error)
	getUsageForDatesFn func(string, string) (*models.UsageResponse, error)
}

func (m *mockClient) GetUsage() (*models.UsageResponse, error) {
	return m.getUsageFn()
}

func (m *mockClient) GetUsageForDates(start, end string) (*models.UsageResponse, error) {
	return m.getUsageForDatesFn(start, end)
}

func newTestRoot(mock dune.DuneClient) (*cobra.Command, *bytes.Buffer) {
	root := &cobra.Command{
		Use: "dune",
		PersistentPreRun: func(cmd *cobra.Command, _ []string) {
			cmdutil.SetClient(cmd, mock)
		},
	}
	root.SetContext(context.Background())
	root.AddCommand(usage.NewUsageCmd())

	var buf bytes.Buffer
	root.SetOut(&buf)

	return root, &buf
}

func sampleUsageResponse() *models.UsageResponse {
	return &models.UsageResponse{
		PrivateQueries:    5,
		PrivateDashboards: 2,
		BytesUsed:         1288490188, // ~1.2 GB
		BytesAllowed:      10737418240,
		BillingPeriods: []models.BillingPeriod{
			{
				StartDate:       "2025-03-01",
				EndDate:         "2025-04-01",
				CreditsUsed:     450,
				CreditsIncluded: 1000,
			},
		},
	}
}

func TestUsageTextOutput(t *testing.T) {
	mock := &mockClient{
		getUsageFn: func() (*models.UsageResponse, error) {
			return sampleUsageResponse(), nil
		},
	}

	root, buf := newTestRoot(mock)
	root.SetArgs([]string{"usage"})
	require.NoError(t, root.Execute())

	out := buf.String()
	assert.Contains(t, out, "Private Queries:      5")
	assert.Contains(t, out, "Private Dashboards:   2")
	assert.Contains(t, out, "1.2 GB")
	assert.Contains(t, out, "10.0 GB")
	assert.Contains(t, out, "2025-03-01")
	assert.Contains(t, out, "450.00")
	assert.Contains(t, out, "1000")
}

func TestUsageJSONOutput(t *testing.T) {
	mock := &mockClient{
		getUsageFn: func() (*models.UsageResponse, error) {
			return sampleUsageResponse(), nil
		},
	}

	root, buf := newTestRoot(mock)
	root.SetArgs([]string{"usage", "-o", "json"})
	require.NoError(t, root.Execute())

	var got models.UsageResponse
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.Equal(t, 5, got.PrivateQueries)
	assert.Equal(t, 2, got.PrivateDashboards)
	assert.Len(t, got.BillingPeriods, 1)
	assert.Equal(t, float64(450), got.BillingPeriods[0].CreditsUsed)
}

func TestUsageAPIError(t *testing.T) {
	mock := &mockClient{
		getUsageFn: func() (*models.UsageResponse, error) {
			return nil, errors.New("api: unauthorized")
		},
	}

	root, _ := newTestRoot(mock)
	root.SetArgs([]string{"usage"})
	err := root.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "api: unauthorized")
}

func TestUsageWithDateFlags(t *testing.T) {
	var gotStart, gotEnd string
	mock := &mockClient{
		getUsageForDatesFn: func(start, end string) (*models.UsageResponse, error) {
			gotStart = start
			gotEnd = end
			return sampleUsageResponse(), nil
		},
	}

	root, _ := newTestRoot(mock)
	root.SetArgs([]string{"usage", "--start-date", "2025-01-01", "--end-date", "2025-02-01"})
	require.NoError(t, root.Execute())
	assert.Equal(t, "2025-01-01", gotStart)
	assert.Equal(t, "2025-02-01", gotEnd)
}

func TestUsageWithOnlyStartDate(t *testing.T) {
	var called bool
	mock := &mockClient{
		getUsageForDatesFn: func(start, end string) (*models.UsageResponse, error) {
			called = true
			assert.Equal(t, "2025-01-01", start)
			assert.Equal(t, "", end)
			return sampleUsageResponse(), nil
		},
	}

	root, _ := newTestRoot(mock)
	root.SetArgs([]string{"usage", "--start-date", "2025-01-01"})
	require.NoError(t, root.Execute())
	assert.True(t, called)
}

func TestUsageInvalidDateFormat(t *testing.T) {
	root, _ := newTestRoot(&mockClient{})
	root.SetArgs([]string{"usage", "--start-date", "not-a-date"})
	err := root.Execute()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid --start-date")
}

// getUsage's group_by breakdown (core#8583) has no REST endpoint.
const breakdownResult = `{"creditsUsed":450,"breakdown":{"periodStart":"2026-11-01T00:00:00.000Z",
	"periodEnd":"2026-12-01T00:00:00.000Z","totalCredits":450.5,"recordCount":12,
	"byQuery":[{"queryId":4700,"queryName":"DEX Volume","credits":400,"records":10},
	           {"queryId":null,"queryName":null,"credits":50.5,"records":2}],
	"mostExpensiveRecords":[{"timestamp":"2026-11-07T20:29:04.586Z","recordType":"Query Run","product":"API",
	  "credits":120,"user":{"id":7,"handle":"hagaetc"},"queryId":4700,"queryName":"DEX Volume","executionId":"01ABC"}]}}`

func runBreakdown(t *testing.T, fake *dunemcptest.Fake, args ...string) (string, error) {
	t.Helper()
	mock := &mockClient{
		getUsageFn:         func() (*models.UsageResponse, error) { return sampleUsageResponse(), nil },
		getUsageForDatesFn: func(string, string) (*models.UsageResponse, error) { return sampleUsageResponse(), nil },
	}
	root, buf := newTestRoot(mock)
	root.PersistentPreRun = func(cmd *cobra.Command, _ []string) {
		cmdutil.SetClient(cmd, mock)
		cmdutil.SetMCP(cmd, fake)
	}
	root.SetArgs(append([]string{"usage"}, args...))
	err := root.Execute()
	return buf.String(), err
}

func TestUsageGroupByShowsTheBreakdown(t *testing.T) {
	fake := &dunemcptest.Fake{Results: map[string]string{"getUsage": breakdownResult}}
	out, err := runBreakdown(t, fake, "--group-by", "query", "--limit", "5",
		"--start-date", "2026-11-01", "--end-date", "2026-11-30")
	require.NoError(t, err)

	assert.Equal(t, "getUsage", fake.Last().Tool)
	assert.JSONEq(t, `{"group_by":["query"],"limit":5,"start":"2026-11-01","end":"2026-11-30"}`, fake.Last().Args)
	assert.Contains(t, out, "Private Queries:      5") // the REST summary stays
	assert.Contains(t, out, "Credits from 2026-11-01 00:00 to 2026-12-01 00:00 UTC: 450.50 in 12 records")
	assert.Regexp(t, `4700\s+DEX Volume\s+400.00\s+10`, out)
	assert.Regexp(t, `\n-\s+-\s+50.50\s+2`, out)
	assert.Regexp(t, `2026-11-07 20:29\s+API\s+Query Run\s+120.00\s+hagaetc\s+4700\s+01ABC`, out)
}

func TestUsageGroupByJSONAddsTheBreakdown(t *testing.T) {
	fake := &dunemcptest.Fake{Results: map[string]string{"getUsage": breakdownResult}}
	out, err := runBreakdown(t, fake, "--group-by", "query,day", "-o", "json")
	require.NoError(t, err)
	assert.JSONEq(t, `{"group_by":["query","day"]}`, fake.Last().Args)

	var got map[string]any
	require.NoError(t, json.Unmarshal([]byte(out), &got))
	assert.EqualValues(t, 5, got["private_queries"])
	// snake_case like the REST fields beside it, at every level.
	b := got["breakdown"].(map[string]any)
	assert.EqualValues(t, 450.5, b["total_credits"])
	assert.NotContains(t, b, "totalCredits")
	require.Len(t, b["by_query"], 2)
	assert.EqualValues(t, 4700, b["by_query"].([]any)[0].(map[string]any)["query_id"])
	assert.Equal(t, "01ABC", b["most_expensive_records"].([]any)[0].(map[string]any)["execution_id"])
}

func TestUsageWithoutGroupByDoesNotCallTheMCP(t *testing.T) {
	fake := &dunemcptest.Fake{}
	_, err := runBreakdown(t, fake)
	require.NoError(t, err)
	assert.Empty(t, fake.Calls)

	_, err = runBreakdown(t, fake, "--limit", "5")
	assert.EqualError(t, err, "--limit needs --group-by")
}

func TestUsageGroupByPrintsEveryGroup(t *testing.T) {
	fake := &dunemcptest.Fake{Results: map[string]string{"getUsage": `{"breakdown":{
		"periodStart":"2026-11-01T00:00:00.000Z","periodEnd":"2026-12-01T00:00:00.000Z","totalCredits":30,"recordCount":3,
		"byRecordType":[{"recordType":"Storage","credits":5,"records":1}],
		"byProduct":[{"product":null,"credits":5,"records":1}],
		"byUser":[{"user":null,"credits":5,"records":1},{"user":{"id":9,"handle":null},"credits":25,"records":2}],
		"byDay":[{"date":"2026-11-02","credits":30,"records":3}],
		"mostExpensiveRecords":[]}}`}}
	out, err := runBreakdown(t, fake, "--group-by", "record_type,product,user,day")
	require.NoError(t, err)

	assert.Regexp(t, `By record type:\nRECORD TYPE\s+CREDITS\s+RECORDS\nStorage\s+5.00\s+1`, out)
	assert.Regexp(t, `By product:\nPRODUCT\s+CREDITS\s+RECORDS\n-\s+5.00\s+1`, out)
	// A system record has no user; a user without a handle shows by ID.
	assert.Regexp(t, `By user:\nUSER\s+CREDITS\s+RECORDS\nsystem\s+5.00\s+1\nuser 9\s+25.00\s+2`, out)
	assert.Regexp(t, `By day:\nDAY\s+CREDITS\s+RECORDS\n2026-11-02\s+30.00\s+3`, out)
	assert.NotContains(t, out, "By query:")
	assert.NotContains(t, out, "Costliest records:")
}

func TestUsageRejectsAnUnknownGroup(t *testing.T) {
	fake := &dunemcptest.Fake{}
	_, err := runBreakdown(t, fake, "--group-by", "query,team")
	assert.EqualError(t, err, `invalid --group-by "team": use record_type, product, user, query, day`)
	assert.Empty(t, fake.Calls)
}

func TestUsageGroupByWithoutABreakdownPrintsTheSummary(t *testing.T) {
	for _, result := range []string{`{"creditsUsed":450}`, `{"creditsUsed":450,"breakdown":null}`} {
		fake := &dunemcptest.Fake{Results: map[string]string{"getUsage": result}}
		out, err := runBreakdown(t, fake, "--group-by", "query")
		require.NoError(t, err, result)
		assert.Contains(t, out, "Private Queries:      5", result)
		assert.NotContains(t, out, "Credits from", result)

		out, err = runBreakdown(t, fake, "--group-by", "query", "-o", "json")
		require.NoError(t, err, result)
		assert.NotContains(t, out, "breakdown", result)
	}
}

func TestUsageGroupByTrimsSpacesAfterCommas(t *testing.T) {
	fake := &dunemcptest.Fake{Results: map[string]string{"getUsage": breakdownResult}}
	_, err := runBreakdown(t, fake, "--group-by", "query, user")
	require.NoError(t, err)
	assert.JSONEq(t, `{"group_by":["query","user"]}`, fake.Last().Args)
}
