package tableaumock

import (
	"strconv"
	"time"
)

type wireError struct {
	Error wireErrorBody `json:"error"`
}

type wireErrorBody struct {
	Summary string `json:"summary"`
	Detail  string `json:"detail"`
	Code    string `json:"code"`
}

type wirePagination struct {
	PageNumber     string `json:"pageNumber"`
	PageSize       string `json:"pageSize"`
	TotalAvailable string `json:"totalAvailable"`
}

type wireID struct {
	ID string `json:"id"`
}

type wireName struct {
	Name string `json:"name"`
}

type wireUser struct {
	Domain             *wireName `json:"domain,omitempty"`
	AuthSetting        string    `json:"authSetting,omitempty"`
	Email              string    `json:"email,omitempty"`
	ExternalAuthUserID string    `json:"externalAuthUserId,omitempty"`
	FullName           string    `json:"fullName,omitempty"`
	ID                 string    `json:"id,omitempty"`
	IdpConfigurationID string    `json:"idpConfigurationId,omitempty"`
	Language           string    `json:"language,omitempty"`
	LastLogin          string    `json:"lastLogin,omitempty"`
	Locale             *string   `json:"locale,omitempty"`
	Name               string    `json:"name,omitempty"`
	SiteRole           string    `json:"siteRole,omitempty"`
}

func userDomain(u User) string {
	switch u.AuthSetting {
	case "TableauIDWithMFA":
		return "TABID_WITH_MFA"
	case "ServerDefault":
		return "external"
	default:
		return u.AuthSetting
	}
}

func toWireUser(u User) wireUser {
	empty := ""
	w := wireUser{
		Domain:             &wireName{Name: userDomain(u)},
		AuthSetting:        u.AuthSetting,
		Email:              u.Email,
		ExternalAuthUserID: u.ExternalAuthUserID,
		FullName:           u.FullName,
		ID:                 u.ID,
		IdpConfigurationID: u.IdpConfigurationID,
		Language:           "en",
		Locale:             &empty,
		Name:               u.Name,
		SiteRole:           u.SiteRole,
	}
	if u.LastLogin != nil {
		w.LastLogin = u.LastLogin.UTC().Format(time.RFC3339)
	}
	return w
}

func toWireUsers(users []User) []wireUser {
	out := make([]wireUser, 0, len(users))
	for _, u := range users {
		out = append(out, toWireUser(u))
	}
	return out
}

type wireUsersPage struct {
	Pagination wirePagination `json:"pagination"`
	Users      struct {
		User []wireUser `json:"user,omitempty"`
	} `json:"users"`
}

type wireGroup struct {
	Domain wireName `json:"domain"`
	ID     string   `json:"id"`
	Name   string   `json:"name"`
}

func toWireGroup(g Group) wireGroup {
	return wireGroup{Domain: wireName{Name: g.Domain}, ID: g.ID, Name: g.Name}
}

type wireGroupsPage struct {
	Pagination wirePagination `json:"pagination"`
	Groups     struct {
		Group []wireGroup `json:"group,omitempty"`
	} `json:"groups"`
}

type wireProject struct {
	Owner              *wireID `json:"owner,omitempty"`
	ContentPermissions string  `json:"contentPermissions"`
	CreatedAt          string  `json:"createdAt"`
	Description        string  `json:"description"`
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	ParentProjectID    string  `json:"parentProjectId,omitempty"`
	UpdatedAt          string  `json:"updatedAt"`
}

func toWireProject(p Project) wireProject {
	ts := p.CreatedAt.Format(time.RFC3339)
	w := wireProject{
		ContentPermissions: p.ContentPermissions,
		CreatedAt:          ts,
		Description:        p.Description,
		ID:                 p.ID,
		Name:               p.Name,
		ParentProjectID:    p.ParentProjectID,
		UpdatedAt:          ts,
	}
	if p.OwnerID != "" {
		w.Owner = &wireID{ID: p.OwnerID}
	}
	return w
}

