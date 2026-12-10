package tableaumock

import (
	"net/http"
	"strings"
)

var userFilters = filterFields[User]{
	"name":         func(u User) string { return u.Name },
	"siteRole":     func(u User) string { return u.SiteRole },
	"friendlyName": func(u User) string { return u.FullName },
	"domainName":   userDomain,
	"luid":         func(u User) string { return u.ID },
}

func userRoutes() []Route {
	return []Route{
		{Method: http.MethodGet, Pattern: "/sites/{site}/users", Scope: ScopeUsersRead, Handler: handleListUsers},
		{Method: http.MethodPost, Pattern: "/sites/{site}/users", Scope: ScopeUsersCreate, Handler: handleCreateUser},
		{Method: http.MethodGet, Pattern: "/sites/{site}/users/{user}", Scope: ScopeUsersRead, Handler: handleGetUser},
		{Method: http.MethodPut, Pattern: "/sites/{site}/users/{user}", Scope: ScopeUsersUpdate, Handler: handleUpdateUser},
		{Method: http.MethodDelete, Pattern: "/sites/{site}/users/{user}", Scope: ScopeUsersDelete, Handler: handleDeleteUser},
	}
}

func handleListUsers(c *Context) (int, any, error) {
	c.Store.mu.RLock()
	users := c.Store.visibleUsersLocked()
	c.Store.mu.RUnlock()
	items, pag, err := listPage(users, c.R.URL.Query(), userFilters)
	if err != nil {
		return 0, nil, err
	}
	var out wireUsersPage
	out.Pagination = pag
	out.Users.User = toWireUsers(items)
	return http.StatusOK, out, nil
}

func handleGetUser(c *Context) (int, any, error) {
	u, ok := c.Store.User(c.Param("user"))
	if !ok {
		return 0, nil, errUserNotFound(c.Param("user"))
	}
	return http.StatusOK, map[string]any{"user": toWireUser(u)}, nil
}

type userPayload struct {
	User *struct {
		ID                 string `json:"id"`
		Name               string `json:"name"`
		SiteRole           string `json:"siteRole"`
		AuthSetting        string `json:"authSetting"`
		IdpConfigurationID string `json:"idpConfigurationId"`
		FullName           string `json:"fullName"`
		Email              string `json:"email"`
	} `json:"user"`
}

func handleCreateUser(c *Context) (int, any, error) {
	var req userPayload
	if err := c.DecodeJSON(&req); err != nil {
		return 0, nil, err
	}
	if req.User == nil || req.User.Name == "" {
		return 0, nil, errMissingUser()
	}
	u, err := c.Store.createUser(User{
		Name:               req.User.Name,
		SiteRole:           req.User.SiteRole,
		AuthSetting:        req.User.AuthSetting,
		IdpConfigurationID: req.User.IdpConfigurationID,
	})
	if err != nil {
		return 0, nil, err
	}
	c.W.Header().Set("Location", "/api/"+c.Version+"/sites/"+c.Param("site")+"/users/"+u.ID)
	return http.StatusCreated, map[string]any{"user": map[string]string{
		"authSetting":        u.AuthSetting,
		"email":              u.Email,
		"externalAuthUserId": u.ExternalAuthUserID,
		"id":                 u.ID,
		"name":               u.Name,
		"siteRole":           u.SiteRole,
	}}, nil
}

func (s *Store) createUser(u User) (User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !validSiteRoles[u.SiteRole] {
		return User{}, errInvalidSiteRole(u.SiteRole)
	}
	if _, exists := s.userByNameLocked(u.Name); exists {
		return User{}, errUserExists(u.Name, s.site.ID)
	}
	if u.IdpConfigurationID != "" {
		idp, ok := s.idps.get(u.IdpConfigurationID)
		if !ok {
			return User{}, errBadRequest(payloadMalformed + ". (0x5CE10192 : Invalid idpConfigurationId.)")
		}
		if u.AuthSetting == "" {
			u.AuthSetting = idp.AuthSetting
		}
	}
	if u.AuthSetting == "" {
		u.AuthSetting = s.site.DefaultAuthSetting
	}
	if u.IdpConfigurationID == "" {
		for _, idp := range s.idps.list() {
			if idp.AuthSetting == u.AuthSetting {
				u.IdpConfigurationID = idp.ID
				break
			}
		}
	}
	return s.addUserLocked(u), nil
}

func handleUpdateUser(c *Context) (int, any, error) {
	var req userPayload
	if err := c.DecodeJSON(&req); err != nil {
		return 0, nil, err
	}
	if req.User == nil {
		return 0, nil, errMissingUser()
	}
	c.Store.mu.Lock()
	defer c.Store.mu.Unlock()
	u, ok := c.Store.users.get(c.Param("user"))
	if !ok {
		return 0, nil, errUserNotFound(c.Param("user"))
	}
	if req.User.SiteRole != "" {
		if !validSiteRoles[req.User.SiteRole] {
			return 0, nil, errInvalidSiteRole(req.User.SiteRole)
		}
		u.SiteRole = req.User.SiteRole
	}
	if req.User.AuthSetting != "" {
		u.AuthSetting = req.User.AuthSetting
	}
	if req.User.FullName != "" {
		u.FullName = req.User.FullName
	}
	if req.User.Email != "" {
		u.Email = req.User.Email
	}
	if req.User.Name != "" && !strings.EqualFold(req.User.Name, u.Name) {
		u.Name = req.User.Name
	}
	c.Store.users.put(u.ID, u)
	resp := map[string]string{
		"email":    u.Email,
		"fullName": u.FullName,
		"name":     u.Name,
		"siteRole": u.SiteRole,
	}
	if req.User.AuthSetting != "" {
		resp["authSetting"] = u.AuthSetting
	}
	return http.StatusOK, map[string]any{"user": resp}, nil
}

func handleDeleteUser(c *Context) (int, any, error) {
	if !c.Store.RemoveUser(c.Param("user")) {
		return 0, nil, errUserNotFound(c.Param("user"))
	}
	return http.StatusNoContent, nil, nil
}
