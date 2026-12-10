package tableaumock

import (
	"crypto/rand"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	AllUsersGroupName     = "All Users"
	SystemAccountFullName = "Tableau System Account"

	ContentManagedByOwner               = "ManagedByOwner"
	ContentLockedToProject              = "LockedToProject"
	ContentLockedToProjectWithoutNested = "LockedToProjectWithoutNested"
)

var validSiteRoles = map[string]bool{
	"Creator":                   true,
	"Explorer":                  true,
	"ExplorerCanPublish":        true,
	"SiteAdministratorCreator":  true,
	"SiteAdministratorExplorer": true,
	"Unlicensed":                true,
	"Viewer":                    true,
	"ReadOnly":                  true,
}

type Site struct {
	ID                   string
	ContentURL           string
	Name                 string
	DefaultAuthSetting   string
	TierCreatorCapacity  string
	TierExplorerCapacity string
	TierViewerCapacity   string
	UserQuota            string
}

type User struct {
	ID                 string
	Name               string
	Email              string
	FullName           string
	SiteRole           string
	AuthSetting        string
	IdpConfigurationID string
	ExternalAuthUserID string
	LastLogin          *time.Time
	Hidden             bool
}

type Group struct {
	ID     string
	Name   string
	Domain string
}

func (g Group) IsAllUsers() bool {
	return g.Name == AllUsersGroupName && g.Domain == "local"
}

type Project struct {
	ID                 string
	Name               string
	Description        string
	ContentPermissions string
	ParentProjectID    string
	OwnerID            string
	CreatedAt          time.Time
}

func (p Project) Locked() bool {
	return p.ContentPermissions == ContentLockedToProject || p.ContentPermissions == ContentLockedToProjectWithoutNested
}

type Workbook struct {
	ID         string
	Name       string
	ContentURL string
	ProjectID  string
	OwnerID    string
	ShowTabs   bool
	CreatedAt  time.Time
}

type View struct {
	ID         string
	Name       string
	ContentURL string
	WorkbookID string
	OwnerID    string
	CreatedAt  time.Time
}

type IDP struct {
	ID          string
	Name        string
	AuthSetting string
	Enabled     bool
}

type Store struct {
	mu        sync.RWMutex
	site      Site
	users     *ordered[User]
	groups    *ordered[Group]
	members   map[string][]string
	projects  *ordered[Project]
	workbooks *ordered[Workbook]
	views     *ordered[View]
	idps      *ordered[IDP]
	grants    map[resourceKey][]Grant
	now       func() time.Time
}

type ordered[T any] struct {
	ids   []string
	items map[string]T
}

func newOrdered[T any]() *ordered[T] {
	return &ordered[T]{items: map[string]T{}}
}

func (o *ordered[T]) put(id string, v T) {
	if _, ok := o.items[id]; !ok {
		o.ids = append(o.ids, id)
	}
	o.items[id] = v
}

func (o *ordered[T]) get(id string) (T, bool) {
	v, ok := o.items[id]
	return v, ok
}

func (o *ordered[T]) remove(id string) {
	if _, ok := o.items[id]; !ok {
		return
	}
	delete(o.items, id)
	for i, existing := range o.ids {
		if existing == id {
			o.ids = append(o.ids[:i:i], o.ids[i+1:]...)
			return
		}
	}
}

func (o *ordered[T]) list() []T {
	out := make([]T, 0, len(o.ids))
	for _, id := range o.ids {
		out = append(out, o.items[id])
	}
	return out
}

