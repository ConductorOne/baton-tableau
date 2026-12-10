package connector

import (
	"context"
	"net/http"
	"testing"

	v2 "github.com/conductorone/baton-sdk/pb/c1/connector/v2"
	"github.com/conductorone/baton-sdk/pkg/annotations"
	"github.com/conductorone/baton-tableau/pkg/tableaumock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const targetUserName = "target@example.com"

type roleCase struct {
	name      string
	start     string
	target    string
	wantCode  codes.Code
	wantAnno  proto.Message
	wantRole  string
	wantGrant bool
	wantPuts  int
}

func addTargetUser(env *mockEnv, role string) *v2.Resource {
	u := env.srv.Store.AddUser(tableaumock.User{Name: targetUserName, FullName: "Target User", SiteRole: role})
	return testUserPrincipal(u.ID)
}

func storedRole(t *testing.T, env *mockEnv, principal *v2.Resource) string {
	t.Helper()
	u, ok := env.srv.Store.User(principal.Id.Resource)
	require.True(t, ok)
	return u.SiteRole
}

func userWrites(env *mockEnv) int {
	return len(env.srv.RequestsTo(http.MethodPut, "/sites/{site}/users/{user}"))
}

func requireOutcome(t *testing.T, annos annotations.Annotations, err error, wantCode codes.Code, wantAnno proto.Message) {
	t.Helper()
	if wantCode == codes.OK {
		require.NoError(t, err)
	} else {
		require.Error(t, err)
		require.Equal(t, wantCode, status.Code(err), err.Error())
	}
	if wantAnno != nil {
		require.True(t, annos.Contains(wantAnno), "missing annotation %T in %v", wantAnno, annos)
	}
	for _, other := range []proto.Message{&v2.GrantAlreadyExists{}, &v2.GrantAlreadyRevoked{}, &v2.GrantReplaced{}} {
		if wantAnno == nil || other.ProtoReflect().Descriptor() != wantAnno.ProtoReflect().Descriptor() {
			require.False(t, annos.Contains(other), "unexpected annotation %T", other)
		}
	}
}

func TestMockLicenseGrant(t *testing.T) {
	t.Parallel()
	tests := []roleCase{
		{name: "viewer to explorer", start: "Viewer", target: explorer, wantAnno: &v2.GrantReplaced{}, wantRole: "Explorer", wantGrant: true, wantPuts: 1},
		{name: "unlicensed to viewer", start: "Unlicensed", target: viewer, wantAnno: &v2.GrantReplaced{}, wantRole: "Viewer", wantGrant: true, wantPuts: 1},
		{name: "creator to unlicensed", start: "Creator", target: unlicensed, wantAnno: &v2.GrantReplaced{}, wantRole: "Unlicensed", wantGrant: true, wantPuts: 1},
		{name: "already in tier", start: "Viewer", target: viewer, wantAnno: &v2.GrantAlreadyExists{}, wantRole: "Viewer"},
		{name: "other role in tier", start: "ExplorerCanPublish", target: explorer, wantAnno: &v2.GrantAlreadyExists{}, wantRole: "ExplorerCanPublish"},
		{name: "admin role refused", start: "SiteAdministratorExplorer", target: creator, wantCode: codes.FailedPrecondition, wantRole: "SiteAdministratorExplorer"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			forEachAuth(t, func(t *testing.T, env *mockEnv) {
				principal := addTargetUser(env, tc.start)
				env.srv.ResetRequests()

				grants, annos, err := newLicenseBuilder(env.client).Grant(context.Background(), principal, testLicenseEntitlement(tc.target))

				requireOutcome(t, annos, err, tc.wantCode, tc.wantAnno)
				require.Equal(t, tc.wantRole, storedRole(t, env, principal))
				require.Equal(t, tc.wantPuts, userWrites(env))
				if tc.wantGrant {
					requireWriteGrant(t, grants, tc.target, principal.Id.Resource)
				} else {
					require.Empty(t, grants)
				}
			})
		})
	}
}

