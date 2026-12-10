package connector

import (
	"context"
	"fmt"
	"os"
	"slices"
	"testing"

	v2 "github.com/conductorone/baton-sdk/pb/c1/connector/v2"
	"github.com/conductorone/baton-sdk/pkg/connectorbuilder"
	"github.com/conductorone/baton-sdk/pkg/pagination"
	ent "github.com/conductorone/baton-sdk/pkg/types/entitlement"
	rs "github.com/conductorone/baton-sdk/pkg/types/resource"
	"github.com/conductorone/baton-tableau/pkg/client"
	"github.com/conductorone/baton-tableau/pkg/tableaumock"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	_ = os.Setenv("BATON_DISABLE_HTTP_CACHE", "true")
	os.Exit(m.Run())
}

type mockAuth struct {
	name string
	cfg  client.Config
}

func patConfig() client.Config {
	return client.Config{PersonalAccessToken: &client.PersonalAccessToken{
		Name:   tableaumock.DefaultPATName,
		Secret: tableaumock.DefaultPATSecret,
	}}
}

func connectedAppConfig() client.Config {
	return client.Config{ConnectedApp: &client.ConnectedApp{
		ClientID:    tableaumock.DefaultClientID,
		SecretID:    tableaumock.DefaultSecretID,
		SecretValue: tableaumock.DefaultSecretValue,
		Username:    tableaumock.DefaultUsername,
	}}
}

func mockAuthMethods() []mockAuth {
	return []mockAuth{
		{name: "pat", cfg: patConfig()},
		{name: "connected app", cfg: connectedAppConfig()},
	}
}

type mockEnv struct {
	srv    *tableaumock.Server
	client *client.Client
	auth   mockAuth
	tb     testing.TB
}

func (e *mockEnv) t() testing.TB {
	return e.tb
}

func (e *mockEnv) connector() *Connector {
	return &Connector{client: e.client}
}

func newMockServer(t *testing.T, opts ...tableaumock.Option) *tableaumock.Server {
	t.Helper()
	return tableaumock.New(t, opts...)
}

func tryMockClient(srv *tableaumock.Server, cfg client.Config) (*client.Client, error) {
	cfg.SiteID = tableaumock.DefaultSiteContentURL
	cfg.BaseURLOverride = srv.BaseURL()
	return client.New(context.Background(), cfg)
}

func newMockClient(t *testing.T, srv *tableaumock.Server, cfg client.Config) *client.Client {
	t.Helper()
	c, err := tryMockClient(srv, cfg)
	require.NoError(t, err)
	return c
}

func newMockEnv(t *testing.T, auth mockAuth, opts ...tableaumock.Option) *mockEnv {
	t.Helper()
	srv := newMockServer(t, opts...)
	return &mockEnv{srv: srv, client: newMockClient(t, srv, auth.cfg), auth: auth, tb: t}
}

func forEachAuth(t *testing.T, fn func(t *testing.T, env *mockEnv)) {
	t.Helper()
	for _, auth := range mockAuthMethods() {
		t.Run(auth.name, func(t *testing.T) {
			t.Parallel()
			fn(t, newMockEnv(t, auth))
		})
	}
}

func forEachAuthStore(t *testing.T, fn func(t *testing.T, env *mockEnv), newStore func() *tableaumock.Store) {
	t.Helper()
	for _, auth := range mockAuthMethods() {
		t.Run(auth.name, func(t *testing.T) {
			t.Parallel()
			fn(t, newMockEnv(t, auth, tableaumock.WithStore(newStore())))
		})
	}
}

type snapshot struct {
	resources    map[string][]*v2.Resource
	entitlements map[string][]*v2.Entitlement
	static       map[string][]*v2.Entitlement
	grants       map[string][]*v2.Grant
}

func (s *snapshot) find(t *testing.T, typeID, name string) *v2.Resource {
	t.Helper()
	for _, r := range s.resources[typeID] {
		if r.DisplayName == name {
			return r
		}
	}
	require.FailNowf(t, "resource not found", "%s %q", typeID, name)
	return nil
}

func (s *snapshot) grantsOf(r *v2.Resource) []*v2.Grant {
	return s.grants[resourceKey(r.Id)]
}

func resourceKey(id *v2.ResourceId) string {
	return id.ResourceType + ":" + id.Resource
}

func grantPairs(grants []*v2.Grant) []string {
	out := make([]string, 0, len(grants))
	for _, g := range grants {
		out = append(out, fmt.Sprintf("%s|%s:%s", g.GetEntitlement().GetId(), g.GetPrincipal().GetId().GetResourceType(), g.GetPrincipal().GetId().GetResource()))
	}
	slices.Sort(out)
	return out
}

func entitlementIDs(ents []*v2.Entitlement) []string {
	out := make([]string, 0, len(ents))
	for _, e := range ents {
		out = append(out, e.GetId())
	}
	slices.Sort(out)
	return out
}

func resourceNames(resources []*v2.Resource) []string {
	out := make([]string, 0, len(resources))
	for _, r := range resources {
		out = append(out, r.DisplayName)
	}
	slices.Sort(out)
	return out
}

func pageAll[T any](fetch func(token string) ([]T, *rs.SyncOpResults, error)) ([]T, error) {
	var all []T
	token := ""
	for {
		items, results, err := fetch(token)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if results == nil || results.NextPageToken == "" {
			return all, nil
		}
		token = results.NextPageToken
	}
}

func listAll(ctx context.Context, s connectorbuilder.ResourceSyncerV2, parent *v2.ResourceId) ([]*v2.Resource, error) {
	return pageAll(func(token string) ([]*v2.Resource, *rs.SyncOpResults, error) {
		return s.List(ctx, parent, rs.SyncOpAttrs{PageToken: pagination.Token{Token: token}})
	})
}

