package tableaumock_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/conductorone/baton-tableau/pkg/client"
	"github.com/conductorone/baton-tableau/pkg/tableaumock"
	"github.com/stretchr/testify/require"
)

func newClient(t *testing.T, srv *tableaumock.Server, cfg client.Config) *client.Client {
	t.Helper()
	cfg.SiteID = tableaumock.DefaultSiteContentURL
	cfg.BaseURLOverride = srv.BaseURL()
	c, err := client.New(context.Background(), cfg)
	require.NoError(t, err)
	return c
}

func TestClientSmokePAT(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	srv := tableaumock.New(t)
	c := newClient(t, srv, client.Config{PersonalAccessToken: &client.PersonalAccessToken{
		Name: tableaumock.DefaultPATName, Secret: tableaumock.DefaultPATSecret,
	}})
	admin, _ := srv.Store.UserByName(tableaumock.DefaultUsername)
	require.Equal(t, admin.ID, c.AuthenticatedUserID())

	site, _, err := c.GetSite(ctx)
	require.NoError(t, err)
	require.Equal(t, srv.Store.Site().ID, site.ID)
	require.NotNil(t, site.TierCreatorCapacity)

	users, next, _, err := c.GetUsers(ctx, "")
	require.NoError(t, err)
	require.Empty(t, next)
	require.Len(t, users, 7)

	count, _, err := c.CountUsers(ctx, client.WithFilter("siteRole:eq:Viewer"))
	require.NoError(t, err)
	require.EqualValues(t, 1, count)

	groups, _, _, err := c.GetGroups(ctx, "")
	require.NoError(t, err)
	require.Len(t, groups, 4)

	members, _, _, err := c.GetGroupUsers(ctx, srv.Store.AllUsersGroupID(), "")
	require.NoError(t, err)
	require.Len(t, members, 8)

	projects, _, _, err := c.GetProjects(ctx, "")
	require.NoError(t, err)
	require.Len(t, projects, 4)

	workbooks, _, _, err := c.GetWorkbooks(ctx, "", client.WithFilter("projectName:eq:Marketing"))
	require.NoError(t, err)
	require.Len(t, workbooks, 1)
	require.Equal(t, "Campaigns", workbooks[0].Name)

	views, _, err := c.GetWorkbookViews(ctx, workbooks[0].ID)
	require.NoError(t, err)
	require.Len(t, views, 2)

	wb, _, err := c.GetWorkbook(ctx, workbooks[0].ID)
	require.NoError(t, err)
	require.Equal(t, "false", wb.ShowTabs)

	finance, _ := srv.Store.ProjectByName("Finance")
	perms, _, err := c.GetProjectPermissions(ctx, finance.ID)
	require.NoError(t, err)
	require.Len(t, perms, 2)

	defaults, _, err := c.GetProjectDefaultWorkbookPermissions(ctx, finance.ID)
	require.NoError(t, err)
	require.Len(t, defaults, 1)
	require.Len(t, defaults[0].Capabilities.Capability, 2)

	wbPerms, _, err := c.GetWorkbookPermissions(ctx, workbooks[0].ID)
	require.NoError(t, err)
	require.Len(t, wbPerms, 2)

	funnel, _ := srv.Store.ViewByName("Funnel")
	viewPerms, _, err := c.GetViewPermissions(ctx, funnel.ID)
	require.NoError(t, err)
	require.Len(t, viewPerms, 2)

	idps, _, err := c.ListEnabledIdpConfigurations(ctx)
	require.NoError(t, err)
	require.Len(t, idps, 1)

	dave, _ := srv.Store.UserByName("dave@example.com")
	_, err = c.AddWorkbookPermission(ctx, workbooks[0].ID, dave.ID, "Read", "Allow")
	require.NoError(t, err)
	_, err = c.DeleteWorkbookPermission(ctx, workbooks[0].ID, dave.ID, "Read", "Allow")
	require.NoError(t, err)

	created, _, err := c.AddUserToSite(ctx, client.CreateUserRequest{Email: "smoke@example.com", SiteRole: "Viewer"})
	require.NoError(t, err)
	_, err = c.UpdateUserSiteRole(ctx, created.ID, "Explorer")
	require.NoError(t, err)
	got, _, err := c.GetUser(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, "Explorer", got.SiteRole)
	_, err = c.RemoveUserFromSite(ctx, created.ID)
	require.NoError(t, err)
	_, _, err = c.GetUser(ctx, created.ID)
	require.True(t, client.IsNotFoundError(err))
}

func TestClientSmokeConnectedApp(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	srv := tableaumock.New(t)
	c := newClient(t, srv, client.Config{ConnectedApp: &client.ConnectedApp{
		ClientID:    tableaumock.DefaultClientID,
		SecretID:    tableaumock.DefaultSecretID,
		SecretValue: tableaumock.DefaultSecretValue,
		Username:    tableaumock.DefaultUsername,
	}})

	_, _, _, err := c.GetUsers(ctx, "")
	require.NoError(t, err)
	_, _, _, err = c.GetGroups(ctx, "")
	require.NoError(t, err)
	_, _, _, err = c.GetProjects(ctx, "")
	require.NoError(t, err)

	_, _, err = c.ListIdpConfigurations(ctx)
	require.Error(t, err)

	reqs := srv.RequestsTo(http.MethodGet, "/sites/{site}/site-auth-configurations")
	require.Len(t, reqs, 1)
	require.Equal(t, http.StatusUnauthorized, reqs[0].Status)
	require.NotEmpty(t, reqs[0].Scopes)
}
