package connector

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	v2 "github.com/conductorone/baton-sdk/pb/c1/connector/v2"
	"github.com/conductorone/baton-tableau/pkg/tableaumock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	newAccountEmail = "new.user@example.com"
	idpListPath     = "/sites/{site}/site-auth-configurations"
	usersPath       = "/sites/{site}/users"
)

func accountInfo(t *testing.T, profile map[string]any) *v2.AccountInfo {
	t.Helper()
	s, err := structpb.NewStruct(profile)
	require.NoError(t, err)
	return &v2.AccountInfo{Profile: s}
}

func createAccount(t *testing.T, env *mockEnv, profile map[string]any) (*v2.Resource, error) {
	t.Helper()
	resp, _, _, err := newUserBuilder(env.client).CreateAccount(context.Background(), accountInfo(t, profile), nil)
	if err != nil {
		return nil, err
	}
	success, ok := resp.(*v2.CreateAccountResponse_SuccessResult)
	require.True(t, ok)
	return success.Resource, nil
}

func storeIDP(t *testing.T, srv *tableaumock.Server, name string) tableaumock.IDP {
	t.Helper()
	for _, idp := range srv.Store.IDPs() {
		if idp.Name == name {
			return idp
		}
	}
	require.FailNow(t, "idp not found", name)
	return tableaumock.IDP{}
}

func createdUser(t *testing.T, env *mockEnv, res *v2.Resource) tableaumock.User {
	t.Helper()
	u, ok := env.srv.Store.User(res.Id.Resource)
	require.True(t, ok)
	return u
}

func createUserRequestBody(t *testing.T, env *mockEnv) map[string]any {
	t.Helper()
	reqs := env.srv.RequestsTo(http.MethodPost, usersPath)
	require.NotEmpty(t, reqs)
	var body map[string]map[string]any
	require.NoError(t, json.Unmarshal(reqs[len(reqs)-1].Body, &body))
	return body["user"]
}

func TestMockCreateAccount_IDPByName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		idpName     string
		wantIDP     string
		wantAuth    string
		wantCode    codes.Code
		wantMessage string
	}{
		{name: "saml by name", idpName: "Okta SAML", wantIDP: "Okta SAML", wantAuth: "SAML"},
		{name: "case insensitive", idpName: "okta saml", wantIDP: "Okta SAML", wantAuth: "SAML"},
		{name: "mfa config by name", idpName: "Tableau with MFA", wantIDP: "Tableau with MFA", wantAuth: "TableauIDWithMFA"},
		{name: "default config by name", idpName: "Tableau", wantIDP: "Tableau", wantAuth: "ServerDefault"},
		{name: "disabled config", idpName: "Legacy OIDC", wantCode: codes.InvalidArgument, wantMessage: "Available IDPs"},
		{name: "unknown config", idpName: "Nonexistent", wantCode: codes.InvalidArgument, wantMessage: "not found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			env := newMockEnv(t, mockAuth{name: "pat", cfg: patConfig()})

			res, err := createAccount(t, env, map[string]any{"email": newAccountEmail, "siteRole": "Viewer", "idpConfigurationName": tc.idpName})

			if tc.wantCode != codes.OK {
				require.Error(t, err)
				require.Equal(t, tc.wantCode, status.Code(err))
				require.ErrorContains(t, err, tc.wantMessage)
				_, exists := env.srv.Store.UserByName(newAccountEmail)
				require.False(t, exists)
				return
			}
			require.NoError(t, err)
			user := createdUser(t, env, res)
			require.Equal(t, newAccountEmail, user.Name)
			require.Equal(t, "Viewer", user.SiteRole)
			require.Equal(t, tc.wantAuth, user.AuthSetting)
			require.Equal(t, storeIDP(t, env.srv, tc.wantIDP).ID, user.IdpConfigurationID)
			require.Equal(t, storeIDP(t, env.srv, tc.wantIDP).ID, createUserRequestBody(t, env)["idpConfigurationId"])
		})
	}
}

