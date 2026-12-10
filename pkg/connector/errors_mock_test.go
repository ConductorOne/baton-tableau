package connector

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	v2 "github.com/conductorone/baton-sdk/pb/c1/connector/v2"
	"github.com/conductorone/baton-sdk/pkg/annotations"
	"github.com/conductorone/baton-sdk/pkg/pagination"
	rs "github.com/conductorone/baton-sdk/pkg/types/resource"
	"github.com/conductorone/baton-tableau/pkg/client"
	"github.com/conductorone/baton-tableau/pkg/tableaumock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	listUsersPath       = "/sites/{site}/users"
	signinPath          = "/auth/signin"
	projectPermsPath    = "/sites/{site}/projects/{resource}/permissions"
	ghostID             = "00000000-0000-4000-8000-00000000dead"
	expiredTokenMessage = "Invalid authentication credentials were provided"
)

func pickRateLimit(t *testing.T, annos annotations.Annotations) *v2.RateLimitDescription {
	t.Helper()
	rl := &v2.RateLimitDescription{}
	found, err := annos.Pick(rl)
	require.NoError(t, err)
	require.True(t, found, "missing RateLimitDescription")
	return rl
}

func projectScopedUsersRoute() tableaumock.Route {
	return tableaumock.Route{
		Method:  http.MethodGet,
		Pattern: listUsersPath,
		Scope:   "tableau:projects:read",
		Handler: func(*tableaumock.Context) (int, any, error) {
			return http.StatusOK, map[string]any{
				"pagination": map[string]string{"pageNumber": "1", "pageSize": "100", "totalAvailable": "0"},
				"users":      map[string]any{"user": []any{}},
			}, nil
		},
	}
}

func siteParent(env *mockEnv) *v2.ResourceId {
	return mockSiteResource(env.srv).Id
}

func listUsersPage(env *mockEnv, token string) ([]*v2.Resource, *rs.SyncOpResults, error) {
	return newUserBuilder(env.client).List(context.Background(), siteParent(env), rs.SyncOpAttrs{PageToken: pagination.Token{Token: token}})
}

func TestMockSignInFailures(t *testing.T) {
	t.Parallel()
	pat := func(name, secret string) client.Config {
		return client.Config{PersonalAccessToken: &client.PersonalAccessToken{Name: name, Secret: secret}}
	}
	app := func(mutate func(a *client.ConnectedApp)) client.Config {
		cfg := connectedAppConfig()
		mutate(cfg.ConnectedApp)
		return cfg
	}
	tests := []struct {
		name string
		cfg  client.Config
		site string
		want []string
	}{
		{name: "bad pat secret", cfg: pat(tableaumock.DefaultPATName, "wrong"), want: []string{"HTTP 401", "personal access token you provided is invalid"}},
		{name: "unknown pat name", cfg: pat("nobody", tableaumock.DefaultPATSecret), want: []string{"HTTP 401", "invalid"}},
		{name: "empty pat secret", cfg: pat(tableaumock.DefaultPATName, ""), want: []string{"HTTP 401", "(16)"}},
		{name: "wrong site", cfg: patConfig(), site: "othersite", want: []string{"HTTP 401", "Error signing in to Tableau Server"}},
		{name: "bad jwt secret value", cfg: app(func(a *client.ConnectedApp) { a.SecretValue = "wrong-secret" }), want: []string{"HTTP 401", "(10084)"}},
		{name: "unknown jwt secret id", cfg: app(func(a *client.ConnectedApp) { a.SecretID = "unknown-secret-id" }), want: []string{"HTTP 401", "(10085)"}},
		{name: "wrong jwt client id", cfg: app(func(a *client.ConnectedApp) { a.ClientID = "other-client-id" }), want: []string{"HTTP 401", "(10089)"}},
		{name: "unknown jwt user", cfg: app(func(a *client.ConnectedApp) { a.Username = "ghost@example.com" }), want: []string{"HTTP 401", "(16)"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := newMockServer(t)
			cfg := tc.cfg
			cfg.SiteID = tableaumock.DefaultSiteContentURL
			if tc.site != "" {
				cfg.SiteID = tc.site
			}
			cfg.BaseURLOverride = srv.BaseURL()

			c, err := client.New(context.Background(), cfg)

			require.Nil(t, c)
			require.Error(t, err)
			for _, want := range tc.want {
				require.ErrorContains(t, err, want)
			}
			signins := srv.RequestsTo(http.MethodPost, signinPath)
			require.Len(t, signins, 1)
			require.Equal(t, http.StatusUnauthorized, signins[0].Status)
		})
	}
}

