// Package client provides a client for the Tableau REST API.
//
// API Endpoints Used:
//
//	Authentication:
//	- POST /api/{version}/auth/signin                                                           - Sign in with a personal access token or connected app JWT
//
//	Sites:
//	- GET  /api/{version}/sites/{siteId}                                                        - Get site details
//
//	Users:
//	- GET    /api/{version}/sites/{siteId}/users                                                - List users (paginated)
//	- GET    /api/{version}/sites/{siteId}/users/{userId}                                       - Verify current user / get a single user
//	- POST   /api/{version}/sites/{siteId}/users                                                - Add user to site
//	- PUT    /api/{version}/sites/{siteId}/users/{userId}                                       - Update user site role
//	- DELETE /api/{version}/sites/{siteId}/users/{userId}                                       - Remove user from site
//
//	Groups:
//	- GET    /api/{version}/sites/{siteId}/groups                                               - List groups (paginated)
//	- GET    /api/{version}/sites/{siteId}/groups/{groupId}/users                               - List group members (paginated)
//	- POST   /api/{version}/sites/{siteId}/groups/{groupId}/users                               - Add user to group
//	- DELETE /api/{version}/sites/{siteId}/groups/{groupId}/users/{userId}                      - Remove user from group
//
//	Projects:
//	- GET    /api/{version}/sites/{siteId}/projects                                                                              - List projects (paginated, supports filter)
//	- GET    /api/{version}/sites/{siteId}/projects?filter=id:eq:{projectId}                                                     - Get project by ID
//	- GET    /api/{version}/sites/{siteId}/projects/{projectId}/permissions                                                      - Get project permissions
//	- PUT    /api/{version}/sites/{siteId}/projects/{projectId}/permissions                                                      - Add project permission
//	- DELETE /api/{version}/sites/{siteId}/projects/{projectId}/permissions/users/{userId}/{cap}/{mode}                          - Delete user project permission
//	- DELETE /api/{version}/sites/{siteId}/projects/{projectId}/permissions/groups/{groupId}/{cap}/{mode}                        - Delete group project permission
//	- GET    /api/{version}/sites/{siteId}/projects/{projectId}/default-permissions/workbooks                                    - Get project default workbook permissions
//	- PUT    /api/{version}/sites/{siteId}/projects/{projectId}/default-permissions/workbooks                                    - Add project default workbook permission
//	- DELETE /api/{version}/sites/{siteId}/projects/{projectId}/default-permissions/workbooks/users/{userId}/{cap}/{mode}        - Delete user default workbook permission
//	- DELETE /api/{version}/sites/{siteId}/projects/{projectId}/default-permissions/workbooks/groups/{groupId}/{cap}/{mode}      - Delete group default workbook permission
//
//	Workbooks:
//	- GET    /api/{version}/sites/{siteId}/workbooks                                            - List workbooks (paginated)
//	- GET    /api/{version}/sites/{siteId}/workbooks/{workbookId}                               - Get workbook details
//	- GET    /api/{version}/sites/{siteId}/workbooks/{workbookId}/views                         - List workbook views
//	- GET    /api/{version}/sites/{siteId}/workbooks/{workbookId}/permissions                   - Get workbook permissions
//	- PUT    /api/{version}/sites/{siteId}/workbooks/{workbookId}/permissions                   - Add workbook permission
//	- DELETE /api/{version}/sites/{siteId}/workbooks/{workbookId}/permissions/users/{userId}/{cap}/{mode}   - Delete user workbook permission
//	- DELETE /api/{version}/sites/{siteId}/workbooks/{workbookId}/permissions/groups/{groupId}/{cap}/{mode} - Delete group workbook permission
//
//	Views:
//	- GET    /api/{version}/sites/{siteId}/views                                                - List views (paginated)
//	- GET    /api/{version}/sites/{siteId}/views/{viewId}/permissions                           - Get view permissions
//	- PUT    /api/{version}/sites/{siteId}/views/{viewId}/permissions                           - Add view permission
//	- DELETE /api/{version}/sites/{siteId}/views/{viewId}/permissions/users/{userId}/{cap}/{mode}   - Delete user view permission
//	- DELETE /api/{version}/sites/{siteId}/views/{viewId}/permissions/groups/{groupId}/{cap}/{mode} - Delete group view permission
//
//	IDP Configurations:
//	- GET  /api/{version}/sites/{siteId}/site-auth-configurations                               - List IDP configurations
//
// Authentication:
//   - Personal access token or connected app JWT via /auth/signin, then X-Tableau-Auth header
//
// Pagination:
//   - Uses pageSize and pageNumber query parameters (1-based, default pageSize=100)
//   - Responses include pagination object with pageNumber, pageSize, totalAvailable
package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	v2 "github.com/conductorone/baton-sdk/pb/c1/connector/v2"
	"github.com/conductorone/baton-sdk/pkg/annotations"
	"github.com/conductorone/baton-sdk/pkg/uhttp"
	"github.com/grpc-ecosystem/go-grpc-middleware/logging/zap/ctxzap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// =============================================================================
