package tableaumock_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/conductorone/baton-tableau/pkg/tableaumock"
	"github.com/stretchr/testify/require"
)

type response struct {
	status int
	header http.Header
	body   map[string]any
}

func (r response) errorCode() string {
	e, _ := r.body["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}

func (r response) errorDetail() string {
	e, _ := r.body["error"].(map[string]any)
	detail, _ := e["detail"].(string)
	return detail
}

func call(t *testing.T, srv *tableaumock.Server, method, path, token string, body any) response {
	t.Helper()
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		reader = bytes.NewBufferString(b)
	default:
		data, err := json.Marshal(b)
		require.NoError(t, err)
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, srv.BaseURL()+path, reader)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("X-Tableau-Auth", token)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	out := response{status: resp.StatusCode, header: resp.Header}
	if len(data) > 0 {
		require.NoError(t, json.Unmarshal(data, &out.body), string(data))
	}
	return out
}

func signinPAT(t *testing.T, srv *tableaumock.Server) string {
	t.Helper()
	resp := call(t, srv, http.MethodPost, "/auth/signin", "", map[string]any{"credentials": map[string]any{
		"personalAccessTokenName":   tableaumock.DefaultPATName,
		"personalAccessTokenSecret": tableaumock.DefaultPATSecret,
		"site":                      map[string]string{"contentUrl": tableaumock.DefaultSiteContentURL},
	}})
	require.Equal(t, http.StatusOK, resp.status, resp.body)
	creds := resp.body["credentials"].(map[string]any)
	require.Equal(t, "240:00:00", creds["estimatedTimeToExpiration"])
	return creds["token"].(string)
}

func defaultApp() tableaumock.ConnectedApp {
	return tableaumock.ConnectedApp{
		ClientID:    tableaumock.DefaultClientID,
		SecretID:    tableaumock.DefaultSecretID,
		SecretValue: tableaumock.DefaultSecretValue,
	}
}

func jwtClaims(scopes any) map[string]any {
	claims := map[string]any{
		"iss": tableaumock.DefaultClientID,
		"sub": tableaumock.DefaultUsername,
		"aud": "tableau",
		"jti": "jti-1",
		"exp": time.Now().Add(5 * time.Minute).Unix(),
	}
	if scopes != nil {
		claims["scp"] = scopes
	}
	return claims
}

func signinJWT(t *testing.T, srv *tableaumock.Server, jwt string) response {
	t.Helper()
	return call(t, srv, http.MethodPost, "/auth/signin", "", map[string]any{"credentials": map[string]any{
		"jwt":  jwt,
		"site": map[string]string{"contentUrl": tableaumock.DefaultSiteContentURL},
	}})
}

func jwtToken(t *testing.T, srv *tableaumock.Server, scopes any) string {
	t.Helper()
	resp := signinJWT(t, srv, tableaumock.SignJWT(defaultApp(), jwtClaims(scopes)))
	require.Equal(t, http.StatusOK, resp.status, resp.body)
	creds := resp.body["credentials"].(map[string]any)
	require.NotContains(t, creds, "estimatedTimeToExpiration")
	return creds["token"].(string)
}

func sitePath(srv *tableaumock.Server, rest string) string {
	return "/sites/" + srv.Store.Site().ID + rest
}

func TestSigninPATAndReuseInvalidation(t *testing.T) {
	t.Parallel()
	srv := tableaumock.New(t)

	first := signinPAT(t, srv)
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodGet, sitePath(srv, ""), first, nil).status)

	second := signinPAT(t, srv)
	resp := call(t, srv, http.MethodGet, sitePath(srv, ""), first, nil)
	require.Equal(t, http.StatusUnauthorized, resp.status)
	require.Equal(t, "401002", resp.errorCode())
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodGet, sitePath(srv, ""), second, nil).status)

	resp = call(t, srv, http.MethodPost, "/auth/signin", "", map[string]any{"credentials": map[string]any{
		"personalAccessTokenName":   tableaumock.DefaultPATName,
		"personalAccessTokenSecret": "wrong",
		"site":                      map[string]string{"contentUrl": tableaumock.DefaultSiteContentURL},
	}})
	require.Equal(t, http.StatusUnauthorized, resp.status)
	require.Equal(t, "401001", resp.errorCode())
	require.Equal(t, "The personal access token you provided is invalid.", resp.errorDetail())
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodGet, sitePath(srv, ""), second, nil).status)
}