type wireProjectsPage struct {
	Pagination wirePagination `json:"pagination"`
	Projects   struct {
		Project []wireProject `json:"project,omitempty"`
	} `json:"projects"`
}

type wireProjectRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type wireLocation struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	Type string `json:"type"`
}

type wireOwner struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

type wireViewList struct {
	View []wireView `json:"view,omitempty"`
}

type wireWorkbook struct {
	Project       *wireProjectRef `json:"project,omitempty"`
	Location      *wireLocation   `json:"location,omitempty"`
	Owner         *wireOwner      `json:"owner,omitempty"`
	Tags          struct{}        `json:"tags"`
	Views         *wireViewList   `json:"views,omitempty"`
	ContentURL    string          `json:"contentUrl"`
	CreatedAt     string          `json:"createdAt"`
	DefaultViewID string          `json:"defaultViewId,omitempty"`
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	ShowTabs      string          `json:"showTabs"`
	Size          string          `json:"size"`
	UpdatedAt     string          `json:"updatedAt"`
}

type wireWorkbooksPage struct {
	Pagination wirePagination `json:"pagination"`
	Workbooks  struct {
		Workbook []wireWorkbook `json:"workbook,omitempty"`
	} `json:"workbooks"`
}

type wireView struct {
	Workbook    *wireID       `json:"workbook,omitempty"`
	Owner       *wireID       `json:"owner,omitempty"`
	Project     *wireID       `json:"project,omitempty"`
	Tags        struct{}      `json:"tags"`
	Location    *wireLocation `json:"location,omitempty"`
	ContentURL  string        `json:"contentUrl"`
	CreatedAt   string        `json:"createdAt"`
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	UpdatedAt   string        `json:"updatedAt"`
	ViewURLName string        `json:"viewUrlName"`
}

type wireViewsPage struct {
	Pagination wirePagination `json:"pagination"`
	Views      wireViewList   `json:"views"`
}

func (s *Store) toWireWorkbookLocked(w Workbook) wireWorkbook {
	ts := w.CreatedAt.Format(time.RFC3339)
	out := wireWorkbook{
		ContentURL: w.ContentURL,
		CreatedAt:  ts,
		ID:         w.ID,
		Name:       w.Name,
		ShowTabs:   strconv.FormatBool(w.ShowTabs),
		Size:       "1",
		UpdatedAt:  ts,
	}
	if p, ok := s.projects.get(w.ProjectID); ok {
		out.Project = &wireProjectRef{ID: p.ID, Name: p.Name}
		out.Location = &wireLocation{ID: p.ID, Name: p.Name, Type: "Project"}
	}
	if w.OwnerID != "" {
		owner := &wireOwner{ID: w.OwnerID}
		if u, ok := s.users.get(w.OwnerID); ok {
			owner.Name = u.Name
		}
		out.Owner = owner
	}
	if views := s.workbookViewsLocked(w.ID); len(views) > 0 {
		out.DefaultViewID = views[0].ID
	}
	return out
}

func toWireViewShort(v View) wireView {
	ts := v.CreatedAt.Format(time.RFC3339)
	return wireView{
		ContentURL:  v.ContentURL,
		CreatedAt:   ts,
		ID:          v.ID,
		Name:        v.Name,
		UpdatedAt:   ts,
		ViewURLName: v.Name,
	}
}

func (s *Store) toWireViewLocked(v View) wireView {
	out := toWireViewShort(v)
	out.Workbook = &wireID{ID: v.WorkbookID}
	if v.OwnerID != "" {
		out.Owner = &wireID{ID: v.OwnerID}
	}
	if w, ok := s.workbooks.get(v.WorkbookID); ok && w.ProjectID != "" {
		out.Project = &wireID{ID: w.ProjectID}
		out.Location = &wireLocation{ID: w.ProjectID, Type: "Project"}
	}
	return out
}

type wireCapability struct {
	Mode string `json:"mode"`
	Name string `json:"name"`
}

type wireGranteeCapabilities struct {
	Group        *wireID `json:"group,omitempty"`
	User         *wireID `json:"user,omitempty"`
	Capabilities struct {
		Capability []wireCapability `json:"capability"`
	} `json:"capabilities"`
}