func grantsAll(ctx context.Context, s connectorbuilder.ResourceSyncerV2, r *v2.Resource) ([]*v2.Grant, error) {
	return pageAll(func(token string) ([]*v2.Grant, *rs.SyncOpResults, error) {
		return s.Grants(ctx, r, rs.SyncOpAttrs{PageToken: pagination.Token{Token: token}})
	})
}

func trySync(ctx context.Context, c *Connector) (*snapshot, error) {
	snap := &snapshot{
		resources:    map[string][]*v2.Resource{},
		entitlements: map[string][]*v2.Entitlement{},
		static:       map[string][]*v2.Entitlement{},
		grants:       map[string][]*v2.Grant{},
	}
	syncers := map[string]connectorbuilder.ResourceSyncerV2{}
	for _, s := range c.ResourceSyncers(ctx) {
		syncers[s.ResourceType(ctx).Id] = s
	}

	list := func(typeID string, parent *v2.ResourceId) error {
		found, err := listAll(ctx, syncers[typeID], parent)
		if err != nil {
			return fmt.Errorf("list %s: %w", typeID, err)
		}
		snap.resources[typeID] = append(snap.resources[typeID], found...)
		return nil
	}

	for _, typeID := range []string{resourceTypeSite.Id, resourceTypeLicense.Id, resourceTypeWorkbook.Id} {
		if err := list(typeID, nil); err != nil {
			return nil, err
		}
	}
	for _, site := range snap.resources[resourceTypeSite.Id] {
		for _, typeID := range []string{resourceTypeUser.Id, resourceTypeGroup.Id, resourceTypeProject.Id} {
			if err := list(typeID, site.Id); err != nil {
				return nil, err
			}
		}
	}
	for _, wb := range snap.resources[resourceTypeWorkbook.Id] {
		if err := list(resourceTypeView.Id, wb.Id); err != nil {
			return nil, err
		}
	}

	for typeID, s := range syncers {
		if static, ok := s.(connectorbuilder.StaticEntitlementSyncerV2); ok {
			ents, _, err := static.StaticEntitlements(ctx, rs.SyncOpAttrs{})
			if err != nil {
				return nil, fmt.Errorf("static entitlements %s: %w", typeID, err)
			}
			snap.static[typeID] = ents
		}
		if typeID == resourceTypeUser.Id {
			continue
		}
		for _, r := range snap.resources[typeID] {
			ents, _, err := s.Entitlements(ctx, r, rs.SyncOpAttrs{})
			if err != nil {
				return nil, fmt.Errorf("entitlements %s: %w", resourceKey(r.Id), err)
			}
			snap.entitlements[resourceKey(r.Id)] = ents
			grants, err := grantsAll(ctx, s, r)
			if err != nil {
				return nil, fmt.Errorf("grants %s: %w", resourceKey(r.Id), err)
			}
			snap.grants[resourceKey(r.Id)] = grants
		}
	}
	return snap, nil
}

func runSync(t *testing.T, c *Connector) *snapshot {
	t.Helper()
	snap, err := trySync(context.Background(), c)
	require.NoError(t, err)
	return snap
}

func userPrincipal(t testing.TB, srv *tableaumock.Server, name string) *v2.Resource {
	t.Helper()
	u, ok := srv.Store.UserByName(name)
	require.True(t, ok, name)
	return testUserPrincipal(u.ID)
}

func groupPrincipal(t testing.TB, srv *tableaumock.Server, name string) *v2.Resource {
	t.Helper()
	g, ok := srv.Store.GroupByName(name)
	require.True(t, ok, name)
	return &v2.Resource{Id: &v2.ResourceId{ResourceType: resourceTypeGroup.Id, Resource: g.ID}, DisplayName: g.Name}
}

func mockProjectResource(t testing.TB, srv *tableaumock.Server, name string) *v2.Resource {
	t.Helper()
	p, ok := srv.Store.ProjectByName(name)
	require.True(t, ok, name)
	return &v2.Resource{Id: &v2.ResourceId{ResourceType: resourceTypeProject.Id, Resource: p.ID}, DisplayName: p.Name}
}

func mockWorkbookResource(t testing.TB, srv *tableaumock.Server, name string) *v2.Resource {
	t.Helper()
	w, ok := srv.Store.WorkbookByName(name)
	require.True(t, ok, name)
	return &v2.Resource{
		Id:               &v2.ResourceId{ResourceType: resourceTypeWorkbook.Id, Resource: w.ID},
		DisplayName:      w.Name,
		ParentResourceId: &v2.ResourceId{ResourceType: resourceTypeProject.Id, Resource: w.ProjectID},
	}
}

func mockViewResource(t testing.TB, srv *tableaumock.Server, name string) *v2.Resource {
	t.Helper()
	v, ok := srv.Store.ViewByName(name)
	require.True(t, ok, name)
	return &v2.Resource{
		Id:               &v2.ResourceId{ResourceType: resourceTypeView.Id, Resource: v.ID},
		DisplayName:      v.Name,
		ParentResourceId: &v2.ResourceId{ResourceType: resourceTypeWorkbook.Id, Resource: v.WorkbookID},
	}
}

func mockSiteResource(srv *tableaumock.Server) *v2.Resource {
	site := srv.Store.Site()
	return &v2.Resource{Id: &v2.ResourceId{ResourceType: resourceTypeSite.Id, Resource: site.ID}, DisplayName: site.Name}
}

func memberEntitlementFor(group *v2.Resource) *v2.Entitlement {
	return ent.NewAssignmentEntitlement(group, memberEntitlement)
}

func mockGrant(principal *v2.Resource, e *v2.Entitlement) *v2.Grant {
	return &v2.Grant{Entitlement: e, Principal: principal}
}