func TestSigninJWTVariants(t *testing.T) {
	t.Parallel()
	srv := tableaumock.New(t)
	app := defaultApp()

	jwtA := jwtToken(t, srv, nil)
	jwtB := jwtToken(t, srv, nil)
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodGet, sitePath(srv, ""), jwtA, nil).status)
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodGet, sitePath(srv, ""), jwtB, nil).status)

	wrongSecret := app
	wrongSecret.SecretValue = "nope"
	wrongKid := app
	wrongKid.SecretID = "unknown-kid"

	mutate := func(f func(map[string]any)) map[string]any {
		c := jwtClaims(nil)
		f(c)
		return c
	}
	cases := []struct {
		name   string
		jwt    string
		detail string
	}{
		{"wrong secret", tableaumock.SignJWT(wrongSecret, jwtClaims(nil)), "Error signing in to Tableau Server (10084)"},
		{"wrong kid", tableaumock.SignJWT(wrongKid, jwtClaims(nil)), "Error signing in to Tableau Server (10085)"},
		{"wrong iss", tableaumock.SignJWT(app, mutate(func(c map[string]any) { c["iss"] = "other" })), "Error signing in to Tableau Server (10089)"},
		{"wrong aud", tableaumock.SignJWT(app, mutate(func(c map[string]any) { c["aud"] = "other" })), "Error signing in to Tableau Server (10084)"},
		{"expired", tableaumock.SignJWT(app, mutate(func(c map[string]any) { c["exp"] = time.Now().Add(-time.Minute).Unix() })), "Error signing in to Tableau Server (10084)"},
		{"too far", tableaumock.SignJWT(app, mutate(func(c map[string]any) { c["exp"] = time.Now().Add(time.Hour).Unix() })), "Error signing in to Tableau Server (10096)"},
		{"unknown sub", tableaumock.SignJWT(app, mutate(func(c map[string]any) { c["sub"] = "ghost@example.com" })), "Error signing in to Tableau Server (16)"},
		{"garbage", "not-a-jwt", "Error signing in to Tableau Server (10084)"},
	}
	for _, tc := range cases {
		resp := signinJWT(t, srv, tc.jwt)
		require.Equal(t, http.StatusUnauthorized, resp.status, tc.name)
		require.Equal(t, "401001", resp.errorCode(), tc.name)
		require.Equal(t, tc.detail, resp.errorDetail(), tc.name)
	}

	resp := signinJWT(t, srv, "")
	require.Equal(t, http.StatusBadRequest, resp.status)
	require.Equal(t, "400000", resp.errorCode())

	resp = call(t, srv, http.MethodPost, "/auth/signin", "", "")
	require.Equal(t, http.StatusBadRequest, resp.status)
	require.Equal(t, "400000", resp.errorCode())

	resp = call(t, srv, http.MethodPost, "/auth/signin", "", map[string]any{"credentials": map[string]any{"jwt": "x"}})
	require.Equal(t, http.StatusBadRequest, resp.status)
	require.Contains(t, resp.errorDetail(), "missing the credentials or site elements")
}