func NewStore() *Store {
	s := &Store{
		site: Site{
			ID:                 "ba4666cd-d254-5d24-ac08-3030b6d9a193",
			ContentURL:         DefaultSiteContentURL,
			Name:               "Example Site",
			DefaultAuthSetting: "ServerDefault",
		},
		users:     newOrdered[User](),
		groups:    newOrdered[Group](),
		members:   map[string][]string{},
		projects:  newOrdered[Project](),
		workbooks: newOrdered[Workbook](),
		views:     newOrdered[View](),
		idps:      newOrdered[IDP](),
		grants:    map[resourceKey][]Grant{},
		now:       time.Now,
	}
	s.groups.put(allUsersGroupID, Group{ID: allUsersGroupID, Name: AllUsersGroupName, Domain: "local"})
	s.users.put(systemAccountID, User{
		ID:                 systemAccountID,
		Name:               "system@example.com",
		Email:              "system@example.com",
		FullName:           SystemAccountFullName,
		SiteRole:           "ServerAdministrator",
		AuthSetting:        "ServerDefault",
		ExternalAuthUserID: "extauth-system",
		Hidden:             true,
	})
	return s
}

const (
	allUsersGroupID = "9c9ce55c-50ef-592d-80f8-d3adfd37cdaa"
	systemAccountID = "349f73bc-98a7-5ddc-9209-300dc3456643"
)

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Errorf("tableaumock: generate id: %w", err))
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (s *Store) Site() Site {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.site
}

func (s *Store) SetSite(site Site) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if site.ID == "" {
		site.ID = s.site.ID
	}
	if site.ContentURL == "" {
		site.ContentURL = s.site.ContentURL
	}
	s.site = site
}

func (s *Store) SystemAccountID() string { return systemAccountID }

func (s *Store) AllUsersGroupID() string { return allUsersGroupID }

func (s *Store) AddUser(u User) User {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addUserLocked(u)
}

func (s *Store) addUserLocked(u User) User {
	if u.ID == "" {
		u.ID = newID()
	}
	if u.Email == "" && strings.Contains(u.Name, "@") {
		u.Email = u.Name
	}
	if u.FullName == "" {
		u.FullName = u.Name
	}
	if u.SiteRole == "" {
		u.SiteRole = "Unlicensed"
	}
	if u.AuthSetting == "" {
		u.AuthSetting = s.site.DefaultAuthSetting
	}
	if u.ExternalAuthUserID == "" {
		u.ExternalAuthUserID = "extauth-" + u.ID[:8]
	}
	s.users.put(u.ID, u)
	return u
}

func (s *Store) User(id string) (User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.users.get(id)
}

func (s *Store) UserByName(name string) (User, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.userByNameLocked(name)
}

func (s *Store) userByNameLocked(name string) (User, bool) {
	for _, u := range s.users.list() {
		if strings.EqualFold(u.Name, name) {
			return u, true
		}
	}
	return User{}, false
}

func (s *Store) Users() []User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.users.list()
}

func (s *Store) visibleUsersLocked() []User {
	var out []User
	for _, u := range s.users.list() {
		if !u.Hidden {
			out = append(out, u)
		}
	}
	return out
}

func (s *Store) RemoveUser(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.removeUserLocked(id)
}

func (s *Store) removeUserLocked(id string) bool {
	if _, ok := s.users.get(id); !ok {
		return false
	}
	s.users.remove(id)
	for gid, ids := range s.members {
		s.members[gid] = without(ids, id)
	}
	for key, grants := range s.grants {
		var kept []Grant
		for _, g := range grants {
			if g.Grantee != GranteeUser || g.GranteeID != id {
				kept = append(kept, g)
			}
		}
		s.grants[key] = kept
	}
	return true
}

func (s *Store) AddGroup(g Group, memberIDs ...string) Group {
	s.mu.Lock()
	defer s.mu.Unlock()
	if g.ID == "" {
		g.ID = newID()
	}
	if g.Domain == "" {
		g.Domain = "local"
	}
	s.groups.put(g.ID, g)
	for _, uid := range memberIDs {
		s.addMemberLocked(g.ID, uid)
	}
	return g
}

func (s *Store) Group(id string) (Group, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.groups.get(id)
}

func (s *Store) GroupByName(name string) (Group, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, g := range s.groups.list() {
		if g.Name == name {
			return g, true
		}
	}
	return Group{}, false
}

func (s *Store) Groups() []Group {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.groups.list()
}

func (s *Store) AddGroupMember(groupID, userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.addMemberLocked(groupID, userID)
}

