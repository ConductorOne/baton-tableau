# `baton-tableau` [![Go Reference](https://pkg.go.dev/badge/github.com/conductorone/baton-tableau.svg)](https://pkg.go.dev/github.com/conductorone/baton-tableau) ![ci](https://github.com/conductorone/baton-tableau/actions/workflows/ci.yaml/badge.svg)

`baton-tableau` is a connector for Tableau built using the [Baton SDK](https://github.com/conductorone/baton-sdk).

Check out [Baton](https://github.com/conductorone/baton) to learn more about the project in general.

# Prerequisites

- **Tableau Cloud** or **Tableau Server** with REST API access
- A user account with **Site Administrator Explorer** or **Site Administrator Creator** role
- A **Personal Access Token (PAT)** generated from that administrator account

# Getting Started

## brew

```
brew install conductorone/baton/baton conductorone/baton/baton-tableau
baton-tableau --access-token-name your-token-name --access-token-secret your-token-secret --server-path us-east-1.online.tableau.com --site-id your-site-id
baton resources
```

## docker

```
docker run --rm -v $(pwd):/out -e BATON_ACCESS_TOKEN_NAME=your-token-name -e BATON_ACCESS_TOKEN_SECRET=your-token-secret -e BATON_SERVER_PATH=us-east-1.online.tableau.com -e BATON_SITE_ID=your-site-id public.ecr.aws/conductorone/baton-tableau:latest -f "/out/sync.c1z"
```

To authenticate with a connected app instead, set `BATON_AUTH_METHOD=connected-app-group` and the connected app variables:

```
docker run --rm -v $(pwd):/out -e BATON_AUTH_METHOD=connected-app-group -e BATON_CONNECTED_APP_CLIENT_ID=your-client-id -e BATON_CONNECTED_APP_SECRET_ID=your-secret-id -e BATON_CONNECTED_APP_SECRET_VALUE=your-secret-value -e BATON_CONNECTED_APP_USERNAME=user@example.com -e BATON_SERVER_PATH=us-east-1.online.tableau.com -e BATON_SITE_ID=your-site-id public.ecr.aws/conductorone/baton-tableau:latest -f "/out/sync.c1z"
```

Inspect the result:

```
docker run --rm -v $(pwd):/out ghcr.io/conductorone/baton:latest -f "/out/sync.c1z" resources
```

## source

```
go install github.com/conductorone/baton/cmd/baton@main
go install github.com/conductorone/baton-tableau/cmd/baton-tableau@main

baton-tableau --access-token-name your-token-name --access-token-secret your-token-secret --server-path us-east-1.online.tableau.com --site-id your-site-id

baton resources
```

# Data Model

`baton-tableau` will pull down information about the following resources:

- **Sites** — The Tableau site the connector is authenticated against (top-level resource)
- **Users** — All users on the site with email, site role, auth setting, and last login
- **Groups** — Tableau groups with membership information
- **Licenses** — License tiers (Creator, Explorer, Viewer, Unlicensed) with role-based assignment and purchased/consumed seat counts
- **Projects** — Tableau projects with `View` and `Publish` permission assignments, plus the 16 `Workbook / ...` permissions that apply to the workbooks inside the project, for users and groups
- **Workbooks** — Tableau workbooks with 16 granular permission assignments for users and groups
- **Views** — Individual dashboards/views with granular permissions (inherited from workbook when `showTabs=true`)

`baton-tableau` supports the following provisioning operations:

| Resource Type | Operation | Description |
|---------------|-----------|-------------|
| Users | Create | Create new users with email, site role, and IDP/MFA authentication |
| Users | Delete | Remove users from the site |
| Site Roles | Grant/Revoke | Assign/remove site-wide roles (Creator, Explorer, SiteAdministratorCreator, etc.) |
| Licenses | Grant/Revoke | Assign/remove license tiers by updating site role |
| Groups | Grant/Revoke | Add/remove users from groups |
| Projects | Grant/Revoke | Assign/remove the `View` and `Publish` project permissions, plus the 16 `Workbook / ...` default workbook permissions, for users and groups |
| Workbooks | Grant/Revoke | Assign/remove 16 granular permissions for users and groups |
| Views | Grant/Revoke | Assign/remove view permissions for users and groups (when `showTabs=false`) |

## Important Notes

- **Connection validation**: The connector validates credentials on startup by calling `GetSite()`. Invalid credentials or unreachable servers fail immediately with a clear error.
- **showTabs**: When a workbook has `showTabs=true`, view-level permissions are inherited from the workbook and cannot be modified independently. Grant/Revoke on those views are blocked with a descriptive error.
- **Views in Personal Space**: Workbooks in a user's Personal Space (not under any project) are not synced, and therefore their views are not synced either.
- **Server Administrators**: Users with `ServerAdministrator` site role are skipped during group membership sync (server-level admins are not site-scoped).
- **Grant expansion**: Group-based permissions on projects, workbooks, and views are supported. When a group has a permission, all members inherit it. Revoking such a permission from a single member does not remove their access: Tableau has no user-level assignment to remove, so the revoke returns `GrantAlreadyRevoked` and the next sync derives the permission from the group again. Revoke from the group, or remove the user from the group.
- **"All Users" group**: Tableau automatically adds every user to the built-in "All Users" group. This group cannot be modified via the API: Grant is a no-op because the user is already a member, and Revoke returns an error. The connector syncs its membership to show each user's base site role.
- **Site roles**: Grant and Revoke check the user's current role first and never overwrite a role they didn't target. See docs/connector.mdx for the exact rules.
- **ServerAdministrator**: This Tableau Server role is sync-only; the connector cannot assign it. Granting a different site role, or a license tier other than Creator (which they already hold), to a user who holds `ServerAdministrator` fails with `FailedPrecondition` and writes nothing. Revoking a held `ServerAdministrator` sets the user to `Unlicensed`; the connector cannot restore it, so a server administrator has to restore it in Tableau.
- **License grant is tier-aware**: A tier is a view of the user's single site role (for example, `SiteAdministratorCreator` already satisfies Creator), and the four tiers form one exclusion group (`tableau-license`) with no default tier or ranking. Granting a tier the user already holds is a no-op that keeps their role and returns `GrantAlreadyExists`. Granting a different tier to a user holding `SiteAdministrator`, `SiteAdministratorCreator`, `SiteAdministratorExplorer`, or `ServerAdministrator` fails with `FailedPrecondition`: change those roles through the Site Role entitlement (it assigns `SiteAdministrator*`; this connector does not assign `ServerAdministrator`). Any other user is set to the tier's base role, with `GrantReplaced` only when the previous role belonged to a recognized tier. A missing user returns `NotFound`.
- **License revoke sets the user to Unlicensed**: A user who still holds the tier is set to `Unlicensed`, including the four admin roles above; C1 may show the `Unlicensed` grant only after a later sync. A missing user, or one who no longer holds the tier, returns `GrantAlreadyRevoked` with no write; so does revoking Unlicensed from an Unlicensed user, and the next sync still shows that user as Unlicensed. Re-assign `SiteAdministrator*` roles through the Site Role entitlement. `ServerAdministrator` exists only on Tableau Server and this connector does not assign it, so a revoked Server Administrator stays Unlicensed until a server administrator restores the role in Tableau. Revoke also fails if the user belongs to a group with a "Grant role on sign in" minimum site role; remove them from that group first.
- **Self-lockout guard**: A license or site-role Grant or Revoke that would write a role change for the user the connector signs in as (the Personal Access Token owner) fails with `FailedPrecondition` and writes nothing. No-op outcomes (`GrantAlreadyExists`, `GrantAlreadyRevoked`) are unchanged.
- **Known limitation**: A site-role write changes the license tier and the other way around, but C1 only updates the grant of the entitlement that was written. The other grant (license or site role) is corrected on the next sync.
- **Locked project names**: Inherited workbook grants for locked projects are found by filtering workbooks on the project name, and Tableau rejects filters containing commas (`,`) or ampersands (`&`). Locked projects whose names contain these characters are skipped for inherited workbook grants and a warning is logged. Rename those projects to sync their inherited access.
- **Idempotency**: Granting a permission that already exists returns success (not an error). Revoking a permission that is already removed also returns success.

# Credentials Setup

## Personal Access Token (PAT)

1. Sign in to your Tableau Cloud or Tableau Server instance
2. Click on your profile icon in the top-right corner and select **"My Account Settings"**
3. Scroll down to the **"Personal Access Tokens"** section
4. Enter a **Token Name** and click **"Create new token"**
5. Copy the **Token Secret** immediately — it is displayed only once

> **Important**: The user account must have **Site Administrator Explorer** (read-only sync) or **Site Administrator Creator** (sync + provisioning) role. PAT creation must be enabled by a site administrator.

> **Note**: A PAT belongs to an individual, so the connector inherits that account's lifecycle. Tableau also expires every PAT — after 1 to 365 days depending on site settings, and after 15 consecutive days of non-use. For a permanent integration, prefer a connected app.

**Documentation:**
- Tableau Cloud: https://help.tableau.com/current/online/en-us/security_personal_access_tokens.htm
- Tableau Server: https://help.tableau.com/current/server/en-us/security_personal_access_tokens.htm

## Connected app (direct trust)

Tableau Cloud only, October 2023 and later. A connected app is a site-level trust rather than a user's token. Its secret does not expire on its own; you rotate it when you choose to.

1. Sign in as a site administrator and go to **Settings** > **Connected Apps**
2. Click **New Connected App** > **Direct Trust**, name it, and click **Create**
3. Copy the **Client ID**, then generate a secret and copy its **Secret ID** and **Secret Value** — the value is displayed only once
4. Set the app's status to **Enabled** — it is created disabled, and a disabled app refuses every sign-in
5. Choose the Tableau user the connector acts as, and note its email address

> **Important**: The acting user needs the same site administrator role a PAT owner would. Access level and domain allowlist can be left at their defaults; they restrict embedded content, not REST API calls.

> **Note on scopes**: A direct trust app has no scope list of its own. The connector requests scopes in the signed assertion, and that claim is the only scope control, so there is nothing to grant here. It asks for `tableau:content:read`, `tableau:sites:read`, `tableau:users:*`, `tableau:groups:read`, `tableau:groups:update` and the three `tableau:permissions:*` scopes. It deliberately does not ask for `tableau:projects:*` or `tableau:workbooks:*`: it reads those objects, which `tableau:content:read` covers, and edits their permissions, which the permission scopes cover, so the wildcards would only add project deletion and workbook publishing to what a leaked session could do.

Scopes by operation:

| Operation | Tableau REST method | Scope |
|-----------|---------------------|-------|
| Read site details | Query Site | `tableau:sites:read` |
| Sync users | Get Users on Site, Get User on Site | `tableau:users:*` |
| Sync groups and members | Get Groups, Get Users in Group | `tableau:groups:read` |
| Sync projects, workbooks and views | Query Projects, Query Workbooks for Site, Query Workbook, Query Views for Workbook | `tableau:content:read` |
| Sync permissions | List project, default workbook, workbook and view permissions | `tableau:permissions:read` |
| Create an account | Add User to Site | `tableau:users:*` (`tableau:users:create`) |
| Delete an account | Remove User from Site | `tableau:users:*` (`tableau:users:delete`) |
| Change a site role or license | Update User | `tableau:users:*` (`tableau:users:update`) |
| Add or remove a group member | Add User to Group, Remove User from Group | `tableau:groups:update` |
| Grant a project, default workbook, workbook or view permission | Add Permissions | `tableau:permissions:update` |
| Revoke a project, default workbook, workbook or view permission | Delete Permission | `tableau:permissions:delete` |
| Look up identity providers during account creation | List Site Auth Configurations | None. Tableau offers no JWT scope for this call, so a connected app is refused and the connector uses the site default |

Sync-only deployments still sign the same scope list.

> **Known gap**: Tableau publishes no scope covering site authentication configurations, so IDP discovery during account creation is refused under a connected app — observed as `401002 Unauthorized Access` against a Tableau Cloud site where the same call succeeds under a PAT. The connector treats that refusal as discovery being unavailable only when it signed in with a connected app; under a PAT the same status is a real failure and is reported. When no `idpConfigurationName` is given the connector treats the refusal as discovery being unavailable and falls back to the site's default authentication setting. On a site with several IDPs that is a real behaviour difference: a PAT would stop and ask you to name one, a connected app takes the site default. Set `idpConfigurationName` explicitly if that matters, and provisioning will fail loudly rather than guess.

**Documentation:** https://help.tableau.com/current/online/en-us/connected_apps_direct.htm

## Configuration Flags

Authenticate with **either** a personal access token **or** a connected app. Select one with `--auth-method`; only the fields of the selected method are validated, and an incomplete set is rejected before the connector contacts Tableau.

| Flag | Required | Description |
|------|----------|-------------|
| `--auth-method` | No | Authentication method: `personal-access-token-group` (default) or `connected-app-group` |
| `--access-token-name` | With PAT | Name of the Personal Access Token. Tableau treats the name and secret as a pair, so a stale name alongside a fresh secret fails exactly as an expired token does |
| `--access-token-secret` | With PAT | Secret value of the Personal Access Token |
| `--connected-app-client-id` | With connected app | Client ID of a direct trust connected app |
| `--connected-app-secret-id` | With connected app | Secret ID of the connected app |
| `--connected-app-secret-value` | With connected app | Secret value of the connected app |
| `--connected-app-username` | With connected app | Email address of the Tableau user the connector acts as |
| `--server-path` | Yes | Base URL **without** `/api/<version>` suffix. Examples: `us-east-1.online.tableau.com` (Cloud), `your-server-hostname` (Server) |
| `--site-id` | No | Content URL of the site (e.g., `mycompany`). Can be found after `/site/` in the browser URL. Leave empty for the default site on Tableau Server |
| `--api-version` | No | Tableau REST API version (default: `3.27`). Can be changed to match your server's supported version — see [API version reference](https://help.tableau.com/current/api/rest_api/en-us/REST/rest_api_concepts_versions.htm) |

## Account Creation Schema

When creating users via provisioning, the `--create-account-profile` JSON accepts:

| Field | Required | Description |
|-------|----------|-------------|
| `email` | Yes | Email address used as the user's login name |
| `siteRole` | Yes | Site role: `Creator`, `Explorer`, `ExplorerCanPublish`, `SiteAdministratorExplorer`, `SiteAdministratorCreator`, `Viewer`, `Unlicensed`. See [Tableau REST API Site Roles](https://help.tableau.com/current/api/rest_api/en-us/REST/rest_api_concepts_new_site_roles.htm) |
| `withMFA` | No | If `true`, creates user with `TableauIDWithMFA` authentication. Default: `false` (uses SAML IDP) |
| `idpConfigurationName` | No | Name of a specific SAML IDP when multiple are configured. Auto-selected if only one exists |

# Contributing, Support and Issues

We started Baton because we were tired of taking screenshots and manually building spreadsheets. We welcome contributions, and ideas, no matter how small -- our goal is to make identity and permissions sprawl less painful for everyone. If you have questions, problems, or ideas: Please open a Github Issue!

See [CONTRIBUTING.md](https://github.com/ConductorOne/baton/blob/main/CONTRIBUTING.md) for more details.

# `baton-tableau` Command Line Usage

```
baton-tableau

Usage:
  baton-tableau [flags]
  baton-tableau [command]

Available Commands:
  capabilities       Get connector capabilities
  completion         Generate the autocompletion script for the specified shell
  help               Help about any command

Flags:
      --access-token-name string     required: Access token name used to connect to the Tableau API ($BATON_ACCESS_TOKEN_NAME)
      --access-token-secret string   required: Access token secret used to connect to the Tableau API ($BATON_ACCESS_TOKEN_SECRET)
      --api-version string           API version of your Tableau Server or Tableau Cloud instance ($BATON_API_VERSION) (default "3.27")
      --auth-method string                               ($BATON_AUTH_METHOD)
      --client-id string             The client ID used to authenticate with ConductorOne ($BATON_CLIENT_ID)
      --client-secret string         The client secret used to authenticate with ConductorOne ($BATON_CLIENT_SECRET)
      --connected-app-client-id string                   required: Client ID of a Tableau connected app configured for direct trust ($BATON_CONNECTED_APP_CLIENT_ID)
      --connected-app-secret-id string                   required: Secret ID of the Tableau connected app ($BATON_CONNECTED_APP_SECRET_ID)
      --connected-app-secret-value string                required: Secret value of the Tableau connected app ($BATON_CONNECTED_APP_SECRET_VALUE)
      --connected-app-username string                    required: Email address of the Tableau user the connector acts as. Needs the same site administrator rights as a personal access token owner ($BATON_CONNECTED_APP_USERNAME)
  -f, --file string                  The path to the c1z file to sync with ($BATON_FILE) (default "sync.c1z")
  -h, --help                         help for baton-tableau
      --log-format string            The output format for logs: json, console ($BATON_LOG_FORMAT) (default "json")
      --log-level string             The log level: debug, info, warn, error ($BATON_LOG_LEVEL) (default "info")
  -p, --provisioning                 This must be set in order for provisioning actions to be enabled ($BATON_PROVISIONING)
      --server-path string           required: Base URL of your Tableau Server or Tableau Cloud instance ($BATON_SERVER_PATH)
      --site-id string               Site ID (content URL) of the Tableau site to connect to ($BATON_SITE_ID)
      --ticketing                    This must be set to enable ticketing support ($BATON_TICKETING)
  -v, --version                      version for baton-tableau

Use "baton-tableau [command] --help" for more information about a command.
```

Set `--auth-method` to `personal-access-token-group` (default) or `connected-app-group`. Each method requires only its own credential flags.