func TestMockLicenseRevoke(t *testing.T) {
	t.Parallel()
	tests := []roleCase{
		{name: "holds tier", start: "Viewer", target: viewer, wantRole: "Unlicensed", wantPuts: 1},
		{name: "other role in tier", start: "ExplorerCanPublish", target: explorer, wantRole: "Unlicensed", wantPuts: 1},
		{name: "admin role in tier", start: "SiteAdministratorCreator", target: creator, wantRole: "Unlicensed", wantPuts: 1},
		{name: "different tier", start: "Viewer", target: explorer, wantAnno: &v2.GrantAlreadyRevoked{}, wantRole: "Viewer"},
		{name: "already unlicensed", start: "Unlicensed", target: unlicensed, wantAnno: &v2.GrantAlreadyRevoked{}, wantRole: "Unlicensed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			forEachAuth(t, func(t *testing.T, env *mockEnv) {
				principal := addTargetUser(env, tc.start)
				env.srv.ResetRequests()

				annos, err := newLicenseBuilder(env.client).Revoke(context.Background(), mockGrant(principal, testLicenseEntitlement(tc.target)))

				requireOutcome(t, annos, err, tc.wantCode, tc.wantAnno)
				require.Equal(t, tc.wantRole, storedRole(t, env, principal))
				require.Equal(t, tc.wantPuts, userWrites(env))
			})
		})
	}
}

func TestMockLicenseGrantThenRevoke(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()
		principal := addTargetUser(env, "Unlicensed")
		builder := newLicenseBuilder(env.client)
		explorerEnt := testLicenseEntitlement(explorer)

		_, _, err := builder.Grant(ctx, principal, explorerEnt)
		require.NoError(t, err)
		require.Equal(t, "Explorer", storedRole(t, env, principal))

		annos, err := builder.Revoke(ctx, mockGrant(principal, explorerEnt))
		require.NoError(t, err)
		require.False(t, annos.Contains(&v2.GrantAlreadyRevoked{}))
		require.Equal(t, "Unlicensed", storedRole(t, env, principal))

		annos, err = builder.Revoke(ctx, mockGrant(principal, explorerEnt))
		require.NoError(t, err)
		require.True(t, annos.Contains(&v2.GrantAlreadyRevoked{}))
	})
}

func TestMockSiteRoleGrant(t *testing.T) {
	t.Parallel()
	tests := []roleCase{
		{name: "viewer to explorer", start: "Viewer", target: explorer, wantAnno: &v2.GrantReplaced{}, wantRole: "Explorer", wantGrant: true, wantPuts: 1},
		{name: "viewer to site admin", start: "Viewer", target: siteAdministratorCreator, wantAnno: &v2.GrantReplaced{}, wantRole: "SiteAdministratorCreator", wantGrant: true, wantPuts: 1},
		{name: "same role", start: "Creator", target: creator, wantAnno: &v2.GrantAlreadyExists{}, wantRole: "Creator"},
		{name: "same tier is not same role", start: "ExplorerCanPublish", target: explorer, wantAnno: &v2.GrantReplaced{}, wantRole: "Explorer", wantGrant: true, wantPuts: 1},
		{name: "server admin protected", start: "ServerAdministrator", target: viewer, wantCode: codes.FailedPrecondition, wantRole: "ServerAdministrator"},
		{name: "server admin not assignable", start: "Viewer", target: serverAdministrator, wantCode: codes.Unknown, wantRole: "Viewer"},
		{name: "legacy site admin rejected by tableau", start: "Viewer", target: siteAdministrator, wantCode: codes.InvalidArgument, wantRole: "Viewer", wantPuts: 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			forEachAuth(t, func(t *testing.T, env *mockEnv) {
				principal := addTargetUser(env, tc.start)
				env.srv.ResetRequests()
				site := mockSiteResource(env.srv)
				entitlement := mockRoleEntitlement(site, tc.target)

				grants, annos, err := newSiteBuilder(env.client).Grant(context.Background(), principal, entitlement)

				requireOutcome(t, annos, err, tc.wantCode, tc.wantAnno)
				require.Equal(t, tc.wantRole, storedRole(t, env, principal))
				require.Equal(t, tc.wantPuts, userWrites(env))
				if tc.wantGrant {
					require.Len(t, grants, 1)
					require.Equal(t, "site:"+site.Id.Resource+":"+roles[tc.target], grants[0].Entitlement.Id)
					require.Equal(t, principal.Id.Resource, grants[0].Principal.Id.Resource)
				} else {
					require.Empty(t, grants)
				}
			})
		})
	}
}

