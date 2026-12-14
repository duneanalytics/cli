package dashboard_test

import (
	"bytes"
	"context"
	"net/http"
	"testing"

	"github.com/duneanalytics/cli/cmd/dashboard"
	"github.com/duneanalytics/cli/cmdutil"
	"github.com/duneanalytics/duneapi-client-go/dune"
	"github.com/duneanalytics/duneapi-client-go/models"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// atPrivateLimit answers like core#8454 for a flex team with no private
// dashboards left: a create without is_private fails and creates nothing.
type atPrivateLimit struct {
	dune.DuneClient
	requests []models.CreateDashboardRequest
}

func (c *atPrivateLimit) CreateDashboard(req models.CreateDashboardRequest) (*models.DashboardResponse, error) {
	c.requests = append(c.requests, req)
	if req.IsPrivate == nil {
		return nil, &dune.APIError{StatusCode: http.StatusPaymentRequired, Message: "The team has used all of its " +
			"private dashboards, so this dashboard would be public. Nothing was created. Tell the user it will be " +
			"public and ask whether that is OK; only if they agree, create it again with publicIfPrivateLimitReached: true."}
	}
	return &models.DashboardResponse{DashboardID: 42, DashboardURL: "https://dune.com/team/d"}, nil
}

func runCreate(client dune.DuneClient, args ...string) (string, error) {
	root := &cobra.Command{Use: "dune", PersistentPreRun: func(cmd *cobra.Command, _ []string) {
		cmdutil.SetClient(cmd, client)
	}}
	root.SetContext(context.Background())
	root.AddCommand(dashboard.NewDashboardCmd())
	var buf bytes.Buffer
	root.SetOut(&buf)
	root.SetArgs(append([]string{"dashboard", "create", "--name", "D"}, args...))
	err := root.Execute()
	return buf.String(), err
}

func TestCreateAtThePrivateLimit(t *testing.T) {
	client := &atPrivateLimit{}
	_, err := runCreate(client)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run the command again with --public-if-private-limit-reached")
	assert.NotContains(t, err.Error(), "publicIfPrivateLimitReached")
	// Not a billing problem, so no credits or upgrade hints.
	assert.Empty(t, cmdutil.PlanHint(err))
	assert.Len(t, client.requests, 1)

	client = &atPrivateLimit{}
	out, err := runCreate(client, "--public-if-private-limit-reached")
	require.NoError(t, err)
	assert.Equal(t, "Created dashboard 42\nhttps://dune.com/team/d\n", out)
	require.Len(t, client.requests, 2)
	require.NotNil(t, client.requests[1].IsPrivate)
	assert.False(t, *client.requests[1].IsPrivate)
}

func TestCreatePrivateAndPublicFallbackConflict(t *testing.T) {
	client := &atPrivateLimit{}
	_, err := runCreate(client, "--private", "--public-if-private-limit-reached")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "none of the others can be")
	assert.Empty(t, client.requests)
}