func TestMockSignInJWTClockSkew(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		offset time.Duration
		want   string
	}{
		{"assertion already expired", time.Hour, "(10084)"},
		{"assertion lifetime too long", -time.Hour, "(10096)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := newMockServer(t, tableaumock.WithClock(func() time.Time { return time.Now().Add(tc.offset) }))

			_, err := tryMockClient(srv, connectedAppConfig())

			require.ErrorContains(t, err, "HTTP 401")
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestMockSignInCredentialConfig(t *testing.T) {
	t.Parallel()
	both := patConfig()
	both.ConnectedApp = connectedAppConfig().ConnectedApp
	tests := []struct {
		name string
		cfg  client.Config
		want string
	}{
		{"both credentials", both, "both a personal access token and connected app"},
		{"no credentials", client.Config{}, "no credentials supplied"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := newMockServer(t)

			_, err := tryMockClient(srv, tc.cfg)

			require.ErrorContains(t, err, tc.want)
			require.Empty(t, srv.Requests())
		})
	}
}

func TestMockSessionExpiryMidSync(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		for i := range 150 {
			env.srv.Store.AddUser(tableaumock.User{Name: fmt.Sprintf("bulk%03d@example.com", i), FullName: "Bulk User", SiteRole: "Viewer"})
		}
		first, results, err := listUsersPage(env, "")
		require.NoError(t, err)
		require.Len(t, first, 100)
		require.NotEmpty(t, results.NextPageToken)

		env.srv.ExpireAllSessions()

		_, _, err = listUsersPage(env, results.NextPageToken)
		require.Error(t, err)
		require.Equal(t, codes.Unauthenticated, status.Code(err))
		require.ErrorContains(t, err, "401002")
		require.ErrorContains(t, err, expiredTokenMessage)
	})
}

func TestMockSessionExpiryIsNotRecovered(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()
		conn := env.connector()
		_, err := conn.Validate(ctx)
		require.NoError(t, err)
		env.srv.ResetRequests()

		env.srv.ExpireAllSessions()

		for range 3 {
			_, err = trySync(ctx, conn)
			require.Error(t, err)
			require.Equal(t, codes.Unauthenticated, status.Code(err))
			require.ErrorContains(t, err, "401002")
			_, err = conn.Validate(ctx)
			require.Error(t, err)
			require.Equal(t, codes.Unauthenticated, status.Code(err))
		}
		require.Empty(t, env.srv.RequestsTo(http.MethodPost, signinPath), "the client never signs in again after its token expires")

		fresh := &Connector{client: newMockClient(t, env.srv, env.auth.cfg)}
		_, err = trySync(ctx, fresh)
		require.NoError(t, err, "only a newly built client recovers")
	})
}