func TestScopeEnforcement(t *testing.T) {
	t.Parallel()
	srv := tableaumock.New(t)
	idpPath := sitePath(srv, "/site-auth-configurations")

	unrestricted := jwtToken(t, srv, nil)
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodGet, idpPath, unrestricted, nil).status)
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodGet, idpPath, signinPAT(t, srv), nil).status)

	scoped := jwtToken(t, srv, []string{"tableau:content:read", "tableau:users:*"})
	resp := call(t, srv, http.MethodGet, idpPath, scoped, nil)
	require.Equal(t, http.StatusUnauthorized, resp.status)
	require.Equal(t, "401002", resp.errorCode())
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodGet, sitePath(srv, "/projects"), scoped, nil).status)
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodGet, sitePath(srv, "/users"), scoped, nil).status)
	require.Equal(t, "401002", call(t, srv, http.MethodGet, sitePath(srv, "/groups"), scoped, nil).errorCode())
	require.Equal(t, "401002", call(t, srv, http.MethodGet, sitePath(srv, ""), scoped, nil).errorCode())

	empty := jwtToken(t, srv, []string{})
	require.Equal(t, "401002", call(t, srv, http.MethodGet, sitePath(srv, "/projects"), empty, nil).errorCode())

	narrow := jwtToken(t, srv, []string{"tableau:projects:read", "tableau:users:read"})
	require.Equal(t, "401002", call(t, srv, http.MethodGet, sitePath(srv, "/projects"), narrow, nil).errorCode())
	resp = call(t, srv, http.MethodPost, sitePath(srv, "/users"), narrow, map[string]any{"user": map[string]string{"name": "x@example.com", "siteRole": "Viewer"}})
	require.Equal(t, http.StatusUnauthorized, resp.status)
	require.Equal(t, "401002", resp.errorCode())

	require.Equal(t, []string{"tableau:projects:read", "tableau:users:read"}, srv.RequestsTo(http.MethodPost, "/sites/{site}/users")[0].Scopes)
}

func TestAuthHeaderErrorsAndSignout(t *testing.T) {
	t.Parallel()
	srv := tableaumock.New(t)
	users := sitePath(srv, "/users")

	resp := call(t, srv, http.MethodGet, users, "", nil)
	require.Equal(t, http.StatusUnauthorized, resp.status)
	require.Equal(t, "401000", resp.errorCode())
	require.Equal(t, "401002", call(t, srv, http.MethodGet, users, "bogus", nil).errorCode())

	token := signinPAT(t, srv)
	require.Equal(t, http.StatusMethodNotAllowed, call(t, srv, http.MethodDelete, "/auth/signout", token, nil).status)
	require.Equal(t, http.StatusNoContent, call(t, srv, http.MethodPost, "/auth/signout", token, nil).status)
	require.Equal(t, "401002", call(t, srv, http.MethodGet, users, token, nil).errorCode())
	require.Equal(t, "401002", call(t, srv, http.MethodPost, "/auth/signout", token, nil).errorCode())
}

func TestRoutingErrors(t *testing.T) {
	t.Parallel()
	srv := tableaumock.New(t)
	token := signinPAT(t, srv)

	resp := call(t, srv, http.MethodGet, sitePath(srv, "/nosuchthing"), token, nil)
	require.Equal(t, "404003", resp.errorCode())
	resp = call(t, srv, http.MethodGet, "/sites/b88880a1-7267-5f54-a61a-46019b62d776/users", token, nil)
	require.Equal(t, "404000", resp.errorCode())
	resp = call(t, srv, http.MethodPost, sitePath(srv, "/site-auth-configurations"), token, nil)
	require.Equal(t, http.StatusMethodNotAllowed, resp.status)
	require.Equal(t, "405000", resp.errorCode())

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL+"/api/9.9/sites/x/users", nil)
	require.NoError(t, err)
	raw, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer raw.Body.Close()
	require.Equal(t, http.StatusNotFound, raw.StatusCode)
	var body map[string]map[string]string
	require.NoError(t, json.NewDecoder(raw.Body).Decode(&body))
	require.Equal(t, "404001", body["error"]["code"])
	require.Equal(t, "Version '9.9' is not a valid version of the API.", body["error"]["detail"])
}