// Client
// =============================================================================

// Client is an HTTP client for the Tableau REST API.
type Client struct {
	httpClient *uhttp.BaseHttpClient
	session    *session
	login      loginFunc
	siteId     string
	baseUrl    string
	// userID is the user the access token signed in as.
	userID string

	// usesConnectedApp records which credential opened this session. A connected
	// app is refused at endpoints Tableau publishes no scope for, so callers
	// need to tell that refusal apart from a genuine authorization failure.
	usesConnectedApp bool
}

// UsesConnectedApp reports whether this session was opened with a connected app
// rather than a personal access token.
func (c *Client) UsesConnectedApp() bool {
	return c.usesConnectedApp
}

// Config describes how to reach a Tableau site and how to authenticate to it.
// Exactly one of PersonalAccessToken or ConnectedApp must be set.
type Config struct {
	ServerPath string
	SiteID     string
	APIVersion string

	// BaseURLOverride, when non-empty, is used directly instead of being built
	// from ServerPath and APIVersion. This is intended for testability (e.g.
	// pointing the connector at a local test server).
	BaseURLOverride string

	PersonalAccessToken *PersonalAccessToken
	ConnectedApp        *ConnectedApp
}

// PersonalAccessToken holds a Tableau personal access token. Tableau treats
// the name and secret as a pair, so a stale name alongside a fresh secret
// fails in exactly the way an expired token does.
type PersonalAccessToken struct {
	Name   string
	Secret string
}

// New creates an authenticated Tableau API client.
func New(ctx context.Context, cfg Config) (*Client, error) {
	var baseURL string
	if cfg.BaseURLOverride != "" {
		baseURL = cfg.BaseURLOverride
	} else {
		var err error
		baseURL, err = BuildBaseURL(cfg.ServerPath, cfg.APIVersion)
		if err != nil {
			return nil, fmt.Errorf("failed to build base URL: %w", err)
		}
	}

	httpClient, err := uhttp.NewClient(ctx, uhttp.WithLogger(true, ctxzap.Extract(ctx)))
	if err != nil {
		return nil, fmt.Errorf("failed to create http client: %w", err)
	}

	credentials, err := Login(ctx, httpClient, baseURL, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to authenticate: %w", err)
	}

	baseHttpClient, err := uhttp.NewBaseHttpClientWithContext(ctx, httpClient)
	if err != nil {
		return nil, fmt.Errorf("failed to create base http client: %w", err)
	}

	return &Client{
		httpClient: baseHttpClient,
		baseUrl:    baseURL,
		session:    newSession(credentials.Token),
		login: func(ctx context.Context) (*Credentials, error) {
			return Login(ctx, httpClient, baseURL, cfg)
		},
		siteId:           credentials.Site.ID,
		userID:           credentials.User.ID,
		usesConnectedApp: cfg.ConnectedApp != nil,
	}, nil
}

// AuthenticatedUserID returns the ID of the Tableau user the connector signed in as.
func (c *Client) AuthenticatedUserID() string {
	return c.userID
}

// =============================================================================
// Authentication
// =============================================================================

// Login exchanges the configured credential for a Tableau session and returns
// the resulting credentials. Both credential types post to the same endpoint
// and differ only in the attributes carried on the credentials object.
func Login(ctx context.Context, httpClient *http.Client, baseUrl string, cfg Config) (*Credentials, error) {
	loginURL, err := url.JoinPath(baseUrl, authSignin)
	if err != nil {
		return nil, fmt.Errorf("failed to build login URL: %w", err)
	}

	credentials, err := loginCredentials(cfg)
	if err != nil {
		return nil, err
	}
	credentials["site"] = map[string]string{"contentUrl": cfg.SiteID}

	body, err := json.Marshal(map[string]any{"credentials": credentials})
	if err != nil {
		return nil, fmt.Errorf("failed to marshal login body: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, loginURL, strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("failed to create login request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if resp != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, fmt.Errorf("login failed: %w", err)
		}
		return nil, status.Errorf(codes.Unavailable, "login failed: %v", err)
	}

	if resp.StatusCode != http.StatusOK {
		code := uhttp.GrpcCodeFromHTTPStatus(resp.StatusCode)
		detail := extractTableauError(resp)
		if detail != "" {
			return nil, status.Errorf(code, "login failed (HTTP %d): %s", resp.StatusCode, detail)
		}
		return nil, status.Errorf(code, "login failed with HTTP status %d", resp.StatusCode)
	}

	var res credentialsResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, fmt.Errorf("failed to decode login response: %w", err)
	}

	return &res.Credentials, nil
}

