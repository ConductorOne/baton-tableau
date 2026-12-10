package connector

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	v2 "github.com/conductorone/baton-sdk/pb/c1/connector/v2"
	"github.com/conductorone/baton-sdk/pkg/annotations"
	rs "github.com/conductorone/baton-sdk/pkg/types/resource"
	"github.com/conductorone/baton-tableau/pkg/tableaumock"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
)

func TestMockSync_Resources(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		snap := runSync(t, env.connector())

		require.Equal(t, []string{"Example Site"}, resourceNames(snap.resources[resourceTypeSite.Id]))
		require.Equal(t, []string{"Creator", "Explorer", "Unlicensed", "Viewer"}, resourceNames(snap.resources[resourceTypeLicense.Id]))
		require.Equal(t, []string{"All Users", "Analysts", "Empty Group", "Viewers"}, resourceNames(snap.resources[resourceTypeGroup.Id]))
		require.Equal(t, []string{"Finance", "Finance Reports", "Marketing", "default"}, resourceNames(snap.resources[resourceTypeProject.Id]))
		require.Equal(t, []string{"Budget", "Campaigns", "Quarterly", "Sales"}, resourceNames(snap.resources[resourceTypeWorkbook.Id]))
		require.Equal(t, []string{"Details", "Funnel", "Overview", "Q4", "Spend", "Summary"}, resourceNames(snap.resources[resourceTypeView.Id]))
		require.Len(t, snap.resources[resourceTypeUser.Id], 7)
	})
}

func TestMockSync_UserResources(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		snap := runSync(t, env.connector())
		alice, _ := env.srv.Store.UserByName("alice@example.com")

		res := snap.find(t, resourceTypeUser.Id, "Alice Analyst")
		require.Equal(t, alice.ID, res.Id.Resource)
		require.Equal(t, "alice@example.com", mustUserTrait(t, res).GetEmails()[0].GetAddress())
		require.NotNil(t, mustUserTrait(t, res).GetLastLogin())

		profile := rs.GetProfile(res)
		login, _ := rs.GetProfileStringValue(profile, "login")
		require.Equal(t, "alice@example.com", login)
		authSetting, _ := rs.GetProfileStringValue(profile, "auth_setting")
		require.Equal(t, "SAML", authSetting)
	})
}

func mustUserTrait(t *testing.T, res *v2.Resource) *v2.UserTrait {
	t.Helper()
	trait, err := rs.GetUserTrait(res)
	require.NoError(t, err)
	return trait
}

func TestMockSync_ResourceParents(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		snap := runSync(t, env.connector())
		site := snap.resources[resourceTypeSite.Id][0]

		for _, u := range snap.resources[resourceTypeUser.Id] {
			require.Equal(t, site.Id.Resource, u.ParentResourceId.GetResource())
		}
		for _, g := range snap.resources[resourceTypeGroup.Id] {
			require.Equal(t, site.Id.Resource, g.ParentResourceId.GetResource())
		}

		finance := snap.find(t, resourceTypeProject.Id, "Finance")
		reports := snap.find(t, resourceTypeProject.Id, "Finance Reports")
		require.Nil(t, finance.ParentResourceId)
		require.Equal(t, finance.Id.Resource, reports.ParentResourceId.GetResource())

		budget := snap.find(t, resourceTypeWorkbook.Id, "Budget")
		require.Equal(t, finance.Id.Resource, budget.ParentResourceId.GetResource())
		summary := snap.find(t, resourceTypeView.Id, "Summary")
		require.Equal(t, budget.Id.Resource, summary.ParentResourceId.GetResource())
	})
}

func TestMockSync_Entitlements(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		snap := runSync(t, env.connector())

		site := snap.resources[resourceTypeSite.Id][0]
		siteEnts := snap.entitlements[resourceKey(site.Id)]
		require.Len(t, siteEnts, len(roles))
		for _, e := range siteEnts {
			require.Equal(t, resourceTypeUser.Id, e.GrantableTo[0].Id)
		}

		analysts := snap.find(t, resourceTypeGroup.Id, "Analysts")
		require.Equal(t, []string{"group:" + analysts.Id.Resource + ":member"}, entitlementIDs(snap.entitlements[resourceKey(analysts.Id)]))

		require.Len(t, snap.static[resourceTypeLicense.Id], 1)
		require.Equal(t, memberEntitlement, snap.static[resourceTypeLicense.Id][0].Slug)
		require.Len(t, snap.static[resourceTypeProject.Id], len(projectCapabilities)+len(projectDefaultWorkbookCapabilities))
		require.Len(t, snap.static[resourceTypeWorkbook.Id], len(workbookCapabilities))
		require.Len(t, snap.static[resourceTypeView.Id], len(viewCapabilities))

		projectSlugs := map[string]bool{}
		for _, e := range snap.static[resourceTypeProject.Id] {
			projectSlugs[e.Slug] = true
		}
		require.True(t, projectSlugs["Publish"])
		require.True(t, projectSlugs["Workbook / View"])
	})
}