func mockRoleEntitlement(site *v2.Resource, apiRole string) *v2.Entitlement {
	return &v2.Entitlement{Id: "site:" + site.Id.Resource + ":" + roles[apiRole], Resource: site}
}

func TestMockSiteRoleRevoke(t *testing.T) {
	t.Parallel()
	tests := []roleCase{
		{name: "holds role", start: "Viewer", target: viewer, wantRole: "Unlicensed", wantPuts: 1},
		{name: "admin role", start: "SiteAdministratorCreator", target: siteAdministratorCreator, wantRole: "Unlicensed", wantPuts: 1},
		{name: "server admin role", start: "ServerAdministrator", target: serverAdministrator, wantRole: "Unlicensed", wantPuts: 1},
		{name: "different role", start: "Viewer", target: explorer, wantAnno: &v2.GrantAlreadyRevoked{}, wantRole: "Viewer"},
		{name: "already unlicensed", start: "Unlicensed", target: unlicensed, wantAnno: &v2.GrantAlreadyRevoked{}, wantRole: "Unlicensed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			forEachAuth(t, func(t *testing.T, env *mockEnv) {
				principal := addTargetUser(env, tc.start)
				env.srv.ResetRequests()

				annos, err := newSiteBuilder(env.client).Revoke(context.Background(), mockGrant(principal, mockRoleEntitlement(mockSiteResource(env.srv), tc.target)))

				requireOutcome(t, annos, err, tc.wantCode, tc.wantAnno)
				require.Equal(t, tc.wantRole, storedRole(t, env, principal))
				require.Equal(t, tc.wantPuts, userWrites(env))
			})
		})
	}
}

func TestMockRoleChangeSelfLockout(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()
		self := testUserPrincipal(env.client.AuthenticatedUserID())
		site := mockSiteResource(env.srv)
		env.srv.ResetRequests()

		_, _, err := newLicenseBuilder(env.client).Grant(ctx, self, testLicenseEntitlement(viewer))
		require.Equal(t, codes.FailedPrecondition, status.Code(err))
		_, err = newLicenseBuilder(env.client).Revoke(ctx, mockGrant(self, testLicenseEntitlement(creator)))
		require.Equal(t, codes.FailedPrecondition, status.Code(err))
		_, _, err = newSiteBuilder(env.client).Grant(ctx, self, mockRoleEntitlement(site, viewer))
		require.Equal(t, codes.FailedPrecondition, status.Code(err))
		_, err = newSiteBuilder(env.client).Revoke(ctx, mockGrant(self, mockRoleEntitlement(site, siteAdministratorCreator)))
		require.Equal(t, codes.FailedPrecondition, status.Code(err))

		require.Equal(t, "SiteAdministratorCreator", storedRole(t, env, self))
		require.Zero(t, userWrites(env))
	})
}

func TestMockRoleChangeMissingUser(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()
		ghost := testUserPrincipal("00000000-0000-4000-8000-00000000dead")
		site := mockSiteResource(env.srv)

		_, _, err := newLicenseBuilder(env.client).Grant(ctx, ghost, testLicenseEntitlement(viewer))
		require.Equal(t, codes.NotFound, status.Code(err))
		_, _, err = newSiteBuilder(env.client).Grant(ctx, ghost, mockRoleEntitlement(site, viewer))
		require.Equal(t, codes.NotFound, status.Code(err))

		annos, err := newLicenseBuilder(env.client).Revoke(ctx, mockGrant(ghost, testLicenseEntitlement(viewer)))
		requireOutcome(t, annos, err, codes.OK, &v2.GrantAlreadyRevoked{})
		annos, err = newSiteBuilder(env.client).Revoke(ctx, mockGrant(ghost, mockRoleEntitlement(site, viewer)))
		requireOutcome(t, annos, err, codes.OK, &v2.GrantAlreadyRevoked{})
	})
}