// loginCredentials builds the credential attributes for the sign-in request.
// Requiring exactly one credential here keeps the ambiguity out of the request
// rather than letting Tableau arbitrate between two sets.
func loginCredentials(cfg Config) (map[string]any, error) {
	switch {
	case cfg.PersonalAccessToken != nil && cfg.ConnectedApp != nil:
		return nil, fmt.Errorf("both a personal access token and connected app credentials were supplied; use one or the other")

	case cfg.PersonalAccessToken != nil:
		return map[string]any{
			"personalAccessTokenName":   cfg.PersonalAccessToken.Name,
			"personalAccessTokenSecret": cfg.PersonalAccessToken.Secret,
		}, nil

	case cfg.ConnectedApp != nil:
		assertion, err := newConnectedAppJWT(*cfg.ConnectedApp, time.Now())
		if err != nil {
			return nil, err
		}
		return map[string]any{"jwt": assertion}, nil

	default:
		return nil, fmt.Errorf("no credentials supplied; set either a personal access token or connected app credentials")
	}
}

// =============================================================================
// Site API
// =============================================================================

// GetSite returns site details of the site the user is logged in to.
func (c *Client) GetSite(ctx context.Context) (*Site, annotations.Annotations, error) {
	urlGetSite, err := c.buildSiteURL()
	if err != nil {
		return nil, nil, err
	}

	var res siteResponse
	annos, err := c.doRequest(ctx, http.MethodGet, urlGetSite, &res, nil)
	if err != nil {
		return nil, nil, err
	}

	return &res.Site, annos, nil
}

// =============================================================================
// Users API
// =============================================================================

// GetUsers returns a page of users on the site, optionally filtered by query parameters.
func (c *Client) GetUsers(ctx context.Context, pageToken string, opts ...ReqOpt) ([]*User, string, annotations.Annotations, error) {
	page := parsePageToken(pageToken)

	urlGetUsers, err := c.buildSiteURL(pathUsers)
	if err != nil {
		return nil, "", nil, err
	}
	applyOpts(urlGetUsers, append([]ReqOpt{withPagination(page)}, opts...)...)

	var res usersResponse
	annos, err := c.doRequest(ctx, http.MethodGet, urlGetUsers, &res, nil)
	if err != nil {
		return nil, "", annos, err
	}

	nextToken := getNextPageToken(page, res.Pagination)
	return res.Users.User, nextToken, annos, nil
}

// CountUsers returns how many site users match the given filters, read from the
// pagination total without fetching the user records.
func (c *Client) CountUsers(ctx context.Context, opts ...ReqOpt) (int64, annotations.Annotations, error) {
	urlCountUsers, err := c.buildSiteURL(pathUsers)
	if err != nil {
		return 0, nil, err
	}
	applyOpts(urlCountUsers, append([]ReqOpt{withIntParam("pageSize", 1), withIntParam("pageNumber", 1)}, opts...)...)

	var res usersResponse
	annos, err := c.doRequest(ctx, http.MethodGet, urlCountUsers, &res, nil)
	if err != nil {
		return 0, annos, err
	}

	total, err := strconv.Atoi(res.Pagination.TotalAvailable)
	if err != nil {
		return 0, annos, fmt.Errorf("invalid totalAvailable %q: %w", res.Pagination.TotalAvailable, err)
	}
	return int64(total), annos, nil
}

// AddUserToSite creates a new user on the site.
func (c *Client) AddUserToSite(ctx context.Context, user CreateUserRequest) (*User, annotations.Annotations, error) {
	urlAddUserToSite, err := c.buildSiteURL(pathUsers)
	if err != nil {
		return nil, nil, err
	}

	userMap := map[string]any{
		"name":     user.Email,
		"siteRole": user.SiteRole,
	}
	if user.AuthSetting != "" {
		userMap["authSetting"] = user.AuthSetting
	}
	if user.IdpConfigurationId != "" {
		userMap["idpConfigurationId"] = user.IdpConfigurationId
	}

	var res createUserResponse
	userBody := map[string]any{pathUser: userMap}
	annos, err := c.doRequest(ctx, http.MethodPost, urlAddUserToSite, &res, userBody)
	if err != nil {
		return nil, nil, err
	}

	if res.User == nil {
		return nil, nil, fmt.Errorf("failed to create user, no user returned")
	}

	return res.User, annos, nil
}