func TestMockSync_SiteGrants(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		snap := runSync(t, env.connector())
		site := snap.resources[resourceTypeSite.Id][0]
		prefix := "site:" + site.Id.Resource + ":"

		var want []string
		for _, u := range env.srv.Store.Users() {
			if u.ID == env.srv.Store.SystemAccountID() {
				continue
			}
			want = append(want, prefix+roles[u.SiteRole]+"|user:"+u.ID)
		}
		require.ElementsMatch(t, want, grantPairs(snap.grantsOf(site)))
	})
}

func TestMockSync_LicenseGrantsAndSeats(t *testing.T) {
	t.Parallel()
	tests := []struct {
		license  string
		members  []string
		seats    int64
		consumed int64
	}{
		{"Creator", []string{"admin@example.com", "alice@example.com"}, 5, 2},
		{"Explorer", []string{"bob@example.com", "erin@example.com", "frank@example.com"}, 10, 3},
		{"Viewer", []string{"carol@example.com"}, 20, 1},
		{"Unlicensed", []string{"dave@example.com"}, 0, 0},
	}
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		snap := runSync(t, env.connector())
		for _, tc := range tests {
			t.Run(tc.license, func(t *testing.T) {
				lic := snap.find(t, resourceTypeLicense.Id, tc.license)
				var want []string
				for _, name := range tc.members {
					u, _ := env.srv.Store.UserByName(name)
					want = append(want, "license:"+lic.Id.Resource+":member|user:"+u.ID)
				}
				require.ElementsMatch(t, want, grantPairs(snap.grantsOf(lic)))

				trait, err := rs.GetLicenseProfileTrait(lic)
				require.NoError(t, err)
				require.Equal(t, tc.seats, trait.GetPurchasedSeats())
				require.Equal(t, tc.consumed, trait.GetConsumedSeats())
			})
		}
	})
}

func TestMockSync_GroupGrants(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		snap := runSync(t, env.connector())

		analysts := snap.find(t, resourceTypeGroup.Id, "Analysts")
		alice, _ := env.srv.Store.UserByName("alice@example.com")
		bob, _ := env.srv.Store.UserByName("bob@example.com")
		prefix := "group:" + analysts.Id.Resource + ":member|user:"
		require.ElementsMatch(t, []string{prefix + alice.ID, prefix + bob.ID}, grantPairs(snap.grantsOf(analysts)))
		for _, g := range snap.grantsOf(analysts) {
			require.Empty(t, g.Annotations)
		}

		require.Empty(t, snap.grantsOf(snap.find(t, resourceTypeGroup.Id, "Empty Group")))

		allUsers := snap.find(t, resourceTypeGroup.Id, "All Users")
		allGrants := snap.grantsOf(allUsers)
		require.Len(t, allGrants, 7)
		for _, g := range allGrants {
			require.True(t, hasAnnotation(g.Annotations, &v2.GrantImmutable{}))
			require.NotEqual(t, env.srv.Store.SystemAccountID(), g.Principal.Id.Resource)
		}
	})
}

func TestMockSync_ProjectGrants(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		snap := runSync(t, env.connector())
		store := env.srv.Store
		analysts, _ := store.GroupByName("Analysts")

		def := snap.find(t, resourceTypeProject.Id, "default")
		allUsers := store.AllUsersGroupID()
		defPrefix := "project:" + def.Id.Resource + ":"
		require.ElementsMatch(t, []string{
			defPrefix + "View|group:" + allUsers,
			defPrefix + "Publish|group:" + allUsers,
			defPrefix + "Workbook / View|group:" + allUsers,
			defPrefix + "Workbook / Filter|group:" + allUsers,
		}, grantPairs(snap.grantsOf(def)))
		for _, g := range snap.grantsOf(def) {
			expandable := expandableOf(t, g)
			require.True(t, expandable.GetShallow())
			require.Equal(t, []string{"group:" + allUsers + ":member"}, expandable.GetEntitlementIds())
		}

		finance := snap.find(t, resourceTypeProject.Id, "Finance")
		financePairs := grantPairs(snap.grantsOf(finance))
		financePrefix := "project:" + finance.Id.Resource + ":"
		require.Len(t, financePairs, 19)
		require.Contains(t, financePairs, financePrefix+"View|group:"+analysts.ID)
		require.Contains(t, financePairs, financePrefix+"Workbook / View|group:"+analysts.ID)
		require.Contains(t, financePairs, financePrefix+"Workbook / Download Summary Data|group:"+analysts.ID)

		budget := snap.find(t, resourceTypeWorkbook.Id, "Budget")
		inherited := 0
		for _, g := range snap.grantsOf(finance) {
			if g.Principal.Id.ResourceType == resourceTypeProject.Id {
				inherited++
				require.Equal(t, budget.Id.Resource, g.Entitlement.Resource.Id.Resource)
				require.False(t, expandableOf(t, g).GetShallow())
			}
		}
		require.Equal(t, len(workbookCapabilities), inherited)

		bob, _ := store.UserByName("bob@example.com")
		for _, p := range financePairs {
			require.NotContains(t, p, bob.ID, "deny grants are not synced")
		}

		reports := snap.find(t, resourceTypeProject.Id, "Finance Reports")
		reportsGrants := snap.grantsOf(reports)
		require.Len(t, reportsGrants, 2*len(workbookCapabilities))
		proxyToParent := 0
		for _, g := range reportsGrants {
			if g.Principal.Id.Resource == finance.Id.Resource && g.Entitlement.Resource.Id.Resource == reports.Id.Resource {
				proxyToParent++
			}
		}
		require.Equal(t, len(projectDefaultWorkbookCapabilities), proxyToParent)

		require.Empty(t, snap.grantsOf(snap.find(t, resourceTypeProject.Id, "Marketing")))
	})
}