func TestMockRoleChangeInvalidTargets(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()
		principal := addTargetUser(env, "Viewer")
		site := mockSiteResource(env.srv)
		badLicense := &v2.Entitlement{Resource: &v2.Resource{Id: &v2.ResourceId{ResourceType: resourceTypeLicense.Id, Resource: "platinum"}}}
		badRole := &v2.Entitlement{Id: "site:" + site.Id.Resource + ":overlord", Resource: site}

		_, _, err := newLicenseBuilder(env.client).Grant(ctx, principal, badLicense)
		require.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = newLicenseBuilder(env.client).Revoke(ctx, mockGrant(principal, badLicense))
		require.Equal(t, codes.InvalidArgument, status.Code(err))
		_, _, err = newSiteBuilder(env.client).Grant(ctx, principal, badRole)
		require.Equal(t, codes.InvalidArgument, status.Code(err))
		_, err = newSiteBuilder(env.client).Revoke(ctx, mockGrant(principal, badRole))
		require.Equal(t, codes.InvalidArgument, status.Code(err))
		_, _, err = newSiteBuilder(env.client).Grant(ctx, principal, &v2.Entitlement{Id: "malformed", Resource: site})
		require.Equal(t, codes.InvalidArgument, status.Code(err))

		require.Equal(t, "Viewer", storedRole(t, env, principal))
	})
}

func TestMockGroupMembershipGrant(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()
		store := env.srv.Store
		builder := newGroupBuilder(env.client)
		empty := groupPrincipal(t, env.srv, "Empty Group")
		dave := userPrincipal(t, env.srv, "dave@example.com")
		emptyID := empty.Id.Resource

		annos, err := builder.Grant(ctx, dave, memberEntitlementFor(empty))
		requireOutcome(t, annos, err, codes.OK, nil)
		require.True(t, store.IsMember(emptyID, dave.Id.Resource))

		annos, err = builder.Grant(ctx, dave, memberEntitlementFor(empty))
		requireOutcome(t, annos, err, codes.OK, &v2.GrantAlreadyExists{})
		require.Len(t, store.GroupMembers(emptyID), 1)

		_, err = builder.Grant(ctx, groupPrincipal(t, env.srv, "Viewers"), memberEntitlementFor(empty))
		require.Error(t, err)
		require.Len(t, store.GroupMembers(emptyID), 1)

		ghostGroup := &v2.Resource{Id: &v2.ResourceId{ResourceType: resourceTypeGroup.Id, Resource: "00000000-0000-4000-8000-00000000dead"}, DisplayName: "Ghost"}
		_, err = builder.Grant(ctx, dave, memberEntitlementFor(ghostGroup))
		require.Equal(t, codes.NotFound, status.Code(err))

		ghostUser := testUserPrincipal("00000000-0000-4000-8000-00000000beef")
		_, err = builder.Grant(ctx, ghostUser, memberEntitlementFor(empty))
		require.Equal(t, codes.NotFound, status.Code(err))
	})
}