// GetUser returns a single user by ID. Callers can distinguish a missing
// user from other failures with IsNotFoundError.
func (c *Client) GetUser(ctx context.Context, userId string) (*User, annotations.Annotations, error) {
	urlGetUser, err := c.buildSiteURL(pathUsers, userId)
	if err != nil {
		return nil, nil, err
	}

	var res userResponse
	// Bypass the SDK response cache: provisioning reads the role it is about to
	// act on, and a cached copy goes stale after this client's own writes.
	annos, err := c.doRequest(ctx, http.MethodGet, urlGetUser, &res, nil, uhttp.WithNoCache())
	if err != nil {
		return nil, annos, err
	}

	return &res.User, annos, nil
}

// UpdateUserSiteRole updates a user's site role.
func (c *Client) UpdateUserSiteRole(ctx context.Context, userId, siteRole string) (annotations.Annotations, error) {
	urlUpdateUserSiteRole, err := c.buildSiteURL(pathUsers, userId)
	if err != nil {
		return nil, err
	}

	var res userResponse
	userBody := map[string]any{pathUser: map[string]any{"siteRole": siteRole}}
	annos, err := c.doRequest(ctx, http.MethodPut, urlUpdateUserSiteRole, &res, userBody)
	if err != nil {
		return annos, err
	}

	return annos, nil
}

// RemoveUserFromSite removes a user from the site.
func (c *Client) RemoveUserFromSite(ctx context.Context, userId string) (annotations.Annotations, error) {
	urlRemoveUserFromSite, err := c.buildSiteURL(pathUsers, userId)
	if err != nil {
		return nil, err
	}

	annos, err := c.doRequest(ctx, http.MethodDelete, urlRemoveUserFromSite, nil, nil)
	if err != nil {
		return annos, err
	}

	return annos, nil
}

// =============================================================================
// Groups API
// =============================================================================

// GetGroups returns a page of groups on the site.
func (c *Client) GetGroups(ctx context.Context, pageToken string) ([]*Group, string, annotations.Annotations, error) {
	page := parsePageToken(pageToken)

	urlGetGroups, err := c.buildSiteURL(pathGroups)
	if err != nil {
		return nil, "", nil, err
	}
	applyOpts(urlGetGroups, withPagination(page))

	var res groupsResponse
	annos, err := c.doRequest(ctx, http.MethodGet, urlGetGroups, &res, nil)
	if err != nil {
		return nil, "", annos, err
	}

	nextToken := getNextPageToken(page, res.Pagination)
	return res.Groups.Group, nextToken, annos, nil
}

// GetGroupUsers returns a page of users in a group.
func (c *Client) GetGroupUsers(ctx context.Context, groupId, pageToken string) ([]*User, string, annotations.Annotations, error) {
	page := parsePageToken(pageToken)

	urlGetGroupUsers, err := c.buildSiteURL(pathGroups, groupId, pathUsers)
	if err != nil {
		return nil, "", nil, err
	}
	applyOpts(urlGetGroupUsers, withPagination(page))

	var res usersResponse
	annos, err := c.doRequest(ctx, http.MethodGet, urlGetGroupUsers, &res, nil)
	if err != nil {
		return nil, "", annos, err
	}

	nextToken := getNextPageToken(page, res.Pagination)
	return res.Users.User, nextToken, annos, nil
}

// AddUserToGroup adds a user to a group.
func (c *Client) AddUserToGroup(ctx context.Context, groupId, userId string) (annotations.Annotations, error) {
	urlAddUserToGroup, err := c.buildSiteURL(pathGroups, groupId, pathUsers)
	if err != nil {
		return nil, err
	}

	var res userResponse
	userBody := map[string]any{pathUser: map[string]any{"id": userId}}
	annos, err := c.doRequest(ctx, http.MethodPost, urlAddUserToGroup, &res, userBody)
	if err != nil {
		return nil, err
	}

	return annos, nil
}

// RemoveUserFromGroup removes a user from a group.
func (c *Client) RemoveUserFromGroup(ctx context.Context, groupId, userId string) (annotations.Annotations, error) {
	urlRemoveUserFromGroup, err := c.buildSiteURL(pathGroups, groupId, pathUsers, userId)
	if err != nil {
		return nil, err
	}

	annos, err := c.doRequest(ctx, http.MethodDelete, urlRemoveUserFromGroup, nil, nil)
	if err != nil {
		return nil, err
	}

	return annos, nil
}

// =============================================================================
// Projects API
// =============================================================================

