package connector

import (
	"context"
	"fmt"
	"io"

	v2 "github.com/conductorone/baton-sdk/pb/c1/connector/v2"
	"github.com/conductorone/baton-sdk/pkg/annotations"
	"github.com/conductorone/baton-sdk/pkg/cli"
	"github.com/conductorone/baton-sdk/pkg/connectorbuilder"
	"github.com/conductorone/baton-sdk/pkg/field"
	"github.com/conductorone/baton-tableau/pkg/client"
	cfg "github.com/conductorone/baton-tableau/pkg/config"
)

type Connector struct {
	client *client.Client
}

func (c *Connector) Close() error {
	return nil
}

func (c *Connector) ResourceSyncers(ctx context.Context) []connectorbuilder.ResourceSyncerV2 {
	return []connectorbuilder.ResourceSyncerV2{
		newUserBuilder(c.client),
		newSiteBuilder(c.client),
		newGroupBuilder(c.client),
		newLicenseBuilder(c.client),
		newProjectBuilder(c.client),
		newWorkbookBuilder(c.client),
		newViewBuilder(c.client),
	}
}

func (c *Connector) Asset(ctx context.Context, asset *v2.AssetRef) (string, io.ReadCloser, error) {
	return "", nil, nil
}

func New(ctx context.Context, tc *cfg.Tableau, opts *cli.ConnectorOpts) (connectorbuilder.ConnectorBuilderV2, []connectorbuilder.Opt, error) {
	group := selectedAuthGroup(opts)

	if err := field.Validate(cfg.Config, tc, field.WithAuthMethod(group)); err != nil {
		return nil, nil, err
	}

	tableauClient, err := client.New(ctx, clientConfig(tc, group))
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create client: %w", err)
	}

	return &Connector{client: tableauClient}, nil, nil
}

func selectedAuthGroup(opts *cli.ConnectorOpts) string {
	if opts == nil || opts.SelectedAuthMethod == "" {
		return cfg.PersonalAccessTokenGroup
	}
	return opts.SelectedAuthMethod
}

// clientConfig builds the client credentials for the selected auth group.
func clientConfig(tc *cfg.Tableau, group string) client.Config {
	c := client.Config{
		ServerPath:      tc.ServerPath,
		SiteID:          tc.SiteId,
		APIVersion:      tc.ApiVersion,
		BaseURLOverride: tc.BaseUrl,
	}

	if group == cfg.ConnectedAppGroup {
		c.ConnectedApp = &client.ConnectedApp{
			ClientID:    tc.ConnectedAppClientId,
			SecretID:    tc.ConnectedAppSecretId,
			SecretValue: tc.ConnectedAppSecretValue,
			Username:    tc.ConnectedAppUsername,
		}
		return c
	}

	c.PersonalAccessToken = &client.PersonalAccessToken{
		Name:   tc.AccessTokenName,
		Secret: tc.AccessTokenSecret,
	}

	return c
}

func (c *Connector) Metadata(ctx context.Context) (*v2.ConnectorMetadata, error) {
	return &v2.ConnectorMetadata{
		DisplayName: "Tableau",
		Description: "Connector syncing users, groups, sites, licenses, projects, workbooks, and views from Tableau to Baton.",
		AccountCreationSchema: &v2.ConnectorAccountCreationSchema{
			FieldMap: map[string]*v2.ConnectorAccountCreationSchema_Field{
				"email": {
					DisplayName: "Email",
					Required:    true,
					Description: "The email address of the user.",
					Field: &v2.ConnectorAccountCreationSchema_Field_StringField{
						StringField: &v2.ConnectorAccountCreationSchema_StringField{},
					},
					Placeholder: "Email",
					Order:       1,
				},
				"siteRole": {
					DisplayName: "Site Role",
					Required:    true,
				Description: `The role to assign to the user on the site. Valid values:
				Creator, Explorer, ExplorerCanPublish, SiteAdministratorExplorer, SiteAdministratorCreator, Viewer, or Unlicensed.
				See: https://help.tableau.com/current/api/rest_api/en-us/REST/rest_api_concepts_new_site_roles.htm`,
					Field: &v2.ConnectorAccountCreationSchema_Field_StringField{
						StringField: &v2.ConnectorAccountCreationSchema_StringField{},
					},
					Placeholder: "Site Role",
					Order:       2,
				},
				"withMFA": {
					DisplayName: "With MFA",
					Required:    false,
					Description: `If true, creates users with TableauIDWithMFA authentication instead of using the site's IDP configuration (SAML). Defaults to false.`,
					Field: &v2.ConnectorAccountCreationSchema_Field_BoolField{
						BoolField: &v2.ConnectorAccountCreationSchema_BoolField{},
					},
					Order: 3,
				},
				"idpConfigurationName": {
					DisplayName: "IDP Configuration Name",
					Required:    false,
					Description: `The name of the SAML IDP configuration to use for user authentication. 
						Only required when multiple SAML IDP configurations are enabled on the site.
						If only one SAML IDP exists, it will be used automatically. 
						If no SAML IDPs exist, set withMFA=true instead.`,
					Field: &v2.ConnectorAccountCreationSchema_Field_StringField{
						StringField: &v2.ConnectorAccountCreationSchema_StringField{},
					},
					Placeholder: "IDP Configuration Name",
					Order:       4,
				},
			},
		},
	}, nil
}

func (c *Connector) Validate(ctx context.Context) (annotations.Annotations, error) {
	_, annos, err := c.client.GetSite(ctx)
	if err != nil {
		return annos, fmt.Errorf("failed to validate connection: %w", err)
	}

	return annos, nil
}
