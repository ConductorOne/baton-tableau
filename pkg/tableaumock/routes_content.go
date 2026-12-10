package tableaumock

import "net/http"

var projectFilters = filterFields[Project]{
	"name":            func(p Project) string { return p.Name },
	"parentProjectId": func(p Project) string { return p.ParentProjectID },
}

func siteRoutes() []Route {
	return []Route{
		{Method: http.MethodGet, Pattern: "/sites/{site}", Scope: ScopeSitesRead, Handler: handleGetSite},
		{Method: http.MethodGet, Pattern: "/sites/{site}/site-auth-configurations", Scope: ScopeUnscoped, Handler: handleListIDPs},
	}
}

func contentRoutes() []Route {
	return []Route{
		{Method: http.MethodGet, Pattern: "/sites/{site}/projects", Scope: ScopeContentRead, Handler: handleListProjects},
		{Method: http.MethodGet, Pattern: "/sites/{site}/workbooks", Scope: ScopeContentRead, Handler: handleListWorkbooks},
		{Method: http.MethodGet, Pattern: "/sites/{site}/workbooks/{workbook}", Scope: ScopeContentRead, Handler: handleGetWorkbook},
		{Method: http.MethodGet, Pattern: "/sites/{site}/workbooks/{workbook}/views", Scope: ScopeContentRead, Handler: handleListWorkbookViews},
		{Method: http.MethodGet, Pattern: "/sites/{site}/views", Scope: ScopeContentRead, Handler: handleListViews},
	}
}

func handleGetSite(c *Context) (int, any, error) {
	return http.StatusOK, map[string]any{"site": toWireSite(c.Store.Site())}, nil
}

func handleListIDPs(c *Context) (int, any, error) {
	var list []wireIDP
	for _, idp := range c.Store.IDPs() {
		list = append(list, wireIDP{
			AuthSetting:          idp.AuthSetting,
			Enabled:              idp.Enabled,
			IdpConfigurationID:   idp.ID,
			IdpConfigurationName: idp.Name,
		})
	}
	var out struct {
		SiteAuthConfigurations struct {
			SiteAuthConfiguration []wireIDP `json:"siteAuthConfiguration,omitempty"`
		} `json:"siteAuthConfigurations"`
	}
	out.SiteAuthConfigurations.SiteAuthConfiguration = list
	return http.StatusOK, out, nil
}

func handleListProjects(c *Context) (int, any, error) {
	items, pag, err := listPage(c.Store.Projects(), c.R.URL.Query(), projectFilters)
	if err != nil {
		return 0, nil, err
	}
	var out wireProjectsPage
	out.Pagination = pag
	for _, p := range items {
		out.Projects.Project = append(out.Projects.Project, toWireProject(p))
	}
	return http.StatusOK, out, nil
}

func (s *Store) workbookFilters() filterFields[Workbook] {
	return filterFields[Workbook]{
		"name": func(w Workbook) string { return w.Name },
		"projectName": func(w Workbook) string {
			p, _ := s.projects.get(w.ProjectID)
			return p.Name
		},
		"ownerName": func(w Workbook) string {
			u, _ := s.users.get(w.OwnerID)
			return u.Name
		},
	}
}

func (s *Store) viewFilters() filterFields[View] {
	return filterFields[View]{
		"name": func(v View) string { return v.Name },
		"workbookName": func(v View) string {
			w, _ := s.workbooks.get(v.WorkbookID)
			return w.Name
		},
		"projectName": func(v View) string {
			w, _ := s.workbooks.get(v.WorkbookID)
			p, _ := s.projects.get(w.ProjectID)
			return p.Name
		},
	}
}

func handleListWorkbooks(c *Context) (int, any, error) {
	s := c.Store
	s.mu.RLock()
	defer s.mu.RUnlock()
	items, pag, err := listPage(s.workbooks.list(), c.R.URL.Query(), s.workbookFilters())
	if err != nil {
		return 0, nil, err
	}
	var out wireWorkbooksPage
	out.Pagination = pag
	for _, w := range items {
		out.Workbooks.Workbook = append(out.Workbooks.Workbook, s.toWireWorkbookLocked(w))
	}
	return http.StatusOK, out, nil
}

func handleGetWorkbook(c *Context) (int, any, error) {
	s := c.Store
	s.mu.RLock()
	defer s.mu.RUnlock()
	w, ok := s.workbooks.get(c.Param("workbook"))
	if !ok {
		return 0, nil, errWorkbookNotFound(c.Param("workbook"))
	}
	out := s.toWireWorkbookLocked(w)
	views := &wireViewList{}
	for _, v := range s.workbookViewsLocked(w.ID) {
		views.View = append(views.View, toWireViewShort(v))
	}
	out.Views = views
	return http.StatusOK, map[string]any{"workbook": out}, nil
}

func handleListWorkbookViews(c *Context) (int, any, error) {
	s := c.Store
	s.mu.RLock()
	defer s.mu.RUnlock()
	w, ok := s.workbooks.get(c.Param("workbook"))
	if !ok {
		return 0, nil, errWorkbookNotFound(c.Param("workbook"))
	}
	var out struct {
		Views wireViewList `json:"views"`
	}
	for _, v := range s.workbookViewsLocked(w.ID) {
		out.Views.View = append(out.Views.View, toWireViewShort(v))
	}
	return http.StatusOK, out, nil
}

func handleListViews(c *Context) (int, any, error) {
	s := c.Store
	s.mu.RLock()
	defer s.mu.RUnlock()
	items, pag, err := listPage(s.views.list(), c.R.URL.Query(), s.viewFilters())
	if err != nil {
		return 0, nil, err
	}
	var out wireViewsPage
	out.Pagination = pag
	for _, v := range items {
		out.Views.View = append(out.Views.View, s.toWireViewLocked(v))
	}
	return http.StatusOK, out, nil
}