// GetProjects returns a page of projects on the site, optionally filtered by query parameters.
func (c *Client) GetProjects(ctx context.Context, pageToken string, opts ...ReqOpt) ([]*Project, string, annotations.Annotations, error) {
	page := parsePageToken(pageToken)

	urlGetProjects, err := c.buildSiteURL(pathProjects)
	if err != nil {
		return nil, "", nil, err
	}
	applyOpts(urlGetProjects, append([]ReqOpt{withPagination(page)}, opts...)...)

	var res projectsResponse
	annos, err := c.doRequest(ctx, http.MethodGet, urlGetProjects, &res, nil)
	if err != nil {
		return nil, "", annos, fmt.Errorf("failed to get projects: %w", err)
	}

	nextToken := getNextPageToken(page, res.Pagination)
	return res.Projects.Project, nextToken, annos, nil
}

// GetProjectPermissions returns permissions for a project.
func (c *Client) GetProjectPermissions(ctx context.Context, projectID string) ([]*GranteeCapabilities, annotations.Annotations, error) {
	urlGetProjectPermissions, err := c.buildSiteURL(pathProjects, projectID, pathPermissions)
	if err != nil {
		return nil, nil, err
	}

	var res permissionsResponse
	annos, err := c.doRequest(ctx, http.MethodGet, urlGetProjectPermissions, &res, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get project permissions: %w", err)
	}

	return res.Permissions.GranteeCapabilities, annos, nil
}

// AddProjectPermission adds a user permission to a project.
func (c *Client) AddProjectPermission(ctx context.Context, projectID, userID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	return c.addPermission(ctx, []string{pathProjects, projectID, pathPermissions}, pathUser, userID, capabilityName, capabilityMode)
}

// DeleteProjectPermission removes a user permission from a project.
func (c *Client) DeleteProjectPermission(ctx context.Context, projectID, userID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	return c.deletePermission(ctx, pathProjects, projectID, pathUsers, userID, capabilityName, capabilityMode)
}

// AddProjectGroupPermission adds a group permission to a project.
func (c *Client) AddProjectGroupPermission(ctx context.Context, projectID, groupID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	return c.addPermission(ctx, []string{pathProjects, projectID, pathPermissions}, pathGroup, groupID, capabilityName, capabilityMode)
}

// DeleteProjectGroupPermission removes a group permission from a project.
func (c *Client) DeleteProjectGroupPermission(ctx context.Context, projectID, groupID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	return c.deletePermission(ctx, pathProjects, projectID, pathGroups, groupID, capabilityName, capabilityMode)
}

// GetProjectDefaultWorkbookPermissions returns the default workbook permissions for a project.
func (c *Client) GetProjectDefaultWorkbookPermissions(ctx context.Context, projectID string) ([]*GranteeCapabilities, annotations.Annotations, error) {
	url, err := c.buildSiteURL(pathProjects, projectID, pathDefaultPermissions, pathWorkbooks)
	if err != nil {
		return nil, nil, err
	}

	var res permissionsResponse
	annos, err := c.doRequest(ctx, http.MethodGet, url, &res, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get project default workbook permissions: %w", err)
	}

	return res.Permissions.GranteeCapabilities, annos, nil
}

// AddProjectDefaultWorkbookPermission adds a default workbook user permission to a project.
func (c *Client) AddProjectDefaultWorkbookPermission(ctx context.Context, projectID, userID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	return c.addPermission(ctx, []string{pathProjects, projectID, pathDefaultPermissions, pathWorkbooks}, pathUser, userID, capabilityName, capabilityMode)
}

// DeleteProjectDefaultWorkbookPermission removes a default workbook user permission from a project.
func (c *Client) DeleteProjectDefaultWorkbookPermission(ctx context.Context, projectID, userID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	url, err := c.buildSiteURL(pathProjects, projectID, pathDefaultPermissions, pathWorkbooks, pathUsers, userID, capabilityName, capabilityMode)
	if err != nil {
		return nil, err
	}
	annos, err := c.doRequest(ctx, http.MethodDelete, url, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to delete project default workbook permission: %w", err)
	}
	return annos, nil
}

// AddProjectDefaultWorkbookGroupPermission adds a default workbook group permission to a project.
func (c *Client) AddProjectDefaultWorkbookGroupPermission(ctx context.Context, projectID, groupID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	return c.addPermission(ctx, []string{pathProjects, projectID, pathDefaultPermissions, pathWorkbooks}, pathGroup, groupID, capabilityName, capabilityMode)
}