func TestMockGroupMembershipRevoke(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()
		store := env.srv.Store
		builder := newGroupBuilder(env.client)
		analysts := groupPrincipal(t, env.srv, "Analysts")
		bob := userPrincipal(t, env.srv, "bob@example.com")
		dave := userPrincipal(t, env.srv, "dave@example.com")

		annos, err := builder.Revoke(ctx, mockGrant(bob, memberEntitlementFor(analysts)))
		requireOutcome(t, annos, err, codes.OK, nil)
		require.False(t, store.IsMember(analysts.Id.Resource, bob.Id.Resource))
		require.Len(t, store.GroupMembers(analysts.Id.Resource), 1)

		annos, err = builder.Revoke(ctx, mockGrant(bob, memberEntitlementFor(analysts)))
		requireOutcome(t, annos, err, codes.OK, &v2.GrantAlreadyRevoked{})

		annos, err = builder.Revoke(ctx, mockGrant(dave, memberEntitlementFor(analysts)))
		requireOutcome(t, annos, err, codes.OK, &v2.GrantAlreadyRevoked{})

		_, err = builder.Revoke(ctx, mockGrant(groupPrincipal(t, env.srv, "Viewers"), memberEntitlementFor(analysts)))
		require.Error(t, err)

		ghostGroup := &v2.Resource{Id: &v2.ResourceId{ResourceType: resourceTypeGroup.Id, Resource: "00000000-0000-4000-8000-00000000dead"}, DisplayName: "Ghost"}
		annos, err = builder.Revoke(ctx, mockGrant(dave, memberEntitlementFor(ghostGroup)))
		requireOutcome(t, annos, err, codes.OK, &v2.GrantAlreadyRevoked{})
	})
}

func TestMockGroupMembershipAllUsers(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()
		builder := newGroupBuilder(env.client)
		allUsers := &v2.Resource{
			Id:          &v2.ResourceId{ResourceType: resourceTypeGroup.Id, Resource: env.srv.Store.AllUsersGroupID()},
			DisplayName: allUsersGroupName,
		}
		bob := userPrincipal(t, env.srv, "bob@example.com")
		before := len(env.srv.Store.GroupMembers(allUsers.Id.Resource))
		env.srv.ResetRequests()

		annos, err := builder.Grant(ctx, bob, memberEntitlementFor(allUsers))
		requireOutcome(t, annos, err, codes.OK, &v2.GrantAlreadyExists{})

		_, err = builder.Revoke(ctx, mockGrant(bob, memberEntitlementFor(allUsers)))
		require.ErrorContains(t, err, "All Users")

		require.Empty(t, env.srv.Requests(), "All Users rules are decided without calling Tableau")
		require.Len(t, env.srv.Store.GroupMembers(allUsers.Id.Resource), before)
	})
}

type permissionProvisioner interface {
	Grant(ctx context.Context, principal *v2.Resource, entitlement *v2.Entitlement) (annotations.Annotations, error)
	Revoke(ctx context.Context, g *v2.Grant) (annotations.Annotations, error)
}

type permissionCase struct {
	name       string
	kind       tableaumock.ResourceKind
	capability string
	slug       string
	build      func(env *mockEnv) (permissionProvisioner, *v2.Resource)
}

func permissionCases() []permissionCase {
	project := func(name string) func(env *mockEnv) (permissionProvisioner, *v2.Resource) {
		return func(env *mockEnv) (permissionProvisioner, *v2.Resource) {
			return newProjectBuilder(env.client), mockProjectResource(env.t(), env.srv, name)
		}
	}
	workbook := func(name string) func(env *mockEnv) (permissionProvisioner, *v2.Resource) {
		return func(env *mockEnv) (permissionProvisioner, *v2.Resource) {
			return newWorkbookBuilder(env.client), mockWorkbookResource(env.t(), env.srv, name)
		}
	}
	view := func(name string) func(env *mockEnv) (permissionProvisioner, *v2.Resource) {
		return func(env *mockEnv) (permissionProvisioner, *v2.Resource) {
			return newViewBuilder(env.client), mockViewResource(env.t(), env.srv, name)
		}
	}
	return []permissionCase{
		{"project read", tableaumock.ResourceProject, "Read", "View", project("Marketing")},
		{"project write", tableaumock.ResourceProject, "Write", "Publish", project("Marketing")},
		{"default workbook read", tableaumock.ResourceDefaultWorkbook, "Read", "Workbook / View", project("Marketing")},
		{"default workbook export", tableaumock.ResourceDefaultWorkbook, "ExportData", "Workbook / Download Summary Data", project("Marketing")},
		{"workbook read", tableaumock.ResourceWorkbook, "Read", "View", workbook("Quarterly")},
		{"workbook change permissions", tableaumock.ResourceWorkbook, "ChangePermissions", "Set Permissions", workbook("Quarterly")},
		{"view comments", tableaumock.ResourceView, "AddComment", "Add Comments", view("Spend")},
		{"view export image", tableaumock.ResourceView, "ExportImage", "Download Image/PDF", view("Spend")},
	}
}