func TestMockCreateAccount_SingleEnabledIDP(t *testing.T) {
	t.Parallel()
	env := newMockEnv(t, mockAuth{name: "pat", cfg: patConfig()})

	res, err := createAccount(t, env, map[string]any{"email": newAccountEmail, "siteRole": "Explorer"})

	require.NoError(t, err)
	user := createdUser(t, env, res)
	require.Equal(t, "SAML", user.AuthSetting)
	require.Equal(t, storeIDP(t, env.srv, "Okta SAML").ID, user.IdpConfigurationID)
	require.Equal(t, newAccountEmail, mustUserTrait(t, res).GetEmails()[0].GetAddress())
	require.Nil(t, res.ParentResourceId)
}

func TestMockCreateAccount_MultipleEnabledIDPs(t *testing.T) {
	t.Parallel()
	env := newMockEnv(t, mockAuth{name: "pat", cfg: patConfig()})
	env.srv.Store.AddIDP(tableaumock.IDP{Name: "Second SAML", AuthSetting: "SAML", Enabled: true})

	_, err := createAccount(t, env, map[string]any{"email": newAccountEmail, "siteRole": "Viewer"})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.ErrorContains(t, err, "multiple IDPs")
	require.ErrorContains(t, err, "Second SAML")
	require.ErrorContains(t, err, "Okta SAML")

	res, err := createAccount(t, env, map[string]any{"email": newAccountEmail, "siteRole": "Viewer", "idpConfigurationName": "Second SAML"})
	require.NoError(t, err)
	require.Equal(t, storeIDP(t, env.srv, "Second SAML").ID, createdUser(t, env, res).IdpConfigurationID)
}

func TestMockCreateAccount_NoSAMLIDP(t *testing.T) {
	t.Parallel()
	for _, auth := range mockAuthMethods() {
		t.Run(auth.name, func(t *testing.T) {
			t.Parallel()
			env := newMockEnv(t, auth, tableaumock.WithStore(emptyStoreWithAdmin()))

			res, err := createAccount(t, env, map[string]any{"email": newAccountEmail, "siteRole": "Viewer"})

			require.NoError(t, err)
			require.Equal(t, "ServerDefault", createdUser(t, env, res).AuthSetting)
			require.NotContains(t, createUserRequestBody(t, env), "idpConfigurationId")
		})
	}
}

func TestMockCreateAccount_WithMFA(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		env.srv.ResetRequests()

		res, err := createAccount(t, env, map[string]any{"email": newAccountEmail, "siteRole": "Creator", "withMFA": true})

		require.NoError(t, err)
		user := createdUser(t, env, res)
		require.Equal(t, "TableauIDWithMFA", user.AuthSetting)
		require.Equal(t, "TableauIDWithMFA", createUserRequestBody(t, env)["authSetting"])
		require.Empty(t, env.srv.RequestsTo(http.MethodGet, idpListPath))
	})
}

func TestMockCreateAccount_ConnectedAppFallsBackToSiteDefault(t *testing.T) {
	t.Parallel()
	env := newMockEnv(t, mockAuth{name: "connected app", cfg: connectedAppConfig()})
	env.srv.ResetRequests()

	res, err := createAccount(t, env, map[string]any{"email": newAccountEmail, "siteRole": "Viewer"})

	require.NoError(t, err)
	discovery := env.srv.RequestsTo(http.MethodGet, idpListPath)
	require.Len(t, discovery, 1)
	require.Equal(t, http.StatusUnauthorized, discovery[0].Status)
	require.NotContains(t, createUserRequestBody(t, env), "idpConfigurationId")
	require.Equal(t, "ServerDefault", createdUser(t, env, res).AuthSetting)
}