// DeleteProjectDefaultWorkbookGroupPermission removes a default workbook group permission from a project.
func (c *Client) DeleteProjectDefaultWorkbookGroupPermission(ctx context.Context, projectID, groupID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	url, err := c.buildSiteURL(pathProjects, projectID, pathDefaultPermissions, pathWorkbooks, pathGroups, groupID, capabilityName, capabilityMode)
	if err != nil {
		return nil, err
	}
	annos, err := c.doRequest(ctx, http.MethodDelete, url, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to delete project default workbook group permission: %w", err)
	}
	return annos, nil
}

// =============================================================================
// Workbooks API
// =============================================================================

// GetWorkbooks returns a page of workbooks on the site, optionally filtered by query parameters.
func (c *Client) GetWorkbooks(ctx context.Context, pageToken string, opts ...ReqOpt) ([]*Workbook, string, annotations.Annotations, error) {
	page := parsePageToken(pageToken)

	urlGetWorkbooks, err := c.buildSiteURL(pathWorkbooks)
	if err != nil {
		return nil, "", nil, err
	}
	applyOpts(urlGetWorkbooks, append([]ReqOpt{withPagination(page)}, opts...)...)

	var res workbooksResponse
	annos, err := c.doRequest(ctx, http.MethodGet, urlGetWorkbooks, &res, nil)
	if err != nil {
		return nil, "", annos, fmt.Errorf("failed to get workbooks: %w", err)
	}

	nextToken := getNextPageToken(page, res.Pagination)
	return res.Workbooks.Workbook, nextToken, annos, nil
}

// GetWorkbook returns a single workbook by ID.
func (c *Client) GetWorkbook(ctx context.Context, workbookID string) (*Workbook, annotations.Annotations, error) {
	urlGetWorkbook, err := c.buildSiteURL(pathWorkbooks, workbookID)
	if err != nil {
		return nil, nil, err
	}

	var res workbookResponse
	annos, err := c.doRequest(ctx, http.MethodGet, urlGetWorkbook, &res, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get workbook: %w", err)
	}

	return &res.Workbook, annos, nil
}

// GetWorkbookViews returns views for a specific workbook. This endpoint does not
// support pagination — it returns all views in a single response without a
// pagination object, so no page handling is needed.
func (c *Client) GetWorkbookViews(ctx context.Context, workbookID string) ([]*View, annotations.Annotations, error) {
	urlGetWorkbookViews, err := c.buildSiteURL(pathWorkbooks, workbookID, pathViews)
	if err != nil {
		return nil, nil, err
	}

	var res viewsResponse
	annos, err := c.doRequest(ctx, http.MethodGet, urlGetWorkbookViews, &res, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get workbook views: %w", err)
	}

	return res.Views.View, annos, nil
}

// GetWorkbookPermissions returns permissions for a workbook.
func (c *Client) GetWorkbookPermissions(ctx context.Context, workbookID string) ([]*GranteeCapabilities, annotations.Annotations, error) {
	urlGetWorkbookPermissions, err := c.buildSiteURL(pathWorkbooks, workbookID, pathPermissions)
	if err != nil {
		return nil, nil, err
	}

	var res permissionsResponse
	annos, err := c.doRequest(ctx, http.MethodGet, urlGetWorkbookPermissions, &res, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get workbook permissions: %w", err)
	}

	return res.Permissions.GranteeCapabilities, annos, nil
}

// AddWorkbookPermission adds a user permission to a workbook.
func (c *Client) AddWorkbookPermission(ctx context.Context, workbookID, userID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	return c.addPermission(ctx, []string{pathWorkbooks, workbookID, pathPermissions}, pathUser, userID, capabilityName, capabilityMode)
}

// DeleteWorkbookPermission removes a user permission from a workbook.
func (c *Client) DeleteWorkbookPermission(ctx context.Context, workbookID, userID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	return c.deletePermission(ctx, pathWorkbooks, workbookID, pathUsers, userID, capabilityName, capabilityMode)
}

// AddWorkbookGroupPermission adds a group permission to a workbook.
func (c *Client) AddWorkbookGroupPermission(ctx context.Context, workbookID, groupID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	return c.addPermission(ctx, []string{pathWorkbooks, workbookID, pathPermissions}, pathGroup, groupID, capabilityName, capabilityMode)
}

// DeleteWorkbookGroupPermission removes a group permission from a workbook.
func (c *Client) DeleteWorkbookGroupPermission(ctx context.Context, workbookID, groupID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	return c.deletePermission(ctx, pathWorkbooks, workbookID, pathGroups, groupID, capabilityName, capabilityMode)
}

// =============================================================================
// Views API
// =============================================================================

