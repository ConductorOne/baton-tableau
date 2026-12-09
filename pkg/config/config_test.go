package config

import (
	"testing"

	"github.com/conductorone/baton-sdk/pkg/field"
	"github.com/stretchr/testify/require"
)

func base() *Tableau {
	return &Tableau{
		ServerPath: "https://prod-uk-a.online.tableau.com",
		SiteId:     "example",
		ApiVersion: "3.27",
	}
}

func withPersonalAccessToken(c *Tableau) {
	c.AccessTokenName = "conductor1"
	c.AccessTokenSecret = "secret"
}

func withConnectedApp(c *Tableau) {
	c.ConnectedAppClientId = "client-id"
	c.ConnectedAppSecretId = "secret-id"
	c.ConnectedAppSecretValue = "secret-value"
	c.ConnectedAppUsername = "svc.tableau@example.com"
}

func TestConfigAuthGroups(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		group   string
		mutate  func(*Tableau)
		wantErr string
	}{
		{
			name:   "personal access token is accepted when no group is selected",
			mutate: withPersonalAccessToken,
		},
		{
			name:   "personal access token is accepted in its group",
			group:  PersonalAccessTokenGroup,
			mutate: withPersonalAccessToken,
		},
		{
			name:   "connected app is accepted in its group",
			group:  ConnectedAppGroup,
			mutate: withConnectedApp,
		},
		{
			name:    "no credentials is rejected when no group is selected",
			mutate:  func(c *Tableau) {},
			wantErr: "access-token-name",
		},
		{
			name:  "half a personal access token is rejected",
			group: PersonalAccessTokenGroup,
			mutate: func(c *Tableau) {
				c.AccessTokenName = "conductor1"
			},
			wantErr: "access-token-secret",
		},
		{
			name:  "half a connected app is rejected",
			group: ConnectedAppGroup,
			mutate: func(c *Tableau) {
				c.ConnectedAppClientId = "client-id"
				c.ConnectedAppSecretId = "secret-id"
			},
			wantErr: "connected-app-secret-value",
		},
		{
			name:    "connected app credentials are rejected when no group is selected",
			mutate:  withConnectedApp,
			wantErr: "access-token-name",
		},
		{
			name:    "personal access token credentials are rejected in the connected app group",
			group:   ConnectedAppGroup,
			mutate:  withPersonalAccessToken,
			wantErr: "connected-app-client-id",
		},
		{
			name:  "fields of the other group are ignored",
			group: ConnectedAppGroup,
			mutate: func(c *Tableau) {
				withConnectedApp(c)
				c.AccessTokenName = "conductor1"
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			cfg := base()
			test.mutate(cfg)

			var opts []field.Option
			if test.group != "" {
				opts = append(opts, field.WithAuthMethod(test.group))
			}

			err := field.Validate(Config, cfg, opts...)
			if test.wantErr == "" {
				require.NoError(t, err)
				return
			}

			require.ErrorContains(t, err, test.wantErr)
		})
	}
}

func TestConfigGroupsShareConnectionFields(t *testing.T) {
	t.Parallel()

	require.Len(t, Config.FieldGroups, 2)

	var defaults int
	for _, group := range Config.FieldGroups {
		if group.Default {
			defaults++
		}

		names := make(map[string]bool)
		for _, f := range group.Fields {
			names[f.FieldName] = true
		}
		require.True(t, names[ServerPath.FieldName], "%s must include server-path", group.Name)
		require.True(t, names[SiteID.FieldName], "%s must include site-id", group.Name)
		require.True(t, names[APIVersion.FieldName], "%s must include api-version", group.Name)
	}
	require.Equal(t, 1, defaults)
}