func TestMockCreateAccount_ConnectedAppNamedIDPCannotResolve(t *testing.T) {
	t.Parallel()
	env := newMockEnv(t, mockAuth{name: "connected app", cfg: connectedAppConfig()})

	_, err := createAccount(t, env, map[string]any{"email": newAccountEmail, "siteRole": "Viewer", "idpConfigurationName": "Okta SAML"})

	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.ErrorContains(t, err, "cannot be resolved")
	_, exists := env.srv.Store.UserByName(newAccountEmail)
	require.False(t, exists)
	require.Empty(t, env.srv.RequestsTo(http.MethodPost, usersPath))
}

func TestMockCreateAccount_DiscoveryFaults(t *testing.T) {
	t.Parallel()
	tests := []struct {
		status    int
		patFails  bool
		namedFail codes.Code
	}{
		{http.StatusNotFound, false, codes.InvalidArgument},
		{http.StatusUnauthorized, true, codes.Unauthenticated},
		{http.StatusForbidden, true, codes.PermissionDenied},
		{http.StatusServiceUnavailable, true, codes.Unavailable},
	}
	for _, tc := range tests {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			t.Parallel()
			env := newMockEnv(t, mockAuth{name: "pat", cfg: patConfig()})
			env.srv.InjectFault(tableaumock.Fault{Method: http.MethodGet, Path: idpListPath, Status: tc.status})

			res, err := createAccount(t, env, map[string]any{"email": newAccountEmail, "siteRole": "Viewer"})
			if tc.patFails {
				require.Error(t, err)
				_, exists := env.srv.Store.UserByName(newAccountEmail)
				require.False(t, exists)
			} else {
				require.NoError(t, err)
				require.Equal(t, "ServerDefault", createdUser(t, env, res).AuthSetting)
			}

			_, err = createAccount(t, env, map[string]any{"email": "named@example.com", "siteRole": "Viewer", "idpConfigurationName": "Okta SAML"})
			require.Equal(t, tc.namedFail, status.Code(err))
		})
	}
}

func TestMockCreateAccount_Rejections(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		_, err := createAccount(t, env, map[string]any{"email": "alice@example.com", "siteRole": "Viewer", "withMFA": true})
		require.Equal(t, codes.AlreadyExists, status.Code(err))
		require.ErrorContains(t, err, "already added")
		require.ErrorContains(t, err, "409017")

		before := len(env.srv.Store.Users())
		_, err = createAccount(t, env, map[string]any{"email": newAccountEmail, "siteRole": "Overlord", "withMFA": true})
		require.Equal(t, codes.InvalidArgument, status.Code(err))
		require.ErrorContains(t, err, "Invalid site role")
		require.ErrorContains(t, err, "400013")
		require.Len(t, env.srv.Store.Users(), before)

		_, err = createAccount(t, env, map[string]any{"siteRole": "Viewer"})
		require.ErrorContains(t, err, "email not found")
		_, err = createAccount(t, env, map[string]any{"email": newAccountEmail})
		require.ErrorContains(t, err, "siteRole not found")
	})
}

func TestMockCreateAccount_Twice(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		profile := map[string]any{"email": newAccountEmail, "siteRole": "Viewer", "withMFA": true}

		first, err := createAccount(t, env, profile)
		require.NoError(t, err)
		_, err = createAccount(t, env, profile)
		require.Equal(t, codes.AlreadyExists, status.Code(err))

		matching := 0
		for _, u := range env.srv.Store.Users() {
			if u.Name == newAccountEmail {
				matching++
				require.Equal(t, first.Id.Resource, u.ID)
			}
		}
		require.Equal(t, 1, matching)
	})
}

func TestMockDeleteUser(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()
		builder := newUserBuilder(env.client)
		dave := userPrincipal(t, env.srv, "dave@example.com")

		_, err := builder.Delete(ctx, dave.Id)
		require.NoError(t, err)
		_, exists := env.srv.Store.User(dave.Id.Resource)
		require.False(t, exists)

		_, err = builder.Delete(ctx, dave.Id)
		require.Equal(t, codes.NotFound, status.Code(err))
	})
}