type wireResourceRef struct {
	Owner *wireID `json:"owner,omitempty"`
	ID    string  `json:"id"`
	Name  string  `json:"name"`
}

type wirePermissions struct {
	Project             *wireResourceRef          `json:"project,omitempty"`
	Workbook            *wireResourceRef          `json:"workbook,omitempty"`
	View                *wireResourceRef          `json:"view,omitempty"`
	GranteeCapabilities []wireGranteeCapabilities `json:"granteeCapabilities,omitempty"`
}

type wirePermissionsDoc struct {
	Permissions wirePermissions `json:"permissions"`
}

func (s *Store) permissionsDoc(kind ResourceKind, resourceID string) (wirePermissionsDoc, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.checkResourceLocked(kind, resourceID); err != nil {
		return wirePermissionsDoc{}, err
	}
	var doc wirePermissionsDoc
	switch kind {
	case ResourceProject, ResourceDefaultWorkbook:
		p, _ := s.projects.get(resourceID)
		doc.Permissions.Project = refWithOwner(p.ID, p.Name, p.OwnerID)
	case ResourceWorkbook:
		w, _ := s.workbooks.get(resourceID)
		doc.Permissions.Workbook = refWithOwner(w.ID, w.Name, w.OwnerID)
	case ResourceView:
		v, _ := s.views.get(resourceID)
		doc.Permissions.View = refWithOwner(v.ID, v.Name, v.OwnerID)
	}
	type granteeKey struct {
		kind GranteeKind
		id   string
	}
	index := map[granteeKey]int{}
	for _, g := range s.grants[resourceKey{kind, resourceID}] {
		k := granteeKey{g.Grantee, g.GranteeID}
		i, ok := index[k]
		if !ok {
			entry := wireGranteeCapabilities{}
			if g.Grantee == GranteeUser {
				entry.User = &wireID{ID: g.GranteeID}
			} else {
				entry.Group = &wireID{ID: g.GranteeID}
			}
			doc.Permissions.GranteeCapabilities = append(doc.Permissions.GranteeCapabilities, entry)
			i = len(doc.Permissions.GranteeCapabilities) - 1
			index[k] = i
		}
		caps := &doc.Permissions.GranteeCapabilities[i].Capabilities
		caps.Capability = append(caps.Capability, wireCapability{Mode: g.Mode, Name: g.Capability})
	}
	return doc, nil
}

func refWithOwner(id, name, ownerID string) *wireResourceRef {
	ref := &wireResourceRef{ID: id, Name: name}
	if ownerID != "" {
		ref.Owner = &wireID{ID: ownerID}
	}
	return ref
}

type wireSite struct {
	AdminMode            string `json:"adminMode"`
	ContentURL           string `json:"contentUrl"`
	ID                   string `json:"id"`
	Name                 string `json:"name"`
	State                string `json:"state"`
	TierCreatorCapacity  string `json:"tierCreatorCapacity,omitempty"`
	TierExplorerCapacity string `json:"tierExplorerCapacity,omitempty"`
	TierViewerCapacity   string `json:"tierViewerCapacity,omitempty"`
	UserQuota            string `json:"userQuota,omitempty"`
}

func toWireSite(s Site) wireSite {
	return wireSite{
		AdminMode:            "ContentAndUsers",
		ContentURL:           s.ContentURL,
		ID:                   s.ID,
		Name:                 s.Name,
		State:                "Active",
		TierCreatorCapacity:  s.TierCreatorCapacity,
		TierExplorerCapacity: s.TierExplorerCapacity,
		TierViewerCapacity:   s.TierViewerCapacity,
		UserQuota:            s.UserQuota,
	}
}

type wireIDP struct {
	AuthSetting          string `json:"authSetting"`
	Enabled              bool   `json:"enabled"`
	IdpConfigurationID   string `json:"idpConfigurationId"`
	IdpConfigurationName string `json:"idpConfigurationName"`
}