func TestPaginationAndFilters(t *testing.T) {
	t.Parallel()
	srv := tableaumock.New(t)
	token := signinPAT(t, srv)
	views := sitePath(srv, "/views")

	resp := call(t, srv, http.MethodGet, views+"?pageSize=4&pageNumber=2", token, nil)
	require.Equal(t, http.StatusOK, resp.status)
	require.Equal(t, map[string]any{"pageNumber": "2", "pageSize": "4", "totalAvailable": "6"}, resp.body["pagination"])
	require.Len(t, resp.body["views"].(map[string]any)["view"], 2)

	cases := []struct {
		query  string
		status int
		code   string
		detail string
	}{
		{"pageSize=0", 400, "400007", "Invalid page size '0'. (0xB4EAB088 : paging param is less than 0)"},
		{"pageSize=abc", 400, "400007", "Invalid page size 'abc'. (0xB4EAB088 : paging param could not be parsed)"},
		{"pageSize=1001", 403, "403014", "The page size given '1001', is greater than the max page size of '1000'."},
		{"pageNumber=0", 400, "400006", "Invalid page number '0'. (0xB4EAB088 : paging param is less than 0)"},
		{"pageNumber=abc", 400, "400006", "Invalid page number 'abc'. (0xB4EAB088 : paging param could not be parsed)"},
		{"pageSize=5&pageNumber=3", 400, "400006", "Invalid page number '3'. (0xB4EAB088 : The start index '10' is greater than or equal to the total count.)"},
		{"filter=bogus:eq:x", 400, "400065", `The filter query contains a key which is not recognized for this api version. (0xB4EAB088 : Unknown filter key "bogus" in query)`},
		{"filter=name", 400, "400065", "The filter query contains a key which is not recognized for this api version. (0xB4EAB088 : Malformed filter key in query)"},
	}
	for _, tc := range cases {
		resp := call(t, srv, http.MethodGet, views+"?"+tc.query, token, nil)
		require.Equal(t, tc.status, resp.status, tc.query)
		require.Equal(t, tc.code, resp.errorCode(), tc.query)
		require.Equal(t, tc.detail, resp.errorDetail(), tc.query)
	}

	resp = call(t, srv, http.MethodGet, sitePath(srv, "/users?filter=name:zzz:x"), token, nil)
	require.Equal(t, "400065", resp.errorCode())

	resp = call(t, srv, http.MethodGet, sitePath(srv, "/users?filter=name:eq:nobody@example.com"), token, nil)
	require.Equal(t, http.StatusOK, resp.status)
	require.Equal(t, map[string]any{}, resp.body["users"])
	require.Equal(t, "0", resp.body["pagination"].(map[string]any)["totalAvailable"])

	resp = call(t, srv, http.MethodGet, sitePath(srv, "/users?filter=siteRole:in:[Viewer,Creator]"), token, nil)
	require.Equal(t, "2", resp.body["pagination"].(map[string]any)["totalAvailable"])

	resp = call(t, srv, http.MethodGet, sitePath(srv, "/workbooks?filter=projectName:eq:Finance"), token, nil)
	require.Equal(t, "1", resp.body["pagination"].(map[string]any)["totalAvailable"])

	resp = call(t, srv, http.MethodGet, sitePath(srv, "/projects?filter=id:eq:x"), token, nil)
	require.Equal(t, "400065", resp.errorCode())
}