func TestMockPermissionGrantRevoke(t *testing.T) {
	t.Parallel()
	grantees := []struct {
		name      string
		kind      tableaumock.GranteeKind
		principal func(t *testing.T, srv *tableaumock.Server) *v2.Resource
	}{
		{"user", tableaumock.GranteeUser, func(t *testing.T, srv *tableaumock.Server) *v2.Resource {
			return userPrincipal(t, srv, "dave@example.com")
		}},
		{"group", tableaumock.GranteeGroup, func(t *testing.T, srv *tableaumock.Server) *v2.Resource {
			return groupPrincipal(t, srv, "Empty Group")
		}},
	}
	for _, tc := range permissionCases() {
		for _, grantee := range grantees {
			t.Run(tc.name+" "+grantee.name, func(t *testing.T) {
				t.Parallel()
				forEachAuth(t, func(t *testing.T, env *mockEnv) {
					ctx := context.Background()
					builder, resource := tc.build(env)
					principal := grantee.principal(t, env.srv)
					entitlement := permissionEntitlement(resource, tc.slug)
					want := tableaumock.Grant{
						Resource:   tc.kind,
						ResourceID: resource.Id.Resource,
						Grantee:    grantee.kind,
						GranteeID:  principal.Id.Resource,
						Capability: tc.capability,
						Mode:       tableaumock.ModeAllow,
					}
					require.False(t, env.srv.Store.HasPermission(want))
					before := len(env.srv.Store.Permissions(tc.kind, resource.Id.Resource))

					annos, err := builder.Grant(ctx, principal, entitlement)
					requireOutcome(t, annos, err, codes.OK, nil)
					require.True(t, env.srv.Store.HasPermission(want))

					annos, err = builder.Grant(ctx, principal, entitlement)
					requireOutcome(t, annos, err, codes.OK, nil)
					require.True(t, env.srv.Store.HasPermission(want))
					require.Len(t, env.srv.Store.Permissions(tc.kind, resource.Id.Resource), before+1)

					annos, err = builder.Revoke(ctx, mockGrant(principal, entitlement))
					requireOutcome(t, annos, err, codes.OK, nil)
					require.False(t, env.srv.Store.HasPermission(want))

					annos, err = builder.Revoke(ctx, mockGrant(principal, entitlement))
					requireOutcome(t, annos, err, codes.OK, &v2.GrantAlreadyRevoked{})
				})
			})
		}
	}
}

func TestMockPermissionRevokeSeededGrant(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()
		finance := mockProjectResource(t, env.srv, "Finance")
		analysts := groupPrincipal(t, env.srv, "Analysts")
		want := tableaumock.Grant{
			Resource:   tableaumock.ResourceDefaultWorkbook,
			ResourceID: finance.Id.Resource,
			Grantee:    tableaumock.GranteeGroup,
			GranteeID:  analysts.Id.Resource,
			Capability: "ExportData",
			Mode:       tableaumock.ModeAllow,
		}
		require.True(t, env.srv.Store.HasPermission(want))

		_, err := newProjectBuilder(env.client).Revoke(ctx, mockGrant(analysts, permissionEntitlement(finance, "Workbook / Download Summary Data")))
		require.NoError(t, err)
		require.False(t, env.srv.Store.HasPermission(want))
		require.Len(t, env.srv.Store.Permissions(tableaumock.ResourceDefaultWorkbook, finance.Id.Resource), 1)
	})
}