func TestMockSessionExpiryOnWrite(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()
		empty := groupPrincipal(t, env.srv, "Empty Group")
		dave := userPrincipal(t, env.srv, "dave@example.com")

		env.srv.ExpireAllSessions()

		_, err := newGroupBuilder(env.client).Grant(ctx, dave, memberEntitlementFor(empty))
		require.Equal(t, codes.Unauthenticated, status.Code(err))
		_, _, err = newLicenseBuilder(env.client).Grant(ctx, dave, testLicenseEntitlement(explorer))
		require.Equal(t, codes.Unauthenticated, status.Code(err))
		_, err = newProjectBuilder(env.client).Revoke(ctx, mockGrant(dave, permissionEntitlement(mockProjectResource(t, env.srv, "Marketing"), "View")))
		require.Equal(t, codes.Unauthenticated, status.Code(err))

		require.Empty(t, env.srv.Store.GroupMembers(empty.Id.Resource))
		require.Equal(t, "Unlicensed", storedRole(t, env, dave))
	})
}

func TestMockPATSessionReplacedBySecondSignIn(t *testing.T) {
	t.Parallel()
	env := newMockEnv(t, mockAuth{name: "pat", cfg: patConfig()})
	_, _, err := listUsersPage(env, "")
	require.NoError(t, err)

	other := newMockClient(t, env.srv, patConfig())

	_, _, err = listUsersPage(env, "")
	require.Equal(t, codes.Unauthenticated, status.Code(err), "a second sign-in with the same PAT invalidates the first session")
	_, _, _, err = other.GetUsers(context.Background(), "")
	require.NoError(t, err)
}

func TestMockTokenExpiryDoesNotAffectOtherClient(t *testing.T) {
	t.Parallel()
	srv := newMockServer(t)
	a := newMockClient(t, srv, connectedAppConfig())
	b := newMockClient(t, srv, connectedAppConfig())

	sessions := srv.Sessions()
	require.Len(t, sessions, 2)
	srv.ExpireToken(sessions[0].Token)

	_, _, _, errA := a.GetUsers(context.Background(), "")
	_, _, _, errB := b.GetUsers(context.Background(), "")
	require.Equal(t, 1, countErrors(errA, errB))
}

func countErrors(errs ...error) int {
	n := 0
	for _, err := range errs {
		if err != nil {
			n++
		}
	}
	return n
}

func TestMockConnectedAppScopeTooNarrow(t *testing.T) {
	t.Parallel()
	env := newMockEnv(t, mockAuth{name: "connected app", cfg: connectedAppConfig()})
	env.srv.Handle(projectScopedUsersRoute())

	_, err := env.connector().Validate(context.Background())
	require.NoError(t, err, "sign-in and unrelated calls still work")

	_, _, err = listUsersPage(env, "")
	require.Equal(t, codes.Unauthenticated, status.Code(err))
	require.ErrorContains(t, err, "401002")

	reqs := env.srv.RequestsTo(http.MethodGet, listUsersPath)
	require.Len(t, reqs, 1)
	require.Equal(t, http.StatusUnauthorized, reqs[0].Status)
	require.NotContains(t, reqs[0].Scopes, "tableau:projects:read")
}

func TestMockPATIsNotScopeRestricted(t *testing.T) {
	t.Parallel()
	env := newMockEnv(t, mockAuth{name: "pat", cfg: patConfig()})
	env.srv.Handle(projectScopedUsersRoute())

	_, _, err := listUsersPage(env, "")

	require.NoError(t, err)
}

func TestMockConnectedAppRefusedAtIDPDiscovery(t *testing.T) {
	t.Parallel()
	env := newMockEnv(t, mockAuth{name: "connected app", cfg: connectedAppConfig()})

	_, _, err := env.client.ListIdpConfigurations(context.Background())

	require.Equal(t, codes.Unauthenticated, status.Code(err))
	require.ErrorContains(t, err, "401002")
	_, _, _, err = env.client.GetUsers(context.Background(), "")
	require.NoError(t, err, "the refusal is specific to the endpoint, not the session")
}

