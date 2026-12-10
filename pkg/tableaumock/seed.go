package tableaumock

import (
	"fmt"
	"time"
)

func (s *Store) SeedDefault() {
	login := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	created := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)

	s.SetSite(Site{
		Name:                 "Example Site",
		DefaultAuthSetting:   "ServerDefault",
		TierCreatorCapacity:  "5",
		TierExplorerCapacity: "10",
		TierViewerCapacity:   "20",
		UserQuota:            "35",
	})

	tableau := s.AddIDP(IDP{ID: "1c62bf71-286c-5b56-975c-f45bf2ef0a13", Name: "Tableau", AuthSetting: "ServerDefault", Enabled: true})
	mfa := s.AddIDP(IDP{ID: "20d2e39a-b212-534f-b261-8ae4307e1044", Name: "Tableau with MFA", AuthSetting: "TableauIDWithMFA", Enabled: true})
	saml := s.AddIDP(IDP{ID: "6a1f4c3e-8d2b-4e7a-9c5d-0b3f2e1a7d64", Name: "Okta SAML", AuthSetting: "SAML", Enabled: true})
	s.AddIDP(IDP{ID: "7b2e5d4f-9e3c-4f8b-8d6e-1c4a3f2b8e75", Name: "Legacy OIDC", AuthSetting: "OpenID", Enabled: false})

	admin := s.AddUser(User{ID: "e4c15d24-b9c5-5a3c-9735-e9f838d49c6f", Name: DefaultUsername, FullName: "Site Admin",
		SiteRole: "SiteAdministratorCreator", AuthSetting: "TableauIDWithMFA", IdpConfigurationID: mfa.ID, LastLogin: &login})
	alice := s.AddUser(User{ID: "a11ce000-0000-4000-8000-000000000001", Name: "alice@example.com", FullName: "Alice Analyst",
		SiteRole: "Creator", AuthSetting: "SAML", IdpConfigurationID: saml.ID, LastLogin: &login})
	bob := s.AddUser(User{ID: "b0b00000-0000-4000-8000-000000000002", Name: "bob@example.com", FullName: "Bob Builder",
		SiteRole: "Explorer", AuthSetting: "ServerDefault", IdpConfigurationID: tableau.ID})
	carol := s.AddUser(User{ID: "ca201000-0000-4000-8000-000000000003", Name: "carol@example.com", FullName: "Carol Viewer",
		SiteRole: "Viewer", AuthSetting: "SAML", IdpConfigurationID: saml.ID})
	s.AddUser(User{ID: "da7e0000-0000-4000-8000-000000000004", Name: "dave@example.com", FullName: "Dave Unlicensed",
		SiteRole: "Unlicensed", AuthSetting: "ServerDefault", IdpConfigurationID: tableau.ID})
	s.AddUser(User{ID: "e2170000-0000-4000-8000-000000000005", Name: "erin@example.com", FullName: "Erin Publisher",
		SiteRole: "ExplorerCanPublish", AuthSetting: "ServerDefault", IdpConfigurationID: tableau.ID})
	s.AddUser(User{ID: "f2a40000-0000-4000-8000-000000000006", Name: "frank@example.com", FullName: "Frank Explorer Admin",
		SiteRole: "SiteAdministratorExplorer", AuthSetting: "SAML", IdpConfigurationID: saml.ID})

	analysts := s.AddGroup(Group{ID: "a7a17575-0000-4000-8000-000000000101", Name: "Analysts"}, alice.ID, bob.ID)
	viewers := s.AddGroup(Group{ID: "71e7e250-0000-4000-8000-000000000102", Name: "Viewers"}, carol.ID)
	s.AddGroup(Group{ID: "e3770000-0000-4000-8000-000000000103", Name: "Empty Group"})

	def := s.AddProject(Project{ID: "c258d03c-3b91-56ff-b367-b02d4f322df9", Name: "default",
		Description: "The default project that was automatically created by Tableau.", OwnerID: systemAccountID, CreatedAt: created})
	finance := s.AddProject(Project{ID: "f1aa0000-0000-4000-8000-000000000201", Name: "Finance", Description: "Locked finance content.",
		ContentPermissions: ContentLockedToProject, OwnerID: admin.ID, CreatedAt: created})
	reports := s.AddProject(Project{ID: "f1aa0000-0000-4000-8000-000000000202", Name: "Finance Reports", Description: "Nested under Finance.",
		ContentPermissions: ContentLockedToProject, ParentProjectID: finance.ID, OwnerID: admin.ID, CreatedAt: created})
	marketing := s.AddProject(Project{ID: "3a2c0000-0000-4000-8000-000000000203", Name: "Marketing", Description: "Owner managed.",
		OwnerID: alice.ID, CreatedAt: created})

	sales := s.AddWorkbook(Workbook{ID: "f3f5a532-2e19-5c85-8a2a-6551065b71d2", Name: "Sales", ProjectID: def.ID,
		OwnerID: systemAccountID, ShowTabs: true, CreatedAt: created})
	budget := s.AddWorkbook(Workbook{ID: "b0d90000-0000-4000-8000-000000000302", Name: "Budget", ProjectID: finance.ID,
		OwnerID: admin.ID, CreatedAt: created})
	quarterly := s.AddWorkbook(Workbook{ID: "b0d90000-0000-4000-8000-000000000303", Name: "Quarterly", ProjectID: reports.ID,
		OwnerID: admin.ID, CreatedAt: created})
	campaigns := s.AddWorkbook(Workbook{ID: "ca3b0000-0000-4000-8000-000000000304", Name: "Campaigns", ProjectID: marketing.ID,
		OwnerID: alice.ID, CreatedAt: created})

	s.AddView(View{ID: "a32d4fab-0eb5-5883-851e-2a447d97cabe", Name: "Overview", WorkbookID: sales.ID, CreatedAt: created})
	s.AddView(View{ID: "e1f47213-1327-5ae9-9698-5f75df8d3fef", Name: "Details", WorkbookID: sales.ID, CreatedAt: created})
	s.AddView(View{ID: "7e1e0000-0000-4000-8000-000000000401", Name: "Summary", WorkbookID: budget.ID, CreatedAt: created})
	s.AddView(View{ID: "7e1e0000-0000-4000-8000-000000000402", Name: "Q4", WorkbookID: quarterly.ID, CreatedAt: created})
	funnel := s.AddView(View{ID: "7e1e0000-0000-4000-8000-000000000403", Name: "Funnel", WorkbookID: campaigns.ID, CreatedAt: created})
	s.AddView(View{ID: "7e1e0000-0000-4000-8000-000000000404", Name: "Spend", WorkbookID: campaigns.ID, CreatedAt: created})

	grants := []Grant{
		{ResourceProject, def.ID, GranteeGroup, allUsersGroupID, "Read", ModeAllow},
		{ResourceProject, def.ID, GranteeGroup, allUsersGroupID, "Write", ModeAllow},
		{ResourceProject, finance.ID, GranteeGroup, analysts.ID, "Read", ModeAllow},
		{ResourceProject, finance.ID, GranteeUser, bob.ID, "Write", ModeDeny},
		{ResourceProject, marketing.ID, GranteeUser, alice.ID, "ProjectLeader", ModeAllow},
		{ResourceDefaultWorkbook, def.ID, GranteeGroup, allUsersGroupID, "Read", ModeAllow},
		{ResourceDefaultWorkbook, def.ID, GranteeGroup, allUsersGroupID, "Filter", ModeAllow},
		{ResourceDefaultWorkbook, finance.ID, GranteeGroup, analysts.ID, "Read", ModeAllow},
		{ResourceDefaultWorkbook, finance.ID, GranteeGroup, analysts.ID, "ExportData", ModeAllow},
		{ResourceWorkbook, sales.ID, GranteeGroup, allUsersGroupID, "Read", ModeAllow},
		{ResourceWorkbook, budget.ID, GranteeUser, carol.ID, "Read", ModeAllow},
		{ResourceWorkbook, campaigns.ID, GranteeGroup, viewers.ID, "Read", ModeAllow},
		{ResourceWorkbook, campaigns.ID, GranteeUser, bob.ID, "ExportData", ModeDeny},
		{ResourceView, funnel.ID, GranteeGroup, viewers.ID, "Read", ModeAllow},
		{ResourceView, funnel.ID, GranteeUser, carol.ID, "ExportImage", ModeAllow},
	}
	for _, g := range grants {
		if err := s.GrantPermission(g); err != nil {
			panic(fmt.Errorf("tableaumock: seed grant %+v: %w", g, err))
		}
	}
}
