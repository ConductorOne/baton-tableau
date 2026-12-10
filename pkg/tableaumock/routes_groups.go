package tableaumock

import "net/http"

var groupFilters = filterFields[Group]{
	"name":       func(g Group) string { return g.Name },
	"domainName": func(g Group) string { return g.Domain },
}

var groupUserFilters = filterFields[User]{
	"name":     func(u User) string { return u.Name },
	"siteRole": func(u User) string { return u.SiteRole },
}

func groupRoutes() []Route {
	return []Route{
		{Method: http.MethodGet, Pattern: "/sites/{site}/groups", Scope: ScopeGroupsRead, Handler: handleListGroups},
		{Method: http.MethodPost, Pattern: "/sites/{site}/groups", Scope: ScopeGroupsCreate, Handler: handleCreateGroup},
		{Method: http.MethodDelete, Pattern: "/sites/{site}/groups/{group}", Scope: ScopeGroupsDelete, Handler: handleDeleteGroup},
		{Method: http.MethodGet, Pattern: "/sites/{site}/groups/{group}/users", Scope: ScopeGroupsRead, Handler: handleListGroupUsers},
		{Method: http.MethodPost, Pattern: "/sites/{site}/groups/{group}/users", Scope: ScopeGroupsUpdate, Handler: handleAddGroupUser},
		{Method: http.MethodDelete, Pattern: "/sites/{site}/groups/{group}/users/{user}", Scope: ScopeGroupsUpdate, Handler: handleRemoveGroupUser},
	}
}

func handleListGroups(c *Context) (int, any, error) {
	items, pag, err := listPage(c.Store.Groups(), c.R.URL.Query(), groupFilters)
	if err != nil {
		return 0, nil, err
	}
	var out wireGroupsPage
	out.Pagination = pag
	for _, g := range items {
		out.Groups.Group = append(out.Groups.Group, toWireGroup(g))
	}
	return http.StatusOK, out, nil
}

func handleCreateGroup(c *Context) (int, any, error) {
	var req struct {
		Group *struct {
			Name string `json:"name"`
		} `json:"group"`
	}
	if err := c.DecodeJSON(&req); err != nil {
		return 0, nil, err
	}
	if req.Group == nil || req.Group.Name == "" {
		return 0, nil, errBadRequest(payloadMalformed + ". (0x5CE10192 : Missing group information in the request.)")
	}
	if _, exists := c.Store.GroupByName(req.Group.Name); exists {
		return 0, nil, errGroupNameConflict(req.Group.Name)
	}
	g := c.Store.AddGroup(Group{Name: req.Group.Name})
	c.W.Header().Set("Location", "/api/"+c.Version+"/sites/"+c.Param("site")+"/groups/"+g.ID)
	return http.StatusCreated, map[string]any{"group": toWireGroup(g)}, nil
}

func handleDeleteGroup(c *Context) (int, any, error) {
	s := c.Store
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.groups.get(c.Param("group"))
	if !ok {
		return 0, nil, errGroupNotFound(c.Param("group"))
	}
	if g.IsAllUsers() {
		return 0, nil, errAllUsersImmutable()
	}
	s.groups.remove(g.ID)
	delete(s.members, g.ID)
	for key, grants := range s.grants {
		var kept []Grant
		for _, gr := range grants {
			if gr.Grantee != GranteeGroup || gr.GranteeID != g.ID {
				kept = append(kept, gr)
			}
		}
		s.grants[key] = kept
	}
	return http.StatusNoContent, nil, nil
}

func handleListGroupUsers(c *Context) (int, any, error) {
	groupID := c.Param("group")
	if _, ok := c.Store.Group(groupID); !ok {
		return 0, nil, errGroupNotFound(groupID)
	}
	items, pag, err := listPage(c.Store.GroupMembers(groupID), c.R.URL.Query(), groupUserFilters)
	if err != nil {
		return 0, nil, err
	}
	var out wireUsersPage
	out.Pagination = pag
	out.Users.User = toWireUsers(items)
	return http.StatusOK, out, nil
}

func handleAddGroupUser(c *Context) (int, any, error) {
	var req userPayload
	if err := c.DecodeJSON(&req); err != nil || req.User == nil || req.User.ID == "" {
		return 0, nil, errMissingUser()
	}
	s := c.Store
	s.mu.Lock()
	defer s.mu.Unlock()
	groupID := c.Param("group")
	if _, ok := s.groups.get(groupID); !ok {
		return 0, nil, errGroupNotFound(groupID)
	}
	u, ok := s.users.get(req.User.ID)
	if !ok {
		return 0, nil, errUserNotFound(req.User.ID)
	}
	if s.isMemberLocked(groupID, u.ID) {
		return 0, nil, errAlreadyMember(u.ID, groupID)
	}
	s.addMemberLocked(groupID, u.ID)
	return http.StatusOK, map[string]any{"user": map[string]string{
		"id":          u.ID,
		"name":        u.Name,
		"siteRole":    u.SiteRole,
		"authSetting": u.AuthSetting,
	}}, nil
}

func handleRemoveGroupUser(c *Context) (int, any, error) {
	s := c.Store
	s.mu.Lock()
	defer s.mu.Unlock()
	groupID, userID := c.Param("group"), c.Param("user")
	g, ok := s.groups.get(groupID)
	if !ok {
		return 0, nil, errGroupNotFound(groupID)
	}
	if g.IsAllUsers() {
		return 0, nil, errAllUsersImmutable()
	}
	if _, ok := s.users.get(userID); !ok || !s.isMemberLocked(groupID, userID) {
		return 0, nil, errUserNotFound(userID)
	}
	s.members[groupID] = without(s.members[groupID], userID)
	return http.StatusNoContent, nil, nil
}