func TestMockHTTPStatusMapping(t *testing.T) {
	t.Parallel()
	tests := []struct {
		status int
		code   codes.Code
	}{
		{http.StatusBadRequest, codes.InvalidArgument},
		{http.StatusForbidden, codes.PermissionDenied},
		{http.StatusNotFound, codes.NotFound},
		{http.StatusConflict, codes.AlreadyExists},
		{http.StatusInternalServerError, codes.Unavailable},
		{http.StatusBadGateway, codes.Unavailable},
		{http.StatusServiceUnavailable, codes.Unavailable},
		{http.StatusGatewayTimeout, codes.Unavailable},
	}
	for _, tc := range tests {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			t.Parallel()
			forEachAuth(t, func(t *testing.T, env *mockEnv) {
				env.srv.InjectFault(tableaumock.Fault{
					Method: http.MethodGet, Path: listUsersPath, Status: tc.status, Code: "999001", Summary: "Injected", Detail: "boom from tableau", Times: 1,
				})

				_, _, err := listUsersPage(env, "")

				require.Error(t, err)
				require.Equal(t, tc.code, status.Code(err))
				require.ErrorContains(t, err, "boom from tableau")
				require.ErrorContains(t, err, "999001")
				require.Equal(t, tc.status == http.StatusNotFound, client.IsNotFoundError(err))
				require.Len(t, env.srv.RequestsTo(http.MethodGet, listUsersPath), 1, "the client does not retry")

				_, _, err = listUsersPage(env, "")
				require.NoError(t, err, "the next call succeeds once the fault is spent")
			})
		})
	}
}

func TestMockRateLimited(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		env.srv.RateLimit(http.MethodGet, listUsersPath, 1, 30*time.Second)

		_, _, annos, err := env.client.GetUsers(context.Background(), "")

		require.Error(t, err)
		require.Equal(t, codes.Unavailable, status.Code(err))
		require.ErrorContains(t, err, "429")
		rl := pickRateLimit(t, annos)
		require.Equal(t, v2.RateLimitDescription_STATUS_OVERLIMIT, rl.GetStatus())
		require.Len(t, env.srv.RequestsTo(http.MethodGet, listUsersPath), 1)
	})
}

func TestMockRateLimitAnnotationOnSuccess(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		_, _, annos, err := env.client.GetUsers(context.Background(), "")

		require.NoError(t, err)
		pickRateLimit(t, annos)
	})
}

func TestMockSyncSurfacesMidSyncFailure(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		fault tableaumock.Fault
		want  string
	}{
		{"project permissions", tableaumock.Fault{Method: http.MethodGet, Path: projectPermsPath, Status: http.StatusInternalServerError}, "grants project:"},
		{"workbook permissions", tableaumock.Fault{Method: http.MethodGet, Path: "/sites/{site}/workbooks/{resource}/permissions", Status: http.StatusForbidden}, "grants workbook:"},
		{"view permissions", tableaumock.Fault{Method: http.MethodGet, Path: "/sites/{site}/views/{resource}/permissions", Status: http.StatusBadGateway}, "grants view:"},
		{"group members", tableaumock.Fault{Method: http.MethodGet, Path: "/sites/{site}/groups/{group}/users", Status: http.StatusServiceUnavailable}, "grants group:"},
		{"site", tableaumock.Fault{Method: http.MethodGet, Path: "/sites/{site}", Status: http.StatusInternalServerError}, "list site"},
		{"views of workbook", tableaumock.Fault{Method: http.MethodGet, Path: "/sites/{site}/workbooks/{workbook}/views", Status: http.StatusInternalServerError}, "list view"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			forEachAuth(t, func(t *testing.T, env *mockEnv) {
				env.srv.InjectFault(tc.fault)

				_, err := trySync(context.Background(), env.connector())

				require.Error(t, err)
				require.ErrorContains(t, err, tc.want)
			})
		})
	}
}

func TestMockLicenseSyncDegradesWhenSeatsUnavailable(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		env.srv.InjectFault(tableaumock.Fault{Method: http.MethodGet, Path: "/sites/{site}", Status: http.StatusInternalServerError, After: 0, Times: 1})

		licenses, _, err := newLicenseBuilder(env.client).List(context.Background(), nil, rs.SyncOpAttrs{})

		require.NoError(t, err)
		require.Len(t, licenses, 4)
		for _, lic := range licenses {
			trait, err := rs.GetLicenseProfileTrait(lic)
			require.NoError(t, err)
			require.Zero(t, trait.GetPurchasedSeats())
		}
	})
}

