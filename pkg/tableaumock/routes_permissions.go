package tableaumock

import "net/http"

type permissionTarget struct {
	kind ResourceKind
	base string
}

var permissionTargets = []permissionTarget{
	{ResourceProject, "/sites/{site}/projects/{resource}/permissions"},
	{ResourceDefaultWorkbook, "/sites/{site}/projects/{resource}/default-permissions/workbooks"},
	{ResourceWorkbook, "/sites/{site}/workbooks/{resource}/permissions"},
	{ResourceView, "/sites/{site}/views/{resource}/permissions"},
}

func permissionRoutes() []Route {
	var routes []Route
	for _, t := range permissionTargets {
		routes = append(routes,
			Route{Method: http.MethodGet, Pattern: t.base, Scope: ScopePermissionsRead, Handler: getPermissions(t.kind)},
			Route{Method: http.MethodPut, Pattern: t.base, Scope: ScopePermissionsUpdate, Handler: putPermissions(t.kind)},
			Route{Method: http.MethodDelete, Pattern: t.base + "/users/{grantee}/{capability}/{mode}", Scope: ScopePermissionsDelete, Handler: deletePermission(t.kind, GranteeUser)},
			Route{Method: http.MethodDelete, Pattern: t.base + "/groups/{grantee}/{capability}/{mode}", Scope: ScopePermissionsDelete, Handler: deletePermission(t.kind, GranteeGroup)},
		)
	}
	return routes
}

func getPermissions(kind ResourceKind) HandlerFunc {
	return func(c *Context) (int, any, error) {
		doc, err := c.Store.permissionsDoc(kind, c.Param("resource"))
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, doc, nil
	}
}

type permissionsPayload struct {
	Permissions *struct {
		GranteeCapabilities []struct {
			User         *wireID `json:"user"`
			Group        *wireID `json:"group"`
			Capabilities struct {
				Capability []wireCapability `json:"capability"`
			} `json:"capabilities"`
		} `json:"granteeCapabilities"`
	} `json:"permissions"`
}

func putPermissions(kind ResourceKind) HandlerFunc {
	return func(c *Context) (int, any, error) {
		resourceID := c.Param("resource")
		var req permissionsPayload
		if err := c.DecodeJSON(&req); err != nil {
			return 0, nil, err
		}
		var grants []Grant
		if req.Permissions != nil {
			for _, gc := range req.Permissions.GranteeCapabilities {
				var grantee GranteeKind
				var granteeID string
				switch {
				case gc.User != nil:
					grantee, granteeID = GranteeUser, gc.User.ID
				case gc.Group != nil:
					grantee, granteeID = GranteeGroup, gc.Group.ID
				default:
					return 0, nil, errBadRequest(payloadMalformed)
				}
				for _, capability := range gc.Capabilities.Capability {
					grants = append(grants, Grant{
						Resource:   kind,
						ResourceID: resourceID,
						Grantee:    grantee,
						GranteeID:  granteeID,
						Capability: capability.Name,
						Mode:       capability.Mode,
					})
				}
			}
		}
		if err := c.Store.putPermissions(kind, resourceID, grants); err != nil {
			return 0, nil, err
		}
		doc, err := c.Store.permissionsDoc(kind, resourceID)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, doc, nil
	}
}

func deletePermission(kind ResourceKind, grantee GranteeKind) HandlerFunc {
	return func(c *Context) (int, any, error) {
		err := c.Store.deletePermission(Grant{
			Resource:   kind,
			ResourceID: c.Param("resource"),
			Grantee:    grantee,
			GranteeID:  c.Param("grantee"),
			Capability: c.Param("capability"),
			Mode:       c.Param("mode"),
		})
		if err != nil {
			return 0, nil, err
		}
		return http.StatusNoContent, nil, nil
	}
}