func TestHiddenSystemAccountAndAllUsers(t *testing.T) {
	t.Parallel()
	srv := tableaumock.New(t)
	token := signinPAT(t, srv)
	allUsers := srv.Store.AllUsersGroupID()

	users := call(t, srv, http.MethodGet, sitePath(srv, "/users"), token, nil)
	members := call(t, srv, http.MethodGet, sitePath(srv, "/groups/"+allUsers+"/users"), token, nil)
	visible, _ := users.body["pagination"].(map[string]any)["totalAvailable"].(string)
	all, _ := members.body["pagination"].(map[string]any)["totalAvailable"].(string)
	require.Equal(t, "7", visible)
	require.Equal(t, "8", all)

	alice, _ := srv.Store.UserByName("alice@example.com")
	resp := call(t, srv, http.MethodPost, sitePath(srv, "/groups/"+allUsers+"/users"), token, map[string]any{"user": map[string]string{"id": alice.ID}})
	require.Equal(t, http.StatusConflict, resp.status)
	require.Equal(t, "409011", resp.errorCode())

	resp = call(t, srv, http.MethodDelete, sitePath(srv, "/groups/"+allUsers+"/users/"+alice.ID), token, nil)
	require.Equal(t, http.StatusBadRequest, resp.status)
	require.Equal(t, "403040", resp.errorCode())
}

func TestUserAndGroupCRUD(t *testing.T) {
	t.Parallel()
	srv := tableaumock.New(t)
	token := signinPAT(t, srv)

	resp := call(t, srv, http.MethodPost, sitePath(srv, "/users"), token, map[string]any{"user": map[string]string{"name": "new@example.com", "siteRole": "Unlicensed"}})
	require.Equal(t, http.StatusCreated, resp.status)
	created := resp.body["user"].(map[string]any)
	id := created["id"].(string)
	require.Equal(t, "/api/3.27"+sitePath(srv, "/users/"+id), resp.header.Get("Location"))
	require.Equal(t, "new@example.com", created["email"])

	resp = call(t, srv, http.MethodPost, sitePath(srv, "/users"), token, map[string]any{"user": map[string]string{"name": "new@example.com", "siteRole": "Unlicensed"}})
	require.Equal(t, "409017", resp.errorCode())
	resp = call(t, srv, http.MethodPost, sitePath(srv, "/users"), token, map[string]any{"user": map[string]string{"name": "x@example.com", "siteRole": "NotARole"}})
	require.Equal(t, "400013", resp.errorCode())

	resp = call(t, srv, http.MethodPut, sitePath(srv, "/users/"+id), token, map[string]any{"user": map[string]string{"siteRole": "Explorer"}})
	require.Equal(t, http.StatusOK, resp.status)
	require.Equal(t, "Explorer", resp.body["user"].(map[string]any)["siteRole"])

	resp = call(t, srv, http.MethodPost, sitePath(srv, "/groups"), token, map[string]any{"group": map[string]string{"name": "New Group"}})
	require.Equal(t, http.StatusCreated, resp.status)
	groupID := resp.body["group"].(map[string]any)["id"].(string)

	groupUsers := sitePath(srv, "/groups/"+groupID+"/users")
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodPost, groupUsers, token, map[string]any{"user": map[string]string{"id": id}}).status)
	require.Equal(t, "409011", call(t, srv, http.MethodPost, groupUsers, token, map[string]any{"user": map[string]string{"id": id}}).errorCode())
	require.True(t, srv.Store.IsMember(groupID, id))
	require.Equal(t, http.StatusNoContent, call(t, srv, http.MethodDelete, groupUsers+"/"+id, token, nil).status)
	require.False(t, srv.Store.IsMember(groupID, id))

	require.Equal(t, http.StatusNoContent, call(t, srv, http.MethodDelete, sitePath(srv, "/users/"+id), token, nil).status)
	require.Equal(t, "404002", call(t, srv, http.MethodDelete, sitePath(srv, "/users/"+id), token, nil).errorCode())
	require.Equal(t, http.StatusNoContent, call(t, srv, http.MethodDelete, sitePath(srv, "/groups/"+groupID), token, nil).status)
}