// GetViewPermissions returns permissions for a view.
func (c *Client) GetViewPermissions(ctx context.Context, viewID string) ([]*GranteeCapabilities, annotations.Annotations, error) {
	urlGetViewPermissions, err := c.buildSiteURL(pathViews, viewID, pathPermissions)
	if err != nil {
		return nil, nil, err
	}

	var res permissionsResponse
	annos, err := c.doRequest(ctx, http.MethodGet, urlGetViewPermissions, &res, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get view permissions: %w", err)
	}

	return res.Permissions.GranteeCapabilities, annos, nil
}

// AddViewPermission adds a user permission to a view.
func (c *Client) AddViewPermission(ctx context.Context, viewID, userID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	return c.addPermission(ctx, []string{pathViews, viewID, pathPermissions}, pathUser, userID, capabilityName, capabilityMode)
}

// DeleteViewPermission removes a user permission from a view.
func (c *Client) DeleteViewPermission(ctx context.Context, viewID, userID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	return c.deletePermission(ctx, pathViews, viewID, pathUsers, userID, capabilityName, capabilityMode)
}

// AddViewGroupPermission adds a group permission to a view.
func (c *Client) AddViewGroupPermission(ctx context.Context, viewID, groupID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	return c.addPermission(ctx, []string{pathViews, viewID, pathPermissions}, pathGroup, groupID, capabilityName, capabilityMode)
}

// DeleteViewGroupPermission removes a group permission from a view.
func (c *Client) DeleteViewGroupPermission(ctx context.Context, viewID, groupID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	return c.deletePermission(ctx, pathViews, viewID, pathGroups, groupID, capabilityName, capabilityMode)
}

// =============================================================================
// IDP Configurations API
// =============================================================================

// ListIdpConfigurations returns IDP configurations for the site.
// Returns an error (codes.NotFound) if the endpoint is unavailable, which
// can happen on older on-premises Tableau Server (<2023.3 / API <3.22).
// Callers are responsible for deciding how to handle the unavailable case.
func (c *Client) ListIdpConfigurations(ctx context.Context) ([]*IdpConfiguration, annotations.Annotations, error) {
	urlListIdpConfigurations, err := c.buildSiteURL(pathIdpConfigurations)
	if err != nil {
		return nil, nil, err
	}

	var res idpConfigurationsResponse
	annos, err := c.doRequest(ctx, http.MethodGet, urlListIdpConfigurations, &res, nil)
	if err != nil {
		return nil, annos, err
	}

	return res.SiteAuthConfigurations.SiteAuthConfiguration, annos, nil
}

// ListEnabledIdpConfigurations returns only enabled SAML/OIDC IDP configurations.
// The Tableau API does not support server-side filtering, so this lists all
// configurations and filters client-side.
func (c *Client) ListEnabledIdpConfigurations(ctx context.Context) ([]*IdpConfiguration, annotations.Annotations, error) {
	configs, annos, err := c.ListIdpConfigurations(ctx)
	if err != nil {
		return nil, annos, err
	}

	var enabled []*IdpConfiguration
	for _, cfg := range configs {
		if cfg.Enabled && isAllowedAuthSetting(cfg.AuthSetting) {
			enabled = append(enabled, cfg)
		}
	}

	return enabled, annos, nil
}

// FindIdpConfigurationByName returns the enabled IDP configuration matching the given name
// (case-insensitive). Searches all enabled configs, not just SAML/OPENID.
// Returns nil if no match is found.
func (c *Client) FindIdpConfigurationByName(ctx context.Context, name string) (*IdpConfiguration, annotations.Annotations, error) {
	configs, annos, err := c.ListIdpConfigurations(ctx)
	if err != nil {
		return nil, annos, err
	}

	lowerName := strings.ToLower(name)
	for _, cfg := range configs {
		if cfg.Enabled && strings.ToLower(cfg.IdpConfigurationName) == lowerName {
			return cfg, annos, nil
		}
	}

	return nil, annos, nil
}

// =============================================================================
// HTTP Helpers
// =============================================================================

// addPermission is a shared helper for PUT permission requests (user or group).
func (c *Client) addPermission(ctx context.Context, pathSegments []string, granteeType, granteeID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	urlAddPermission, err := c.buildSiteURL(pathSegments...)
	if err != nil {
		return nil, err
	}

	body := permissionBody(granteeType, granteeID, capabilityName, capabilityMode)

	annos, err := c.doRequest(ctx, http.MethodPut, urlAddPermission, nil, body)
	if err != nil {
		return nil, fmt.Errorf("failed to add %s permission: %w", granteeType, err)
	}

	return annos, nil
}