func TestMockPermissionRevokeIgnoresDeny(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		finance := mockProjectResource(t, env.srv, "Finance")
		bob := userPrincipal(t, env.srv, "bob@example.com")
		deny := tableaumock.Grant{
			Resource: tableaumock.ResourceProject, ResourceID: finance.Id.Resource,
			Grantee: tableaumock.GranteeUser, GranteeID: bob.Id.Resource, Capability: "Write", Mode: tableaumock.ModeDeny,
		}

		annos, err := newProjectBuilder(env.client).Revoke(context.Background(), mockGrant(bob, permissionEntitlement(finance, "Publish")))

		requireOutcome(t, annos, err, codes.OK, &v2.GrantAlreadyRevoked{})
		require.True(t, env.srv.Store.HasPermission(deny))
	})
}

func TestMockViewPermissionsShowTabs(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()
		overview := mockViewResource(t, env.srv, "Overview")
		dave := userPrincipal(t, env.srv, "dave@example.com")
		builder := newViewBuilder(env.client)
		env.srv.ResetRequests()

		_, err := builder.Grant(ctx, dave, permissionEntitlement(overview, "View"))
		require.ErrorContains(t, err, "showTabs")
		_, err = builder.Revoke(ctx, mockGrant(dave, permissionEntitlement(overview, "View")))
		require.ErrorContains(t, err, "showTabs")

		require.Empty(t, env.srv.RequestsTo(http.MethodPut, "/sites/{site}/views/{view}/permissions"))
		require.Empty(t, env.srv.Store.Permissions(tableaumock.ResourceView, overview.Id.Resource))
	})
}

func TestMockViewPermissionsWithoutParent(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		overview := mockViewResource(t, env.srv, "Overview")
		overview.ParentResourceId = nil
		dave := userPrincipal(t, env.srv, "dave@example.com")

		_, err := newViewBuilder(env.client).Grant(context.Background(), dave, permissionEntitlement(overview, "View"))

		require.Error(t, err)
		require.Equal(t, codes.PermissionDenied, status.Code(err))
		require.ErrorContains(t, err, "403096")
	})
}

func TestMockPermissionInvalidInput(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		ctx := context.Background()
		marketing := mockProjectResource(t, env.srv, "Marketing")
		dave := userPrincipal(t, env.srv, "dave@example.com")
		builder := newProjectBuilder(env.client)

		_, err := builder.Grant(ctx, dave, permissionEntitlement(marketing, "Bogus"))
		require.Equal(t, codes.NotFound, status.Code(err))

		_, err = builder.Grant(ctx, dave, &v2.Entitlement{Id: "malformed", Resource: marketing})
		require.ErrorContains(t, err, "invalid entitlement ID")
		_, err = builder.Revoke(ctx, mockGrant(dave, &v2.Entitlement{Id: "malformed", Resource: marketing}))
		require.ErrorContains(t, err, "invalid entitlement ID")

		license := &v2.Resource{Id: &v2.ResourceId{ResourceType: resourceTypeLicense.Id, Resource: "viewer"}}
		_, err = builder.Grant(ctx, license, permissionEntitlement(marketing, "View"))
		require.ErrorContains(t, err, "only users and groups")
		_, err = builder.Revoke(ctx, mockGrant(license, permissionEntitlement(marketing, "View")))
		require.ErrorContains(t, err, "only users and groups")

		ghostUser := testUserPrincipal("00000000-0000-4000-8000-00000000beef")
		_, err = builder.Grant(ctx, ghostUser, permissionEntitlement(marketing, "View"))
		require.Equal(t, codes.NotFound, status.Code(err))

		ghostProject := &v2.Resource{Id: &v2.ResourceId{ResourceType: resourceTypeProject.Id, Resource: "00000000-0000-4000-8000-00000000dead"}}
		_, err = builder.Grant(ctx, dave, permissionEntitlement(ghostProject, "View"))
		require.Equal(t, codes.NotFound, status.Code(err))
		annos, err := builder.Revoke(ctx, mockGrant(dave, permissionEntitlement(ghostProject, "View")))
		requireOutcome(t, annos, err, codes.OK, &v2.GrantAlreadyRevoked{})
	})
}
