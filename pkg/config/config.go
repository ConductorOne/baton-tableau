package config

import (
	"github.com/conductorone/baton-sdk/pkg/field"
)

const (
	PersonalAccessTokenGroup = "personal-access-token-group"
	ConnectedAppGroup        = "connected-app-group"
)

var (
	AccessTokenName = field.StringField(
		"access-token-name",
		field.WithDisplayName("Access Token Name"),
		field.WithDescription("Access token name used to connect to the Tableau API"),
		field.WithRequired(true),
	)

	AccessTokenSecret = field.StringField(
		"access-token-secret",
		field.WithDisplayName("Access Token Secret"),
		field.WithDescription("Access token secret used to connect to the Tableau API"),
		field.WithIsSecret(true),
		field.WithRequired(true),
	)

	ConnectedAppClientID = field.StringField(
		"connected-app-client-id",
		field.WithDisplayName("Connected App Client ID"),
		field.WithDescription("Client ID of a Tableau connected app configured for direct trust"),
		field.WithRequired(true),
	)

	ConnectedAppSecretID = field.StringField(
		"connected-app-secret-id",
		field.WithDisplayName("Connected App Secret ID"),
		field.WithDescription("Secret ID of the Tableau connected app"),
		field.WithRequired(true),
	)

	ConnectedAppSecretValue = field.StringField(
		"connected-app-secret-value",
		field.WithDisplayName("Connected App Secret Value"),
		field.WithDescription("Secret value of the Tableau connected app"),
		field.WithIsSecret(true),
		field.WithRequired(true),
	)

	ConnectedAppUsername = field.StringField(
		"connected-app-username",
		field.WithDisplayName("Connected App Username"),
		field.WithDescription("Email address of the Tableau user the connector acts as. Needs the same site administrator rights as a personal access token owner"),
		field.WithRequired(true),
	)

	ServerPath = field.StringField(
		"server-path",
		field.WithRequired(true),
		field.WithDisplayName("Server Path"),
		field.WithDescription("Base URL of your Tableau Server or Tableau Cloud instance"),
	)

	SiteID = field.StringField(
		"site-id",
		field.WithDisplayName("Site ID"),
		field.WithDescription("Site ID (content URL) of the Tableau site to connect to"),
	)

	APIVersion = field.StringField(
		"api-version",
		field.WithDisplayName("API Version"),
		field.WithDescription("API version of your Tableau Server or Tableau Cloud instance"),
		field.WithDefaultValue("3.27"),
	)

	BaseURL = field.StringField(
		"base-url",
		field.WithDisplayName("Base URL"),
		field.WithDescription("Override the Tableau API URL (for testing)"),
		field.WithHidden(true),
		field.WithExportTarget(field.ExportTargetCLIOnly),
	)

	ConfigurationFields = []field.SchemaField{
		AccessTokenName,
		AccessTokenSecret,
		ConnectedAppClientID,
		ConnectedAppSecretID,
		ConnectedAppSecretValue,
		ConnectedAppUsername,
		ServerPath,
		SiteID,
		APIVersion,
		BaseURL,
	}
)

//go:generate go run -tags=generate ./gen
var Config = field.NewConfiguration(
	ConfigurationFields,
	field.WithConnectorDisplayName("Tableau"),
	field.WithHelpUrl("/docs/baton/tableau"),
	field.WithIconUrl("/static/app-icons/tableau.svg"),
	field.WithFieldGroups([]field.SchemaFieldGroup{
		{
			Name:        PersonalAccessTokenGroup,
			DisplayName: "Personal access token",
			HelpText:    "Use a personal access token for authentication.",
			Fields:      []field.SchemaField{AccessTokenName, AccessTokenSecret, ServerPath, SiteID, APIVersion},
			Default:     true,
		},
		{
			Name:        ConnectedAppGroup,
			DisplayName: "Connected app",
			HelpText:    "Use a direct trust connected app for authentication.",
			Fields:      []field.SchemaField{ConnectedAppClientID, ConnectedAppSecretID, ConnectedAppSecretValue, ConnectedAppUsername, ServerPath, SiteID, APIVersion},
			Default:     false,
		},
	}),
)