// deletePermission is a shared helper for DELETE permission requests.
func (c *Client) deletePermission(ctx context.Context, resourcePath, resourceID, granteePath, granteeID, capabilityName, capabilityMode string) (annotations.Annotations, error) {
	urlDeletePermission, err := c.buildSiteURL(resourcePath, resourceID, pathPermissions, granteePath, granteeID, capabilityName, capabilityMode)
	if err != nil {
		return nil, err
	}

	annos, err := c.doRequest(ctx, http.MethodDelete, urlDeletePermission, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to delete permission: %w", err)
	}

	return annos, nil
}

// permissionBody builds the request body for adding a permission (user or group).
func permissionBody(granteeType, granteeID, capabilityName, capabilityMode string) map[string]any {
	return map[string]any{
		"permissions": map[string]any{
			"granteeCapabilities": []map[string]any{
				{
					granteeType: map[string]any{
						"id": granteeID,
					},
					"capabilities": map[string]any{
						"capability": []map[string]any{
							{
								"name": capabilityName,
								"mode": capabilityMode,
							},
						},
					},
				},
			},
		},
	}
}

// IsNotFoundError reports whether err is the error doRequest returns for an
// HTTP 404 response (e.g. GetUser on a deleted/unknown user ID).
func IsNotFoundError(err error) bool {
	return status.Code(err) == codes.NotFound
}

// doRequest executes an HTTP request against the Tableau API. Extra request
// options are applied after the defaults. When Tableau reports that the session
// is gone, it signs in again once and retries the request once.
func (c *Client) doRequest(ctx context.Context, method string, url *url.URL, res, body any, extraOpts ...uhttp.RequestOption) (annotations.Annotations, error) {
	token, generation := c.session.snapshot()

	req, err := c.newRequest(ctx, method, url, token, body, extraOpts)
	if err != nil {
		return nil, err
	}
	rewindable := req.Body == nil || req.GetBody != nil

	annos, tableauErr, err := c.send(req, res)
	if err == nil {
		return annos, nil
	}
	if !rewindable || !isSessionLoss(tableauErr, err) {
		return annos, describeError(method, tableauErr, err)
	}

	renewed, loginErr := c.session.renew(ctx, generation, c.login)
	if loginErr != nil {
		return annos, signInFailure(loginErr)
	}
	if renewed {
		ctxzap.Extract(ctx).Info("tableau session expired; signed in again")
	}

	token, _ = c.session.snapshot()
	req, err = c.newRequest(ctx, method, url, token, body, extraOpts)
	if err != nil {
		return annos, err
	}

	annos, tableauErr, err = c.send(req, res)
	return annos, describeError(method, tableauErr, err)
}

func (c *Client) newRequest(ctx context.Context, method string, url *url.URL, token string, body any, extraOpts []uhttp.RequestOption) (*http.Request, error) {
	reqOpts := []uhttp.RequestOption{
		uhttp.WithAcceptJSONHeader(),
		uhttp.WithContentTypeJSONHeader(),
		uhttp.WithHeader("X-Tableau-Auth", token),
	}
	if body != nil {
		reqOpts = append(reqOpts, uhttp.WithJSONBody(body))
	}
	reqOpts = append(reqOpts, extraOpts...)

	req, err := c.httpClient.NewRequest(ctx, method, url, reqOpts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	return req, nil
}

func (c *Client) send(req *http.Request, res any) (annotations.Annotations, *tableauError, error) {
	var rlData v2.RateLimitDescription
	doOpts := []uhttp.DoOption{
		uhttp.WithRatelimitData(&rlData),
	}
	if res != nil {
		doOpts = append(doOpts, uhttp.WithJSONResponse(res))
	}

	resp, err := c.httpClient.Do(req, doOpts...)
	annos := annotations.New(&rlData)
	if resp != nil {
		defer resp.Body.Close()
	}
	if err == nil {
		return annos, nil, nil
	}

	return annos, parseTableauError(resp), err
}

func isSessionLoss(tableauErr *tableauError, err error) bool {
	return status.Code(err) == codes.Unauthenticated && tableauErr != nil && isSessionLossCode(tableauErr.Code)
}

func describeError(method string, tableauErr *tableauError, err error) error {
	if err == nil {
		return nil
	}
	if detail := tableauErr.String(); detail != "" {
		return fmt.Errorf("%s request failed (%s): %w", method, detail, err)
	}
	return fmt.Errorf("%s request failed: %w", method, err)
}

func signInFailure(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("tableau session expired and sign-in failed: %w", err)
	}
	if code := status.Code(err); code != codes.Unknown && code != codes.OK {
		return fmt.Errorf("tableau session expired and sign-in failed: %w", err)
	}
	return status.Errorf(codes.Unauthenticated, "tableau session expired and sign-in failed: %v", err)
}
