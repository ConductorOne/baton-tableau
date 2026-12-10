package tableaumock

import "strings"

type HandlerFunc func(c *Context) (int, any, error)

type Route struct {
	Method  string
	Pattern string
	Scope   string
	Handler HandlerFunc
}

const (
	ScopePublic   = "public"
	ScopeSession  = "session"
	ScopeUnscoped = ""

	ScopeSitesRead         = "tableau:sites:read"
	ScopeContentRead       = "tableau:content:read"
	ScopeUsersRead         = "tableau:users:read"
	ScopeUsersCreate       = "tableau:users:create"
	ScopeUsersUpdate       = "tableau:users:update"
	ScopeUsersDelete       = "tableau:users:delete"
	ScopeGroupsRead        = "tableau:groups:read"
	ScopeGroupsCreate      = "tableau:groups:create"
	ScopeGroupsUpdate      = "tableau:groups:update"
	ScopeGroupsDelete      = "tableau:groups:delete"
	ScopePermissionsRead   = "tableau:permissions:read"
	ScopePermissionsUpdate = "tableau:permissions:update"
	ScopePermissionsDelete = "tableau:permissions:delete"
)

func defaultRoutes() []Route {
	var routes []Route
	routes = append(routes, authRoutes()...)
	routes = append(routes, siteRoutes()...)
	routes = append(routes, userRoutes()...)
	routes = append(routes, groupRoutes()...)
	routes = append(routes, contentRoutes()...)
	routes = append(routes, permissionRoutes()...)
	return routes
}

func (s *Server) match(method, path string) (Route, map[string]string, *APIError) {
	s.mu.Lock()
	routes := s.routes
	s.mu.Unlock()
	pathMatched := false
	for _, route := range routes {
		params, ok := matchPattern(route.Pattern, path)
		if !ok {
			continue
		}
		if route.Method != method {
			pathMatched = true
			continue
		}
		return route, params, nil
	}
	if pathMatched {
		return Route{}, nil, errMethodNotAllowed(method)
	}
	return Route{}, nil, errUnknownRoute()
}

func matchPattern(pattern, path string) (map[string]string, bool) {
	if pattern == "" || pattern == "*" {
		return map[string]string{}, true
	}
	want := strings.Split(strings.Trim(pattern, "/"), "/")
	got := strings.Split(strings.Trim(path, "/"), "/")
	if len(want) != len(got) {
		return nil, false
	}
	params := map[string]string{}
	for i, seg := range want {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			if got[i] == "" {
				return nil, false
			}
			params[seg[1:len(seg)-1]] = got[i]
			continue
		}
		if seg != got[i] {
			return nil, false
		}
	}
	return params, true
}
