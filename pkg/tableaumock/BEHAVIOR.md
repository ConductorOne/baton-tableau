# Mock behavior ledger

Provenance: `verified-live` means captured on 2026-12-10 from a ConductorOne Tableau Cloud trial site with sample data, on API 3.27. No customer data was used. See `testdata/live/README.md`.

This file lists what `tableaumock` does and how well each behavior is known.

Capture facts: live Tableau Cloud, 2026-12-10, API 3.27. Auth is PAT or JWT as noted in each row.

## Statuses

- `verified-live`: A scrubbed capture in `testdata/live/` shows it. The Evidence column names the files.
- `documented`: Live findings or Tableau documentation state it. No fixture is kept.
- `assumed`: The mock does this. Nobody has seen the live site do it.
- `connector-expected`: The connector relies on it. Nobody checked it live.

## Rules

- New behavior starts as `assumed`.
- A row moves to `verified-live` only with a scrubbed capture in `testdata/live/`.
- A `verified-live` row must cite at least one fixture file.
- Every cited fixture must exist.
- Every ID is unique and stable. Do not reuse or renumber IDs.
- The Test column names a Test function in this package. A dash means no test yet.
- Every route in the default router table must appear in the Routes section.
- `behavior_test.go` checks these rules.

## Behaviors

| ID | Behavior | Status | Evidence | Test |
| --- | --- | --- | --- | --- |
| B-AUTH-001 | PAT sign-in returns 200 with credentials: site id and contentUrl, user id, token. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/signin_json.json` | `TestSigninPATAndReuseInvalidation`, `TestClientSmokePAT` |
| B-AUTH-002 | PAT sign-in returns estimatedTimeToExpiration as an hh:mm:ss string. The mock always returns 240:00:00. Live returned 179:05:01. | assumed | 2026-12-10, API 3.27, PAT. `testdata/live/pat/signin_json.json` | `TestSigninPATAndReuseInvalidation` |
| B-AUTH-003 | JWT sign-in returns 200 and no estimatedTimeToExpiration. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/jwt/signin_json.json` | `TestSigninJWTVariants`, `TestClientSmokeConnectedApp` |
| B-AUTH-004 | A new PAT sign-in invalidates the earlier token of the same PAT. The old token gets 401 code 401002. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/_session_a_after_second_signin.json` | `TestSigninPATAndReuseInvalidation` |
| B-AUTH-005 | A failed sign-in does not invalidate existing sessions. | documented | Live findings 2026-12-10. No fixture kept. | `TestSigninPATAndReuseInvalidation` |
| B-AUTH-006 | The same JWT jti can sign in more than once. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/signin_errors/jwt_replay_first.json`, `testdata/live/signin_errors/jwt_replay_second.json` | `TestSigninJWTVariants` |
| B-AUTH-007 | JWT sessions do not invalidate each other. | documented | Live findings 2026-12-10. Tokens are scrubbed, so no fixture shows it. | `TestSigninJWTVariants` |
| B-AUTH-008 | Sign-out returns 204 with an empty body. The token stops working. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/signout.meta.json`, `testdata/live/errors/pat_token_after_signout.json` | `TestAuthHeaderErrorsAndSignout` |
| B-AUTH-009 | Sign-out with an invalid or used token returns 401 code 401002. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/signout_invalid_token.json` | `TestAuthHeaderErrorsAndSignout` |
| B-AUTH-010 | Sign-out with no token returns 401 code 401000. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/signout_no_token.json` | - |
| B-AUTH-011 | DELETE on sign-out returns 405 code 405000. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/signout_wrong_method_delete.json` | `TestAuthHeaderErrorsAndSignout` |
| B-AUTH-012 | A request with no token or an empty token returns 401 code 401000. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/no_token_users.json`, `testdata/live/errors/empty_token_users.json` | `TestAuthHeaderErrorsAndSignout` |
| B-AUTH-013 | A request with an invalid token returns 401 code 401002. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/invalid_token_users.json` | `TestAuthHeaderErrorsAndSignout` |
| B-AUTH-014 | PAT sign-in with a wrong name or secret returns 401 code 401001, summary Signin Error, detail The personal access token you provided is invalid. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/signin_errors/pat_wrong_secret.json`, `testdata/live/signin_errors/pat_wrong_name.json` | `TestSigninPATAndReuseInvalidation` |
| B-AUTH-015 | PAT sign-in with no secret returns 401 code 401001 with detail (16). | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/signin_errors/pat_missing_secret.json` | - |
| B-AUTH-016 | Sign-in with a wrong site contentUrl returns 401 code 401001 with detail Error signing in to Tableau Server. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/signin_errors/pat_wrong_site.json` | - |
| B-AUTH-017 | Sign-in with no credentials or site element returns 400 code 400000. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/signin_errors/no_credentials_key.json`, `testdata/live/signin_errors/pat_no_site_key.json` | `TestSigninJWTVariants` |
| B-AUTH-018 | Sign-in with an empty body returns 400 code 400000 with a Java controller detail. | verified-live | 2026-12-10, API 3.27, sign-in. `testdata/live/signin_errors/empty_body.json` | `TestSigninJWTVariants` |
| B-AUTH-019 | Sign-in with malformed JSON returns 400 code 400000. | verified-live | 2026-12-10, API 3.27, sign-in. `testdata/live/signin_errors/malformed_json.json` | - |
| B-AUTH-020 | Sign-in with a JWT and a PAT name together returns 400 code 400000. | verified-live | 2026-12-10, API 3.27, sign-in. `testdata/live/signin_errors/jwt_and_pat_both.json` | - |
| B-AUTH-021 | Sign-in with an empty JWT string returns 400 code 400000. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/signin_errors/jwt_empty.json` | `TestSigninJWTVariants` |
| B-AUTH-022 | Live sign-in also accepts XML. The mock speaks JSON only. The connector sends JSON. | connector-expected | Live findings 2026-12-10. The mock has no XML path. | - |
| B-AUTH-023 | The mock checks the contentUrl after the credentials. Live order is not known. | assumed | No capture combines a wrong site with wrong credentials. | - |
| B-JWT-001 | JWT signed with a wrong secret returns 401 code 401001 with detail (10084). | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/signin_errors/jwt_wrong_secret.json` | `TestSigninJWTVariants` |
| B-JWT-002 | JWT with an unknown kid returns 401 code 401001 with detail (10085). | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/signin_errors/jwt_wrong_kid.json` | `TestSigninJWTVariants` |
| B-JWT-003 | JWT with a wrong iss claim returns 401 code 401001 with detail (10089). | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/signin_errors/jwt_wrong_iss.json` | `TestSigninJWTVariants` |
| B-JWT-004 | JWT with a wrong aud claim returns 401 code 401001 with detail (10084). | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/signin_errors/jwt_wrong_aud.json` | `TestSigninJWTVariants` |
| B-JWT-005 | An expired JWT returns 401 code 401001 with detail (10084). | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/signin_errors/jwt_expired.json` | `TestSigninJWTVariants` |
| B-JWT-006 | A JWT that expires one hour out returns 401 code 401001 with detail (10096). | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/signin_errors/jwt_exp_1h.json` | `TestSigninJWTVariants` |
| B-JWT-007 | The mock limit for JWT lifetime is 10 minutes. Live was only tested at one hour. | assumed | The exact live limit was not captured. | `TestSigninJWTVariants` |
| B-JWT-008 | A JWT with an unknown sub returns 401 code 401001 with detail (16). | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/signin_errors/jwt_unknown_sub.json` | `TestSigninJWTVariants` |
| B-JWT-009 | A string that is not a JWT returns 401 code 401001 with detail (10084). | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/signin_errors/jwt_garbage.json` | `TestSigninJWTVariants` |
| B-JWT-010 | A JWT with no exp claim returns detail (10084). | assumed | Not captured. | - |
| B-JWT-011 | A JWT with an alg other than HS256 returns detail (10084). | assumed | Not captured. | - |
| B-JWT-012 | A JWT header iss that differs from the claim iss returns detail (10089). | assumed | Not captured. | - |
| B-JWT-013 | The aud claim can be a string or an array that contains tableau. | assumed | Not captured. The connector sends a string. | - |
| B-JWT-014 | The scp claim can be a string or an array. | assumed | Not captured. The connector sends an array. | - |
| B-JWT-015 | A JWT with no scp claim gets an unrestricted session. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/signin_errors/jwt_missing_scp.json`, `testdata/live/scopes/missing_scp/users.json`, `testdata/live/scopes/missing_scp/site_auth_configurations.json` | `TestScopeEnforcement` |
| B-JWT-016 | A JWT with an empty scp list signs in with 200. No endpoint is unlocked. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/scopes/empty_scp_signin.json`, `testdata/live/scopes/empty_scp/projects.json` | `TestScopeEnforcement` |
| B-JWT-017 | A JWT with only unknown scopes signs in with 200. No endpoint is unlocked. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/scopes/unknown_scope_signin.json`, `testdata/live/scopes/unknown_scope/projects.json` | - |
| B-SCOPE-001 | A call outside the JWT scopes returns 401 code 401002. It never returns 403. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/scopes/content_read_only/users.json` | `TestScopeEnforcement` |
| B-SCOPE-002 | A write with the wrong scope returns 401 code 401002. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/10_narrow_users_read_create_user.json`, `testdata/live/lifecycle/11_narrow_users_read_update_user.json`, `testdata/live/lifecycle/13_narrow_groups_read_add_member.json`, `testdata/live/lifecycle/14_narrow_perm_read_add_permission.json` | `TestScopeEnforcement` |
| B-SCOPE-003 | tableau:content:read unlocks projects, workbooks, one workbook, workbook views and views only. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/scopes/content_read_only/projects.json`, `testdata/live/scopes/content_read_only/workbooks.json`, `testdata/live/scopes/content_read_only/workbook_one.json`, `testdata/live/scopes/content_read_only/workbook_views.json`, `testdata/live/scopes/content_read_only/views.json`, `testdata/live/scopes/content_read_only/groups.json` | `TestScopeEnforcement` |
| B-SCOPE-004 | tableau:users:read unlocks the user list and one user only. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/scopes/sites_users_read/users.json`, `testdata/live/scopes/sites_users_read/user_one.json`, `testdata/live/scopes/sites_users_read/groups.json` | `TestScopeEnforcement` |
| B-SCOPE-005 | tableau:users:* unlocks the user list and one user. It does not unlock the site. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/scopes/users_star_only/users.json`, `testdata/live/scopes/users_star_only/user_one.json`, `testdata/live/scopes/users_star_only/site.json` | `TestScopeEnforcement` |
| B-SCOPE-006 | tableau:sites:read unlocks the site only. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/scopes/sites_users_read/site.json`, `testdata/live/scopes/sites_users_read/projects.json` | `TestScopeEnforcement` |
| B-SCOPE-007 | tableau:groups:read unlocks the group list and group users only. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/scopes/groups_read_perms_read/groups.json`, `testdata/live/scopes/groups_read_perms_read/group_users.json`, `testdata/live/scopes/groups_read_perms_read/users.json` | `TestScopeEnforcement` |
| B-SCOPE-008 | tableau:permissions:read unlocks the four permission GET endpoints only. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/scopes/groups_read_perms_read/project_permissions.json`, `testdata/live/scopes/groups_read_perms_read/project_default_perms_workbooks.json`, `testdata/live/scopes/groups_read_perms_read/workbook_permissions.json`, `testdata/live/scopes/groups_read_perms_read/view_permissions.json`, `testdata/live/scopes/groups_read_perms_read/projects.json` | `TestScopeEnforcement` |
| B-SCOPE-009 | tableau:projects:read, tableau:workbooks:read and tableau:views:read unlock nothing. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/scopes/projects_read_workbooks_read/projects.json`, `testdata/live/scopes/projects_read_workbooks_read/workbooks.json`, `testdata/live/scopes/projects_read_workbooks_read/views.json` | `TestScopeEnforcement` |
| B-SCOPE-010 | A scoped JWT gets 401 code 401002 on site-auth-configurations. An unrestricted JWT or PAT gets 200. | verified-live | 2026-12-10, API 3.27, JWT, PAT. `testdata/live/scopes/content_read_only/site_auth_configurations.json`, `testdata/live/scopes/missing_scp/site_auth_configurations.json`, `testdata/live/pat/site_auth_configurations.json` | `TestScopeEnforcement` |
| B-SCOPE-011 | tableau:users:create unlocks POST users. | assumed | No capture. The live test never granted write scopes. | - |
| B-SCOPE-012 | tableau:users:update unlocks PUT users. | assumed | No capture. | - |
| B-SCOPE-013 | tableau:users:delete unlocks DELETE users. | assumed | No capture. | - |
| B-SCOPE-014 | tableau:groups:create unlocks POST groups. | assumed | No capture. | - |
| B-SCOPE-015 | tableau:groups:update unlocks POST and DELETE on group users. | assumed | No capture. | - |
| B-SCOPE-016 | tableau:groups:delete unlocks DELETE groups. | assumed | No capture. | - |
| B-SCOPE-017 | tableau:permissions:update unlocks the four permission PUT endpoints. | assumed | No capture. | - |
| B-SCOPE-018 | tableau:permissions:delete unlocks the permission DELETE endpoints. | assumed | No capture. | - |
| B-SCOPE-019 | A scope that ends in * matches every scope with that prefix. | assumed | Live showed tableau:users:* for users:read only (B-SCOPE-005). Other wildcards were not tried. | `TestScopeEnforcement` |
| B-ROUTE-001 | An unknown route returns 404 code 404003. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/unknown_route.json` | `TestRoutingErrors` |
| B-ROUTE-002 | A wrong method on a known route returns 405 code 405000. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/post_on_get_only_site_auth.json` | `TestRoutingErrors` |
| B-ROUTE-003 | An invalid API version returns 404 code 404001. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/wrong_api_version_path.json` | `TestRoutingErrors` |
| B-ROUTE-004 | Sign-in works on API versions 2.0 and 3.5. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/auth/signin_pat_api_2_0.json`, `testdata/live/auth/signin_pat_api_3_5.json` | - |
| B-ROUTE-005 | The mock accepts API versions 2.0 to 3.31. The upper bound was not captured. | assumed | Only 2.0, 3.5 and 3.27 were captured. | - |
| B-ROUTE-006 | A site id that does not match returns 404 code 404000. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/unknown_site.json`, `testdata/live/errors/other_site_id_mismatch_token.json` | `TestRoutingErrors` |
| B-ROUTE-007 | Authentication runs before the site id check. | assumed | No capture sends an unknown site id with no token. | - |
| B-ROUTE-008 | Error bodies use {error:{summary,detail,code}} with Content-Type application/json. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/unknown_user.json`, `testdata/live/errors/unknown_user.meta.json` | - |
| B-ROUTE-009 | Query parameters other than paging and filter, such as sort, are ignored. Live honors sort. | assumed | 2026-12-10, API 3.27, not recorded. `testdata/live/pagination/groups_sortdesc.json` The connector does not use sort. | - |
| B-ROUTE-010 | A non-UUID id in a path returns the normal 404 for that resource. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/malformed_user_id.json` | - |
| B-PAGE-001 | Default pageSize is 100 and pageNumber is 1. All three pagination fields are strings. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/pagination/views_default_nopaging.json`, `testdata/live/pagination/views_ps5_p2.json` | `TestPaginationAndFilters` |
| B-PAGE-002 | pageSize of 0, a negative number or text returns 400 code 400007. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/pagination/views_ps0.json`, `testdata/live/pagination/views_psneg.json`, `testdata/live/pagination/views_psabc.json` | `TestPaginationAndFilters` |
| B-PAGE-003 | pageSize above 1000 returns 403 code 403014. pageSize 1000 works. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/pagination/views_ps1001.json`, `testdata/live/pagination/views_ps5000.json`, `testdata/live/pagination/views_ps1000.json` | `TestPaginationAndFilters` |
| B-PAGE-004 | pageNumber of 0, a negative number or text returns 400 code 400006. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/pagination/views_pn0.json`, `testdata/live/pagination/views_pnneg.json`, `testdata/live/pagination/views_pnabc.json` | `TestPaginationAndFilters` |
| B-PAGE-005 | A page past the last page returns 400 code 400006 with a start index message. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/pagination/views_ps5_p5_beyond.json`, `testdata/live/pagination/users_ps1_p2_beyond.json` | `TestPaginationAndFilters` |
| B-PAGE-006 | Page 1 of an empty result returns 200, totalAvailable 0 and an empty collection object. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/pagination/users_filter_name_eq_missing.json` | `TestPaginationAndFilters` |
| B-PAGE-007 | Workbook views and permission endpoints return no pagination element. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/pagination/workbook_views_with_paging.json`, `testdata/live/pat/workbook_permissions.json` | - |
| B-PAGE-008 | totalAvailable counts items after the filter. | assumed | No capture has a non-empty filtered result. | `TestPaginationAndFilters` |
| B-FILT-001 | Filter name:eq, siteRole:eq and projectName:eq work. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/pagination/users_filter_siterole_unlicensed.json`, `testdata/live/pagination/users_filter_name_eq_missing.json`, `testdata/live/pagination/workbooks_filter_projectname_missing.json` | `TestPaginationAndFilters` |
| B-FILT-002 | An unknown filter key returns 400 code 400065. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/pagination/users_filter_bad_field.json` | `TestPaginationAndFilters` |
| B-FILT-003 | An unknown filter operator returns 400 code 400065 with an operator message. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/pagination/users_filter_bad_operator.json` | `TestPaginationAndFilters` |
| B-FILT-004 | A filter with no colons returns 400 code 400065 with a key message. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/pagination/users_filter_malformed.json` | `TestPaginationAndFilters` |
| B-FILT-005 | GET projects with filter id:eq returns 400 code 400065 on API 3.27. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/pagination/projects_filter_id_eq.json` | `TestPaginationAndFilters` |
| B-FILT-006 | The in operator with [a,b] values works. | assumed | Not captured. | `TestPaginationAndFilters` |
| B-FILT-007 | Filter values match without regard to case. | assumed | Not captured. | - |
| B-FILT-008 | Other filter keys work: friendlyName, domainName, luid, parentProjectId, ownerName, workbookName. | assumed | Only name, siteRole and projectName were captured. | - |
| B-FILT-009 | Operators other than eq and in return 400065. Tableau documents more, such as cieq, gt, gte, lt, lte and has. | documented | Tableau REST API reference. Not captured live. | - |
| B-FILT-010 | Several filters joined by commas must all match. Commas inside brackets do not split. | assumed | Not captured. | - |
| B-SITE-001 | GET site returns the site object. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/site.json` | `TestClientSmokePAT` |
| B-SITE-002 | GET site-auth-configurations returns the IDP list. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/site_auth_configurations.json` | `TestScopeEnforcement`, `TestClientSmokePAT` |
| B-CONT-001 | GET projects returns the project list. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/projects.json` | `TestClientSmokePAT` |
| B-CONT-002 | GET workbooks returns the workbook list. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/workbooks.json` | `TestClientSmokePAT` |
| B-CONT-003 | GET one workbook returns the workbook with its views. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/workbook_one.json` | `TestClientSmokePAT` |
| B-CONT-004 | GET workbook views returns the view list. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/workbook_views.json` | `TestClientSmokePAT` |
| B-CONT-005 | GET views returns the view list. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/views.json` | `TestClientSmokePAT` |
| B-CONT-006 | An unknown workbook returns 404 code 404006 on workbook views. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/unknown_workbook_views.json`, `testdata/live/errors/unknown_workbook.json` | - |
| B-USER-001 | GET users omits the hidden Tableau System Account. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/users.json` | `TestHiddenSystemAccountAndAllUsers`, `TestClientSmokePAT` |
| B-USER-002 | GET one user returns the user object. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/user_one.json` | - |
| B-USER-003 | Create user returns 201, a Location header and authSetting, email, externalAuthUserId, id, name and siteRole. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/01_create_user_unlicensed.json`, `testdata/live/lifecycle/04_create_user_withmfa.json` | `TestUserAndGroupCRUD` |
| B-USER-004 | Create user with a name that exists returns 409 code 409017. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/02_create_user_duplicate.json` | `TestUserAndGroupCRUD` |
| B-USER-005 | Create user with an invalid site role returns 400 code 400013. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/03_create_user_invalid_role.json` | `TestUserAndGroupCRUD` |
| B-USER-006 | Create user with no name returns 400 code 400000. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/05_create_user_missing_name.json` | - |
| B-USER-007 | Create user with an unknown idpConfigurationId returns 400 code 400000. | assumed | Not captured. | - |
| B-USER-008 | Create user with no idpConfigurationId picks the first IDP with the same authSetting. | assumed | Not captured. | - |
| B-USER-009 | Update user siteRole returns 200 with email, fullName, name and siteRole. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/20_update_role_explorer.json` | `TestUserAndGroupCRUD` |
| B-USER-010 | Update user with the same role again returns 200. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/21_update_role_explorer_again.json` | - |
| B-USER-011 | Update user with an invalid role returns 400 code 400013. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/22_update_role_invalid.json` | - |
| B-USER-012 | Update an unknown user returns 404 code 404002. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/25_update_unknown_user.json` | - |
| B-USER-013 | Update user response fields for requests that change fullName, email, name or authSetting. The mock adds authSetting only when sent. | assumed | Only siteRole updates were captured. | - |
| B-USER-014 | Delete user returns 204. A second delete returns 404 code 404002. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/90_delete_user_0.meta.json`, `testdata/live/lifecycle/91_delete_user_again.json` | `TestUserAndGroupCRUD` |
| B-USER-015 | GET a deleted user returns 404 code 404002. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/92_get_user_after_delete.json` | - |
| B-USER-016 | Delete user also removes the user from groups and permissions. | assumed | Not captured. | - |
| B-USER-017 | A user that is not found returns 404 code 404002. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/unknown_user.json` | `TestUserAndGroupCRUD` |
| B-USER-018 | A POST to group users with a body that has no user id returns 400 code 400000. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/missing_content_type_post_group_users.json` | - |
| B-GRP-001 | GET groups returns the group list. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/groups.json` | `TestClientSmokePAT` |
| B-GRP-002 | GET group users returns the members and includes the hidden system account. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/group_users.json` | `TestHiddenSystemAccountAndAllUsers`, `TestClientSmokePAT` |
| B-GRP-003 | A group that is not found returns 404 code 404012. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/unknown_group_users.json` | - |
| B-GRP-004 | Create group returns 201, a Location header and the group. | assumed | Not captured. The live test makes no groups. | `TestUserAndGroupCRUD` |
| B-GRP-005 | Create group with a name that exists returns 409 code 409009. | assumed | Not captured. | - |
| B-GRP-006 | Create group with no name returns 400 code 400000. | assumed | Not captured. | - |
| B-GRP-007 | Delete group returns 204. It removes members and grants of the group. | assumed | Not captured. | `TestUserAndGroupCRUD` |
| B-GRP-008 | Delete an unknown group returns 404 code 404012. Delete All Users returns 400 code 403040. | assumed | Not captured. | - |
| B-GRP-009 | Add a user to All Users returns 409 code 409011. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/30_group_add_user.json`, `testdata/live/lifecycle/31_group_add_user_again.json` | `TestHiddenSystemAccountAndAllUsers` |
| B-GRP-010 | Remove a user from All Users returns 400 with code 403040. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/35_group_remove_user.json`, `testdata/live/lifecycle/36_group_remove_user_again.json` | `TestHiddenSystemAccountAndAllUsers` |
| B-GRP-011 | Add an unknown user to a group returns 404 code 404002. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/33_group_add_unknown_user.json` | - |
| B-GRP-012 | Add a user to an unknown group returns 404 code 404012. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/34_group_add_to_unknown_group.json` | - |
| B-GRP-013 | Add a user to a normal group returns 200 with id, name, siteRole and authSetting. | assumed | Not captured. The live test only used All Users. | `TestUserAndGroupCRUD` |
| B-GRP-014 | Add a user that is already in a normal group returns 409 code 409011. | assumed | Live showed 409011 for All Users only. | `TestUserAndGroupCRUD` |
| B-GRP-015 | Remove a user from a normal group returns 204. | assumed | Not captured. | `TestUserAndGroupCRUD` |
| B-GRP-016 | Remove a user who is not a member returns 404 code 404002. | assumed | Not captured. | - |
| B-GRP-017 | All Users holds every user, including the hidden system account. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/group_users.json` | `TestHiddenSystemAccountAndAllUsers` |
| B-PERM-001 | The four permission GET endpoints return the permissions document. | verified-live | 2026-12-10, API 3.27, PAT. `testdata/live/pat/project_permissions.json`, `testdata/live/pat/project_default_perms_workbooks.json`, `testdata/live/pat/workbook_permissions.json`, `testdata/live/pat/view_permissions.json` | `TestClientSmokePAT` |
| B-PERM-002 | A permission GET on an unknown project, workbook or view returns 404 code 404005, 404006 or 404011. | verified-live | 2026-12-10, API 3.27, not recorded. `testdata/live/errors/unknown_project_perms.json`, `testdata/live/errors/unknown_project_default_perms.json`, `testdata/live/errors/unknown_workbook_perms.json`, `testdata/live/errors/unknown_view_perms.json` | - |
| B-PERM-003 | Permission PUT returns 200 with the full permissions document. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/4_workbook_a_add_read.json`, `testdata/live/lifecycle/4_project_a_add_read.json`, `testdata/live/lifecycle/4_project_default_workbooks_a_add_read.json` | `TestPermissionLifecycle` |
| B-PERM-004 | Permission PUT is idempotent. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/4_workbook_b_add_read_again.json`, `testdata/live/lifecycle/4_project_b_add_read_again.json`, `testdata/live/lifecycle/4_project_default_workbooks_b_add_read_again.json` | `TestPermissionLifecycle` |
| B-PERM-005 | Permission DELETE returns 204. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/4_workbook_d_delete_read_allow.meta.json`, `testdata/live/lifecycle/4_project_d_delete_read_allow.meta.json`, `testdata/live/lifecycle/4_project_default_workbooks_d_delete_read_allow.meta.json` | `TestPermissionLifecycle` |
| B-PERM-006 | Permission DELETE of a grant that does not exist returns 404 code 404014 on projects and workbooks. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/4_workbook_e_delete_again.json`, `testdata/live/lifecycle/4_project_e_delete_again.json`, `testdata/live/lifecycle/54_perm_delete_never_granted.json` | `TestPermissionLifecycle` |
| B-PERM-007 | Permission DELETE of a grant that does not exist on default workbook permissions returns 404 code 404021. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/4_project_default_workbooks_e_delete_again.json` | `TestPermissionLifecycle` |
| B-PERM-008 | Permission PUT with an unknown capability or mode returns 404 code 404013. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/50_perm_bogus_capability.json`, `testdata/live/lifecycle/51_perm_bogus_mode.json` | `TestPermissionLifecycle` |
| B-PERM-009 | Permission DELETE with an unknown capability returns 404 code 404013. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/55_perm_delete_bogus_capability.json` | - |
| B-PERM-010 | Permission PUT for an unknown user returns 404 code 404002. For an unknown workbook it returns 404006. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/52_perm_unknown_user.json`, `testdata/live/lifecycle/53_perm_unknown_workbook.json` | - |
| B-PERM-011 | Permission PUT or DELETE on a view whose workbook shows tabs returns 403 code 403096. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/4_view_a_add_read.json`, `testdata/live/lifecycle/4_view_d_delete_read_allow.json` | `TestPermissionLifecycle` |
| B-PERM-012 | Permission PUT or DELETE on a view whose workbook hides tabs succeeds. | assumed | Not captured. | - |
| B-PERM-013 | Deny mode can be added and deleted. | verified-live | 2026-12-10, API 3.27, JWT. `testdata/live/lifecycle/56_perm_inconsistent_deny_then_delete.json`, `testdata/live/lifecycle/57_perm_delete_deny.meta.json` | - |
| B-PERM-014 | A grant for the same grantee and capability with the other mode replaces the earlier grant. | assumed | Not captured. | - |
| B-PERM-015 | Permission calls with a group grantee behave like user grantees. | assumed | Not captured. | - |
| B-PERM-016 | Permission PUT with no grantee capabilities returns 400 code 400000. | assumed | Not captured. | - |
| B-PERM-017 | The permissions document leaves out granteeCapabilities when there are no grants. | assumed | Not captured. | - |
| B-PERM-018 | Only 23 capability names are valid. The mock list comes from Tableau documentation. | assumed | Live accepted Read, Write, Filter, ShareView, Connect and others. It rejected Bogus. | - |
| B-PERM-019 | Permission PUT applies all grants or none. | assumed | Not captured. | - |
| B-PERM-020 | Permission DELETE checks the resource, then the view, then the capability, then the grantee, then the grant. | assumed | Only single-fault cases were captured. | - |
| B-FAULT-001 | Rate limit returns 429 with code 429000, summary Too Many Requests and a Retry-After header. | assumed | Live was never rate limited. Live responses carried no rate limit headers. | `TestFaultsAndExpiry` |
| B-FAULT-002 | InjectFault and FailNext return configured errors. Default code is the status plus 000. This is a mock helper. | assumed | Mock helper. No live equivalent. | `TestFaultsAndExpiry` |
| B-FAULT-003 | A token removed with ExpireToken returns 401 code 401002. | assumed | Live code for an expired session was not captured. | `TestFaultsAndExpiry` |

## Routes

Each default route and the rows that cover it.

| Route | Rows |
| --- | --- |
| `POST /auth/signin` | B-AUTH-001, B-JWT-001 |
| `POST /auth/signout` | B-AUTH-008 |
| `GET /sites/{site}` | B-SITE-001, B-SCOPE-006 |
| `GET /sites/{site}/site-auth-configurations` | B-SITE-002, B-SCOPE-010 |
| `GET /sites/{site}/users` | B-USER-001 |
| `POST /sites/{site}/users` | B-USER-003, B-SCOPE-011 |
| `GET /sites/{site}/users/{user}` | B-USER-002 |
| `PUT /sites/{site}/users/{user}` | B-USER-009, B-SCOPE-012 |
| `DELETE /sites/{site}/users/{user}` | B-USER-014, B-SCOPE-013 |
| `GET /sites/{site}/groups` | B-GRP-001 |
| `POST /sites/{site}/groups` | B-GRP-004, B-SCOPE-014 |
| `DELETE /sites/{site}/groups/{group}` | B-GRP-007, B-SCOPE-016 |
| `GET /sites/{site}/groups/{group}/users` | B-GRP-002 |
| `POST /sites/{site}/groups/{group}/users` | B-GRP-009, B-GRP-013 |
| `DELETE /sites/{site}/groups/{group}/users/{user}` | B-GRP-010, B-GRP-015 |
| `GET /sites/{site}/projects` | B-CONT-001 |
| `GET /sites/{site}/workbooks` | B-CONT-002 |
| `GET /sites/{site}/workbooks/{workbook}` | B-CONT-003 |
| `GET /sites/{site}/workbooks/{workbook}/views` | B-CONT-004 |
| `GET /sites/{site}/views` | B-CONT-005 |
| `GET /sites/{site}/projects/{resource}/permissions` | B-PERM-001, B-SCOPE-008 |
| `PUT /sites/{site}/projects/{resource}/permissions` | B-PERM-003, B-SCOPE-017 |
| `DELETE /sites/{site}/projects/{resource}/permissions/users/{grantee}/{capability}/{mode}` | B-PERM-005, B-SCOPE-018 |
| `DELETE /sites/{site}/projects/{resource}/permissions/groups/{grantee}/{capability}/{mode}` | B-PERM-015, B-SCOPE-018 |
| `GET /sites/{site}/projects/{resource}/default-permissions/workbooks` | B-PERM-001, B-SCOPE-008 |
| `PUT /sites/{site}/projects/{resource}/default-permissions/workbooks` | B-PERM-003, B-SCOPE-017 |
| `DELETE /sites/{site}/projects/{resource}/default-permissions/workbooks/users/{grantee}/{capability}/{mode}` | B-PERM-005, B-SCOPE-018 |
| `DELETE /sites/{site}/projects/{resource}/default-permissions/workbooks/groups/{grantee}/{capability}/{mode}` | B-PERM-015, B-SCOPE-018 |
| `GET /sites/{site}/workbooks/{resource}/permissions` | B-PERM-001, B-SCOPE-008 |
| `PUT /sites/{site}/workbooks/{resource}/permissions` | B-PERM-003, B-SCOPE-017 |
| `DELETE /sites/{site}/workbooks/{resource}/permissions/users/{grantee}/{capability}/{mode}` | B-PERM-005, B-SCOPE-018 |
| `DELETE /sites/{site}/workbooks/{resource}/permissions/groups/{grantee}/{capability}/{mode}` | B-PERM-015, B-SCOPE-018 |
| `GET /sites/{site}/views/{resource}/permissions` | B-PERM-001, B-SCOPE-008 |
| `PUT /sites/{site}/views/{resource}/permissions` | B-PERM-003, B-SCOPE-017 |
| `DELETE /sites/{site}/views/{resource}/permissions/users/{grantee}/{capability}/{mode}` | B-PERM-005, B-SCOPE-018 |
| `DELETE /sites/{site}/views/{resource}/permissions/groups/{grantee}/{capability}/{mode}` | B-PERM-015, B-SCOPE-018 |