func TestPermissionLifecycle(t *testing.T) {
	t.Parallel()
	srv := tableaumock.New(t)
	token := signinPAT(t, srv)
	dave, _ := srv.Store.UserByName("dave@example.com")
	budget, _ := srv.Store.WorkbookByName("Budget")
	finance, _ := srv.Store.ProjectByName("Finance")
	overview, _ := srv.Store.ViewByName("Overview")
	body := func(capability, mode string) map[string]any {
		return map[string]any{"permissions": map[string]any{"granteeCapabilities": []map[string]any{{
			"user":         map[string]string{"id": dave.ID},
			"capabilities": map[string]any{"capability": []map[string]string{{"name": capability, "mode": mode}}},
		}}}}
	}

	perms := sitePath(srv, "/workbooks/"+budget.ID+"/permissions")
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodPut, perms, token, body("Read", "Allow")).status)
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodPut, perms, token, body("Read", "Allow")).status)
	require.True(t, srv.Store.HasPermission(tableaumock.Grant{
		Resource: tableaumock.ResourceWorkbook, ResourceID: budget.ID, Grantee: tableaumock.GranteeUser, GranteeID: dave.ID, Capability: "Read", Mode: "Allow",
	}))
	require.Equal(t, "404013", call(t, srv, http.MethodPut, perms, token, body("Bogus", "Allow")).errorCode())
	require.Equal(t, http.StatusNoContent, call(t, srv, http.MethodDelete, perms+"/users/"+dave.ID+"/Read/Allow", token, nil).status)
	resp := call(t, srv, http.MethodDelete, perms+"/users/"+dave.ID+"/Read/Allow", token, nil)
	require.Equal(t, "404014", resp.errorCode())

	defaults := sitePath(srv, "/projects/"+finance.ID+"/default-permissions/workbooks")
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodPut, defaults, token, body("Read", "Allow")).status)
	require.Equal(t, http.StatusNoContent, call(t, srv, http.MethodDelete, defaults+"/users/"+dave.ID+"/Read/Allow", token, nil).status)
	require.Equal(t, "404021", call(t, srv, http.MethodDelete, defaults+"/users/"+dave.ID+"/Read/Allow", token, nil).errorCode())

	resp = call(t, srv, http.MethodPut, sitePath(srv, "/views/"+overview.ID+"/permissions"), token, body("Read", "Allow"))
	require.Equal(t, http.StatusForbidden, resp.status)
	require.Equal(t, "403096", resp.errorCode())
}

func TestFaultsAndExpiry(t *testing.T) {
	t.Parallel()
	srv := tableaumock.New(t)
	token := signinPAT(t, srv)
	users := sitePath(srv, "/users")

	srv.RateLimit(http.MethodGet, "/sites/{site}/users", 1, 2*time.Second)
	resp := call(t, srv, http.MethodGet, users, token, nil)
	require.Equal(t, http.StatusTooManyRequests, resp.status)
	require.Equal(t, "2", resp.header.Get("Retry-After"))
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodGet, users, token, nil).status)

	srv.InjectFault(tableaumock.Fault{Path: "/sites/{site}/groups", Status: http.StatusBadGateway, After: 1, Times: 1})
	groups := sitePath(srv, "/groups")
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodGet, groups, token, nil).status)
	require.Equal(t, http.StatusBadGateway, call(t, srv, http.MethodGet, groups, token, nil).status)
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodGet, groups, token, nil).status)

	srv.FailNext(2, http.StatusInternalServerError)
	require.Equal(t, "500000", call(t, srv, http.MethodGet, users, token, nil).errorCode())
	require.Equal(t, http.StatusInternalServerError, call(t, srv, http.MethodGet, groups, token, nil).status)
	require.Equal(t, http.StatusOK, call(t, srv, http.MethodGet, users, token, nil).status)

	srv.ExpireToken(token)
	require.Equal(t, "401002", call(t, srv, http.MethodGet, users, token, nil).errorCode())
	token = signinPAT(t, srv)
	srv.ExpireAllSessions()
	require.Equal(t, "401002", call(t, srv, http.MethodGet, users, token, nil).errorCode())

	require.NotEmpty(t, srv.RequestsTo(http.MethodGet, "/sites/{site}/users"))
}