func TestMockNotFoundMapping(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()

		_, _, err := env.client.GetUser(ctx, ghostID)
		require.True(t, client.IsNotFoundError(err))
		require.ErrorContains(t, err, "404002")

		_, _, err = env.client.GetProjectPermissions(ctx, ghostID)
		require.True(t, client.IsNotFoundError(err))
		_, _, err = env.client.GetWorkbookPermissions(ctx, ghostID)
		require.True(t, client.IsNotFoundError(err))
		_, _, err = env.client.GetViewPermissions(ctx, ghostID)
		require.True(t, client.IsNotFoundError(err))
		_, _, _, err = env.client.GetGroupUsers(ctx, ghostID, "")
		require.True(t, client.IsNotFoundError(err))

		ghostProject := &v2.Resource{Id: &v2.ResourceId{ResourceType: resourceTypeProject.Id, Resource: ghostID}, DisplayName: "Ghost"}
		_, _, err = newProjectBuilder(env.client).Grants(ctx, ghostProject, rs.SyncOpAttrs{})
		require.Equal(t, codes.NotFound, status.Code(err))

		ghostWorkbook := &v2.Resource{Id: &v2.ResourceId{ResourceType: resourceTypeWorkbook.Id, Resource: ghostID}}
		_, _, err = newWorkbookBuilder(env.client).Grants(ctx, ghostWorkbook, rs.SyncOpAttrs{})
		require.Equal(t, codes.NotFound, status.Code(err))

		ghostView := &v2.Resource{
			Id:               &v2.ResourceId{ResourceType: resourceTypeView.Id, Resource: ghostID},
			ParentResourceId: &v2.ResourceId{ResourceType: resourceTypeWorkbook.Id, Resource: ghostID},
		}
		_, _, err = newViewBuilder(env.client).Grants(ctx, ghostView, rs.SyncOpAttrs{})
		require.Equal(t, codes.NotFound, status.Code(err))

		ghostGroup := &v2.Resource{Id: &v2.ResourceId{ResourceType: resourceTypeGroup.Id, Resource: ghostID}, DisplayName: "Ghost", Profile: nil}
		_, _, err = newGroupBuilder(env.client).Grants(ctx, ghostGroup, rs.SyncOpAttrs{})
		require.Error(t, err)
		require.ErrorContains(t, err, "group_id")
	})
}

func TestMockForbiddenOnWrites(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()
		env.srv.InjectFault(tableaumock.Fault{Status: http.StatusForbidden, Code: "403004", Summary: "Forbidden", Detail: "insufficient rights"})
		empty := groupPrincipal(t, env.srv, "Empty Group")
		dave := userPrincipal(t, env.srv, "dave@example.com")

		_, err := newGroupBuilder(env.client).Grant(ctx, dave, memberEntitlementFor(empty))
		require.Equal(t, codes.PermissionDenied, status.Code(err))
		require.ErrorContains(t, err, "insufficient rights")

		_, err = newWorkbookBuilder(env.client).Grant(ctx, dave, permissionEntitlement(mockWorkbookResource(t, env.srv, "Quarterly"), "View"))
		require.Equal(t, codes.PermissionDenied, status.Code(err))

		_, err = newUserBuilder(env.client).Delete(ctx, dave.Id)
		require.Equal(t, codes.PermissionDenied, status.Code(err))

		_, err = createAccount(t, env, map[string]any{"email": newAccountEmail, "siteRole": "Viewer", "withMFA": true})
		require.Equal(t, codes.PermissionDenied, status.Code(err))

		_, exists := env.srv.Store.User(dave.Id.Resource)
		require.True(t, exists)
	})
}