func TestMockSync_WorkbookGrants(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		snap := runSync(t, env.connector())
		store := env.srv.Store
		carol, _ := store.UserByName("carol@example.com")
		viewers, _ := store.GroupByName("Viewers")

		budget := snap.find(t, resourceTypeWorkbook.Id, "Budget")
		require.Equal(t, []string{"workbook:" + budget.Id.Resource + ":View|user:" + carol.ID}, grantPairs(snap.grantsOf(budget)))

		campaigns := snap.find(t, resourceTypeWorkbook.Id, "Campaigns")
		require.Equal(t, []string{"workbook:" + campaigns.Id.Resource + ":View|group:" + viewers.ID}, grantPairs(snap.grantsOf(campaigns)))

		sales := snap.find(t, resourceTypeWorkbook.Id, "Sales")
		require.Equal(t, []string{"workbook:" + sales.Id.Resource + ":View|group:" + store.AllUsersGroupID()}, grantPairs(snap.grantsOf(sales)))

		require.Empty(t, snap.grantsOf(snap.find(t, resourceTypeWorkbook.Id, "Quarterly")))
	})
}

func TestMockSync_ViewGrants(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		snap := runSync(t, env.connector())
		store := env.srv.Store
		carol, _ := store.UserByName("carol@example.com")
		viewers, _ := store.GroupByName("Viewers")

		funnel := snap.find(t, resourceTypeView.Id, "Funnel")
		require.ElementsMatch(t, []string{
			"view:" + funnel.Id.Resource + ":View|group:" + viewers.ID,
			"view:" + funnel.Id.Resource + ":Download Image/PDF|user:" + carol.ID,
		}, grantPairs(snap.grantsOf(funnel)))

		overview := snap.find(t, resourceTypeView.Id, "Overview")
		sales := snap.find(t, resourceTypeWorkbook.Id, "Sales")
		inherited := snap.grantsOf(overview)
		require.Len(t, inherited, len(viewCapabilities))
		for _, g := range inherited {
			require.Equal(t, resourceTypeWorkbook.Id, g.Principal.Id.ResourceType)
			require.Equal(t, sales.Id.Resource, g.Principal.Id.Resource)
			require.False(t, expandableOf(t, g).GetShallow())
		}

		require.Empty(t, snap.grantsOf(snap.find(t, resourceTypeView.Id, "Summary")))
		viewPermReads := env.srv.RequestsTo(http.MethodGet, "/sites/{site}/views/{view}/permissions")
		require.Len(t, viewPermReads, 4, "views of showTabs workbooks skip the permission read")
	})
}

func TestMockSync_Validate(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		_, err := env.connector().Validate(context.Background())
		require.NoError(t, err)
	})
}

func TestMockSync_EmptySite(t *testing.T) {
	t.Parallel()
	forEachAuthStore(t, func(t *testing.T, env *mockEnv) {
		snap := runSync(t, env.connector())

		require.Len(t, snap.resources[resourceTypeSite.Id], 1)
		require.Len(t, snap.resources[resourceTypeLicense.Id], 4)
		require.Len(t, snap.resources[resourceTypeUser.Id], 1)
		require.Len(t, snap.resources[resourceTypeGroup.Id], 1)
		require.Empty(t, snap.resources[resourceTypeProject.Id])
		require.Empty(t, snap.resources[resourceTypeWorkbook.Id])
		require.Empty(t, snap.resources[resourceTypeView.Id])

		for _, lic := range snap.resources[resourceTypeLicense.Id] {
			trait, err := rs.GetLicenseProfileTrait(lic)
			require.NoError(t, err)
			require.Zero(t, trait.GetPurchasedSeats(), lic.DisplayName)
			require.Zero(t, trait.GetConsumedSeats(), lic.DisplayName)
		}
		require.Len(t, snap.grantsOf(snap.find(t, resourceTypeGroup.Id, "All Users")), 1)
		require.Len(t, snap.grantsOf(snap.resources[resourceTypeSite.Id][0]), 1)
	}, emptyStoreWithAdmin)
}