func (s *Store) addMemberLocked(groupID, userID string) {
	if contains(s.members[groupID], userID) {
		return
	}
	s.members[groupID] = append(s.members[groupID], userID)
}

func (s *Store) GroupMembers(groupID string) []User {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.groupMembersLocked(groupID)
}

func (s *Store) groupMembersLocked(groupID string) []User {
	g, ok := s.groups.get(groupID)
	if !ok {
		return nil
	}
	if g.IsAllUsers() {
		return s.users.list()
	}
	var out []User
	for _, uid := range s.members[groupID] {
		if u, ok := s.users.get(uid); ok {
			out = append(out, u)
		}
	}
	return out
}

func (s *Store) IsMember(groupID, userID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.isMemberLocked(groupID, userID)
}

func (s *Store) isMemberLocked(groupID, userID string) bool {
	if g, ok := s.groups.get(groupID); ok && g.IsAllUsers() {
		_, exists := s.users.get(userID)
		return exists
	}
	return contains(s.members[groupID], userID)
}

func (s *Store) AddProject(p Project) Project {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.ID == "" {
		p.ID = newID()
	}
	if p.ContentPermissions == "" {
		p.ContentPermissions = ContentManagedByOwner
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = s.now().UTC().Truncate(time.Second)
	}
	s.projects.put(p.ID, p)
	return p
}

func (s *Store) Project(id string) (Project, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.projects.get(id)
}

func (s *Store) ProjectByName(name string) (Project, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.projects.list() {
		if p.Name == name {
			return p, true
		}
	}
	return Project{}, false
}

func (s *Store) Projects() []Project {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.projects.list()
}

func (s *Store) AddWorkbook(w Workbook) Workbook {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w.ID == "" {
		w.ID = newID()
	}
	if w.ContentURL == "" {
		w.ContentURL = slug(w.Name)
	}
	if w.CreatedAt.IsZero() {
		w.CreatedAt = s.now().UTC().Truncate(time.Second)
	}
	s.workbooks.put(w.ID, w)
	return w
}

func (s *Store) Workbook(id string) (Workbook, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.workbooks.get(id)
}

func (s *Store) WorkbookByName(name string) (Workbook, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, w := range s.workbooks.list() {
		if w.Name == name {
			return w, true
		}
	}
	return Workbook{}, false
}

func (s *Store) Workbooks() []Workbook {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.workbooks.list()
}

func (s *Store) AddView(v View) View {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v.ID == "" {
		v.ID = newID()
	}
	if v.ContentURL == "" {
		v.ContentURL = slug(v.Name)
	}
	if v.OwnerID == "" {
		if w, ok := s.workbooks.get(v.WorkbookID); ok {
			v.OwnerID = w.OwnerID
		}
	}
	if v.CreatedAt.IsZero() {
		v.CreatedAt = s.now().UTC().Truncate(time.Second)
	}
	s.views.put(v.ID, v)
	return v
}

func (s *Store) View(id string) (View, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.views.get(id)
}

func (s *Store) ViewByName(name string) (View, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, v := range s.views.list() {
		if v.Name == name {
			return v, true
		}
	}
	return View{}, false
}

func (s *Store) Views() []View {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.views.list()
}

func (s *Store) workbookViewsLocked(workbookID string) []View {
	var out []View
	for _, v := range s.views.list() {
		if v.WorkbookID == workbookID {
			out = append(out, v)
		}
	}
	return out
}

func (s *Store) AddIDP(idp IDP) IDP {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idp.ID == "" {
		idp.ID = newID()
	}
	s.idps.put(idp.ID, idp)
	return idp
}

func (s *Store) IDPs() []IDP {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.idps.list()
}

func contains(ids []string, id string) bool {
	for _, existing := range ids {
		if existing == id {
			return true
		}
	}
	return false
}

func without(ids []string, id string) []string {
	var out []string
	for _, existing := range ids {
		if existing != id {
			out = append(out, existing)
		}
	}
	return out
}

func slug(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			return r
		default:
			return -1
		}
	}, name)
}
