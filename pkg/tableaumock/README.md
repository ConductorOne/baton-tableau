# tableaumock

An in-memory Tableau REST server for tests. It speaks the JSON API that `pkg/client` uses. See [BEHAVIOR.md](BEHAVIOR.md) for what is known about each behavior. Only rows marked `verified-live` are known to match the real site. Those rows come from a Tableau Cloud trial site with sample data. They do not come from a customer environment. Other rows are `documented`, `assumed` or `connector-expected`.

## Quick start

```go
srv := tableaumock.New(t)
c, err := client.New(ctx, client.Config{
	SiteID:          tableaumock.DefaultSiteContentURL,
	BaseURLOverride: srv.BaseURL(),
	PersonalAccessToken: &client.PersonalAccessToken{
		Name:   tableaumock.DefaultPATName,
		Secret: tableaumock.DefaultPATSecret,
	},
})
```

`New` starts an `httptest` server. `t.Cleanup` closes it. `srv.BaseURL()` returns `srv.URL + "/api/3.27"`. Any API version from 2.0 to 3.31 is accepted. Other versions return 404 `404001`.

Options:

- `WithPAT(name, secret, username)` registers another personal access token.
- `WithConnectedApp(clientID, secretID, secretValue)` registers another connected app secret.
- `WithEmptyStore()` skips `SeedDefault`. The site, the hidden system account and "All Users" still exist.
- `WithStore(store)` uses a store that you built.
- `WithClock(now)` sets the clock for JWT expiry checks.

The default PAT and the default connected app both act as `DefaultUsername`.

## Seeding

`srv.Store` holds all data. It is safe for concurrent use.

- `AddUser(User) User`, `AddGroup(Group, memberIDs...) Group`, `AddGroupMember(groupID, userID)`
- `AddProject(Project) Project`, `AddWorkbook(Workbook) Workbook`, `AddView(View) View`
- `GrantPermission(Grant) error`, `AddIDP(IDP) IDP`, `SetSite(Site)`
- Lookups: `UserByName`, `GroupByName`, `ProjectByName`, `WorkbookByName`, `ViewByName`, `Permissions`, `HasPermission`, `IsMember`, `GroupMembers`

Empty IDs are generated. `SeedDefault()` loads seven users, three extra groups, four projects (two locked, one nested), four workbooks, six views, four IDPs and a mix of user and group grants on all four permission types.

Rules that match the live site:

- `GET /users` omits the hidden "Tableau System Account". `GET /groups/{id}/users` includes it.
- "All Users" contains every user. Adding a user to it returns 409 `409011`. Removing a user returns 400 with code `403040`.
- View permission writes on a workbook with `ShowTabs` return 403 `403096`.

## Adding an endpoint

Add a `Route` to the slice in one of the `routes_*.go` files. Tests can also call `srv.Handle(route)`. A route from `Handle` takes priority over the built-in routes.

```go
srv.Handle(tableaumock.Route{Method: http.MethodGet, Pattern: "/sites/{site}/groups/{group}", Scope: tableaumock.ScopeGroupsRead,
	Handler: func(c *tableaumock.Context) (int, any, error) {
		g, ok := c.Store.Group(c.Param("group"))
		if !ok { return 0, nil, &tableaumock.APIError{Status: 404, Code: "404012", Summary: "Resource Not Found", Detail: "Group not found."} }
		return http.StatusOK, map[string]any{"group": map[string]string{"id": g.ID, "name": g.Name}}, nil
	}})
```

The server checks the version, faults, route, token, scope and site ID before it calls the handler. A path that matches with a different method returns 405 `405000`. An unknown path returns 404 `404003`.

## Auth and scopes

- PAT sign-in returns `estimatedTimeToExpiration`. A new sign-in with the same PAT invalidates the older token.
- JWT sign-in checks HS256, `kid`, `iss`, `aud`, `exp` (not past, not more than 10 minutes ahead) and `sub`. The errors are 401 `401001` with the live detail codes 10084, 10085, 10089, 10096 and 16.
- A missing `scp` claim gives an unrestricted session. An empty or unknown scope list signs in but unlocks nothing.
- A missing token returns 401 `401000`. An invalid token or an out-of-scope call returns 401 `401002`.
- `Route.Scope` controls access. `ScopePublic` needs no token. `ScopeSession` needs any valid token. `ScopeUnscoped` allows a PAT or an unrestricted JWT only. `site-auth-configurations` uses `ScopeUnscoped`.
- `srv.NewSession(username, scopes)` creates a session without a sign-in. `SignJWT(app, claims)` builds a signed assertion for negative tests.

## Fault injection

- `InjectFault(Fault{Method, Path, Status, Code, Summary, Detail, Header, Times, After, Delay})`. `Path` uses route patterns, for example `/sites/{site}/users`. An empty path matches every request, sign-in included. `Times: 0` means no limit. `After: n` skips the first n matches.
- `FailNext(n, status)` fails the next n requests on any path.
- `RateLimit(method, path, times, retryAfter)` returns 429 with a `Retry-After` header.
- `ExpireToken(token)` and `ExpireAllSessions()` make the next call return 401 `401002`.
- `ClearFaults()` removes all faults.

## Request log

`srv.Requests()` returns every request with method, path, query, body, token, session scopes and response status. `srv.RequestsTo(method, pattern)` filters by method and route pattern. `srv.ResetRequests()` clears the log.

## Recording fixtures from a live site

Use this procedure to refresh the expected behavior.

1. Load credentials into your shell with `source ~/tableau-live.env`. Never copy that file into the repository.
2. The scripts expect `BATON_SERVER_PATH`, `BATON_SITE_ID`, `BATON_ACCESS_TOKEN_NAME`, `BATON_ACCESS_TOKEN_SECRET`, `BATON_CONNECTED_APP_CLIENT_ID`, `BATON_CONNECTED_APP_SECRET_ID`, `BATON_CONNECTED_APP_SECRET_VALUE` and `BATON_CONNECTED_APP_USERNAME`.
3. Make the calls from a script outside the repository. Save each response body and a metadata file with the method, path, status and response headers.
4. Scrub every file before you use it:
   - Replace session tokens with `<TOKEN>`. Remove request bodies that contain credentials.
   - Replace real emails with `userN@example.com` and the server host with `tableau.example.com`.
   - Replace the site content URL with `examplesite`. Map real IDs to stable fake UUIDs.
   - Redact session headers such as `global-session-header`.
5. Grep the scrubbed files for the real host, site name, email domain and secret values. Expect no match.
6. Update this mock to match. Commit only scrubbed data. Never commit credentials.