func emptyStoreWithAdmin() *tableaumock.Store {
	store := tableaumock.NewStore()
	store.AddUser(tableaumock.User{Name: tableaumock.DefaultUsername, FullName: "Site Admin", SiteRole: "SiteAdministratorCreator"})
	return store
}

func TestMockSync_UsersPaginate(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		for i := range 250 {
			env.srv.Store.AddUser(tableaumock.User{
				Name:     fmt.Sprintf("bulk%03d@example.com", i),
				FullName: fmt.Sprintf("Bulk User%03d", i),
				SiteRole: "Viewer",
			})
		}
		env.srv.ResetRequests()

		snap := runSync(t, env.connector())
		require.Len(t, snap.resources[resourceTypeUser.Id], 257)

		seen := map[string]bool{}
		for _, u := range snap.resources[resourceTypeUser.Id] {
			require.False(t, seen[u.Id.Resource], "duplicate user across pages")
			seen[u.Id.Resource] = true
		}

		site := snap.resources[resourceTypeSite.Id][0]
		require.Len(t, snap.grantsOf(site), 257)

		viewerLicense := snap.find(t, resourceTypeLicense.Id, "Viewer")
		require.Len(t, snap.grantsOf(viewerLicense), 251)
		trait, err := rs.GetLicenseProfileTrait(viewerLicense)
		require.NoError(t, err)
		require.EqualValues(t, 251, trait.GetConsumedSeats())

		allUsers := snap.find(t, resourceTypeGroup.Id, "All Users")
		require.Len(t, snap.grantsOf(allUsers), 257)

		listCalls := 0
		for _, r := range env.srv.RequestsTo(http.MethodGet, "/sites/{site}/users") {
			if r.Query.Get("pageNumber") == "3" && r.Query.Get("pageSize") == "100" {
				listCalls++
			}
		}
		require.Positive(t, listCalls)
	})
}

func TestMockSync_ContentPaginates(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		store := env.srv.Store
		marketing, _ := store.ProjectByName("Marketing")
		for i := range 120 {
			store.AddWorkbook(tableaumock.Workbook{Name: fmt.Sprintf("Bulk Workbook %03d", i), ProjectID: marketing.ID, OwnerID: marketing.OwnerID})
		}
		for i := range 105 {
			store.AddGroup(tableaumock.Group{Name: fmt.Sprintf("Bulk Group %03d", i)})
		}
		for i := range 105 {
			store.AddProject(tableaumock.Project{Name: fmt.Sprintf("Bulk Project %03d", i), OwnerID: marketing.OwnerID})
		}

		snap := runSync(t, env.connector())
		require.Len(t, snap.resources[resourceTypeWorkbook.Id], 124)
		require.Len(t, snap.resources[resourceTypeGroup.Id], 109)
		require.Len(t, snap.resources[resourceTypeProject.Id], 109)
		require.Len(t, snap.resources[resourceTypeView.Id], 6)
	})
}

func TestMockSync_LockedProjectPaginatesWorkbooks(t *testing.T) {
	t.Parallel()
	forEachAuth(t, func(t *testing.T, env *mockEnv) {
		store := env.srv.Store
		finance, _ := store.ProjectByName("Finance")
		for i := range 130 {
			store.AddWorkbook(tableaumock.Workbook{Name: fmt.Sprintf("Locked %03d", i), ProjectID: finance.ID, OwnerID: finance.OwnerID})
		}

		snap := runSync(t, env.connector())
		financeRes := snap.find(t, resourceTypeProject.Id, "Finance")
		require.Len(t, snap.grantsOf(financeRes), 3+131*len(workbookCapabilities))
	})
}

func hasAnnotation(annos []*anypb.Any, msg proto.Message) bool {
	a := annotations.Annotations(annos)
	return a.Contains(msg)
}

func expandableOf(t *testing.T, g *v2.Grant) *v2.GrantExpandable {
	t.Helper()
	expandable := &v2.GrantExpandable{}
	a := annotations.Annotations(g.Annotations)
	ok, err := a.Pick(expandable)
	require.NoError(t, err)
	require.True(t, ok, "grant %s is not expandable", g.Id)
	return expandable
}
