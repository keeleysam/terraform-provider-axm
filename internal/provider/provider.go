// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	mdmcommandexecutionaction "github.com/neilmartin83/terraform-provider-axm/internal/actions/mdm_command_execution"
	"github.com/neilmartin83/terraform-provider-axm/internal/actions/org_device_release"
	"github.com/neilmartin83/terraform-provider-axm/internal/actions/webhook_ping"
	"github.com/neilmartin83/terraform-provider-axm/internal/actions/webhook_redelivery"
	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/app"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/apps"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/audit_events"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/blueprint"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/blueprints"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/configuration"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/configurations"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/mdm_command_execution"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/mdm_device"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/mdm_devices"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/mdm_server"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/mdm_server_devices"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/mdm_servers"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/org_device"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/org_device_activation_lock_status"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/org_device_activity"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/org_device_applecare_coverage"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/org_device_assigned_server"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/org_devices"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/organizational_unit"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/organizational_units"
	packageinfo "github.com/neilmartin83/terraform-provider-axm/internal/resources/package"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/packages"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/user"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/user_group"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/user_groups"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/users"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/webhook"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/webhook_deliveries"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/webhooks"
)

// Constants for environment variable names.
const (
	envTeamID     = "AXM_TEAM_ID"
	envClientID   = "AXM_CLIENT_ID"
	envKeyID      = "AXM_KEY_ID"
	envPrivateKey = "AXM_PRIVATE_KEY"
	envScope      = "AXM_SCOPE"

	envAccessToken = "AXM_ACCESS_TOKEN"

	envMaxRequestsPerSecond     = "AXM_MAX_REQUESTS_PER_SECOND"
	defaultMaxRequestsPerSecond = 10

	// AXM_API_BASE_URL replaces the base URL chosen from the scope and AXM_TOKEN_URL replaces Apple's OAuth token endpoint, so tests can point the provider at a local fake of the Apple API.
	// Both are for tests and contributors only and are not documented for users.
	envAPIBaseURL = "AXM_API_BASE_URL"
	envTokenURL   = "AXM_TOKEN_URL"
)

// Ensure AxmProvider satisfies the provider.Provider interfaces.
var _ provider.Provider = &AxmProvider{}
var _ provider.ProviderWithListResources = &AxmProvider{}
var _ provider.ProviderWithActions = &AxmProvider{}

// AxmProvider defines the provider implementation.
type AxmProvider struct {
	client  *client.Client
	version string
}

// AxmProviderModel describes the provider data model for configuration.
type AxmProviderModel struct {
	TeamID     types.String `tfsdk:"team_id"`
	ClientID   types.String `tfsdk:"client_id"`
	KeyID      types.String `tfsdk:"key_id"`
	PrivateKey types.String `tfsdk:"private_key"`
	Scope      types.String `tfsdk:"scope"`

	AccessToken          types.String  `tfsdk:"access_token"`
	MaxRequestsPerSecond types.Float64 `tfsdk:"max_requests_per_second"`
}

func (p *AxmProvider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "axm"
	resp.Version = p.version
}

func (p *AxmProvider) Schema(ctx context.Context, req provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Automate device management actions and access data about devices that enroll using Automated Device Enrollment with the Apple School and Business Manager API. https://developer.apple.com/documentation/apple-school-and-business-manager-api",
		MarkdownDescription: "Automate device management actions and access data about devices that enroll using Automated Device Enrollment with the Apple School and Business Manager API.\n\n" +
			"> **⚠️ This is the final release of the `neilmartin83/axm` provider.**\n" +
			"> The provider is moving to the [macadmins](https://github.com/macadmins) GitHub organisation and future releases will be published as `macadmins/axm`.\n" +
			"> Once the new provider is available, migrate by updating your `required_providers` block:\n" +
			"> ```terraform\n" +
			"> terraform {\n" +
			">   required_providers {\n" +
			">     axm = {\n" +
			">       source  = \"macadmins/axm\"\n" +
			">     }\n" +
			">   }\n" +
			"> }\n" +
			"> ```\n" +
			"> If you have existing state, also run:\n" +
			"> ```shell\n" +
			"> terraform state replace-provider neilmartin83/axm macadmins/axm\n" +
			"> terraform init -upgrade\n" +
			"> ```\n" +
			"> See https://github.com/macadmins/terraform-provider-axm for details.",
		Attributes: map[string]schema.Attribute{
			"team_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Team ID for the client assertion. Defaults to `client_id`, which is what Apple expects. Can also be set with the `AXM_TEAM_ID` environment variable.",
			},
			"client_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The API account's client ID, such as `BUSINESSAPI.abcdef12-...`. Required unless `access_token` is set. Can also be set with the `AXM_CLIENT_ID` environment variable.",
			},
			"key_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The ID of the API account's key. Required unless `access_token` is set. Can also be set with the `AXM_KEY_ID` environment variable.",
			},
			"private_key": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "The contents (not the path) of the API account's private key file (`.pem`), downloaded from Apple Business or Apple School Manager. Required unless `access_token` is set. Can also be set with the `AXM_PRIVATE_KEY` environment variable.",
			},
			"scope": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The API scope: `business.api` (the default) for Apple Business or `school.api` for Apple School Manager. Many resources, data sources and all actions need `business.api`. Can also be set with the `AXM_SCOPE` environment variable.",
				Validators: []validator.String{
					stringvalidator.OneOf("business.api", "school.api"),
				},
			},
			"access_token": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "An access token fetched earlier for the same API account, used instead of requesting a new one. Apple's token endpoint throttles an API account for more than an hour (in testing, between 73 minutes and about 3.5 hours) after about 20 token requests in about 5 minutes, and every provider process requests its own token, so supplying one token to a whole run avoids that. When set, `client_id`, `key_id` and `private_key` are optional; if they are also set and Apple rejects the token (tokens last one hour), the provider fetches its own token once. See the authentication guide for the `axm-token` command that prints one. Can also be set with the `AXM_ACCESS_TOKEN` environment variable.",
			},
			"max_requests_per_second": schema.Float64Attribute{
				Optional:            true,
				MarkdownDescription: "Maximum number of API requests per second the provider sends, shared across all of Terraform's parallel operations. Defaults to 10. Apple does not document its limits. Rate limited responses (HTTP 429) are retried with backoff, as are transient server errors on requests that are safe to repeat. Can also be set with the `AXM_MAX_REQUESTS_PER_SECOND` environment variable.",
			},
		},
	}
}

func (p *AxmProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data AxmProviderModel

	diags := req.Config.Get(ctx, &data)
	resp.Diagnostics.Append(diags...)

	if resp.Diagnostics.HasError() {
		return
	}

	teamID := data.TeamID.ValueString()
	if teamID == "" {
		teamID = getenv(envTeamID)
	}
	clientID := data.ClientID.ValueString()
	if clientID == "" {
		clientID = getenv(envClientID)
	}
	keyID := data.KeyID.ValueString()
	if keyID == "" {
		keyID = getenv(envKeyID)
	}
	privateKey := data.PrivateKey.ValueString()
	if privateKey == "" {
		privateKey = getenv(envPrivateKey)
	}
	scope := data.Scope.ValueString()
	if scope == "" {
		scope = getenv(envScope)
	}
	if scope == "" {
		scope = "business.api"
	}
	// A token pasted or piped from a file often ends in a newline, which is not valid in an Authorization header.
	accessToken := strings.TrimSpace(data.AccessToken.ValueString())
	if accessToken == "" {
		accessToken = strings.TrimSpace(getenv(envAccessToken))
	}

	var missing []string
	for _, c := range []struct{ name, value string }{{"client_id", clientID}, {"key_id", keyID}, {"private_key", privateKey}} {
		if c.value == "" {
			missing = append(missing, c.name)
		}
	}
	if accessToken == "" && len(missing) > 0 {
		resp.Diagnostics.AddError(
			"Missing Credentials",
			fmt.Sprintf("Set either access_token (or the AXM_ACCESS_TOKEN environment variable), or all of client_id, key_id and private_key (or the AXM_CLIENT_ID, AXM_KEY_ID and AXM_PRIVATE_KEY environment variables). Missing: %s.", strings.Join(missing, ", ")),
		)
	}
	if accessToken != "" && len(missing) > 0 && len(missing) < 3 {
		resp.Diagnostics.AddWarning(
			"Incomplete Key Credentials",
			fmt.Sprintf("access_token is set, but the key credentials are incomplete (missing: %s), so the provider cannot fetch its own token if Apple rejects the supplied one.", strings.Join(missing, ", ")),
		)
	}

	requestsPerSecond, err := resolveRequestsPerSecond(data.MaxRequestsPerSecond)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("max_requests_per_second"), "Invalid Max Requests Per Second", err.Error())
	}

	if resp.Diagnostics.HasError() {
		return
	}

	var baseURL string
	switch scope {
	case "business.api":
		baseURL = "https://api-business.apple.com"
	case "school.api":
		baseURL = "https://api-school.apple.com"
	default:
		resp.Diagnostics.AddError(
			"Invalid Scope",
			fmt.Sprintf("Scope must be either 'business.api' or 'school.api', got: %s", scope),
		)
		return
	}

	if teamID == "" {
		teamID = clientID
	}

	if v := getenv(envAPIBaseURL); v != "" {
		baseURL = v
	}

	clientObj, err := client.New(client.ClientOptions{
		BaseURL:     baseURL,
		TokenURL:    getenv(envTokenURL),
		AccessToken: accessToken,
		TeamID:      teamID,
		ClientID:    clientID,
		KeyID:       keyID,
		Scope:       scope,
		PrivateKey:  privateKey,

		RequestsPerSecond: requestsPerSecond,
	})
	if err != nil {
		resp.Diagnostics.AddError("AXM Client Init Failed", err.Error())
		return
	}

	clientObj.SetLogger(NewTerraformLogger())

	resp.Diagnostics.AddWarning(
		"Provider migration notice",
		"This is the final release of the neilmartin83/axm provider. "+
			"The provider is moving to the macadmins GitHub organisation and "+
			"future releases will be published as macadmins/axm.\n\n"+
			"To migrate to the new provider once available:\n"+
			"  1. Update required_providers to source = \"macadmins/axm\"\n"+
			"  2. Run: terraform state replace-provider neilmartin83/axm macadmins/axm\n"+
			"  3. Run: terraform init -upgrade\n\n"+
			"See https://github.com/macadmins/terraform-provider-axm for details.",
	)

	p.client = clientObj
	resp.DataSourceData = clientObj
	resp.ResourceData = clientObj
	resp.ListResourceData = clientObj
	resp.ActionData = clientObj
}

func (p *AxmProvider) Resources(ctx context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		blueprint.NewBlueprintResource,
		configuration.NewConfigurationResource,
		mdm_server.NewMdmServerResource,
		org_device_assigned_server.NewOrgDeviceAssignedServerResource,
		webhook.NewWebhookResource,
	}
}

func (p *AxmProvider) DataSources(ctx context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		mdm_device.NewMdmDeviceDataSource,
		mdm_devices.NewMdmDevicesDataSource,
		app.NewAppDataSource,
		apps.NewAppsDataSource,
		audit_events.NewAuditEventsDataSource,
		blueprint.NewBlueprintDataSource,
		blueprints.NewBlueprintsDataSource,
		configuration.NewConfigurationDataSource,
		configurations.NewConfigurationsDataSource,
		org_device.NewOrgDeviceDataSource,
		org_devices.NewOrgDevicesDataSource,
		organizational_unit.NewOrganizationalUnitDataSource,
		organizational_units.NewOrganizationalUnitsDataSource,
		mdm_server.NewMdmServerDataSource,
		mdm_servers.NewMdmServersDataSource,
		mdm_server_devices.NewMdmServerDevicesDataSource,
		mdm_command_execution.NewMdmCommandExecutionDataSource,
		org_device_activity.NewOrgDeviceActivityDataSource,
		org_device_assigned_server.NewOrgDeviceAssignedServerDataSource,
		org_device_activation_lock_status.NewOrgDeviceActivationLockStatusDataSource,
		org_device_applecare_coverage.NewOrgDeviceAppleCareCoverageDataSource,
		packageinfo.NewPackageDataSource,
		packages.NewPackagesDataSource,
		user.NewUserDataSource,
		user_group.NewUserGroupDataSource,
		user_groups.NewUserGroupsDataSource,
		users.NewUsersDataSource,
		webhook.NewWebhookDataSource,
		webhooks.NewWebhooksDataSource,
		webhook_deliveries.NewWebhookDeliveriesDataSource,
	}
}

func (p *AxmProvider) ListResources(ctx context.Context) []func() list.ListResource {
	return []func() list.ListResource{
		blueprint.NewBlueprintListResource,
		configuration.NewConfigurationListResource,
		mdm_server.NewMdmServerListResource,
		webhook.NewWebhookListResource,
	}
}

func (p *AxmProvider) Actions(ctx context.Context) []func() action.Action {
	return []func() action.Action{
		mdmcommandexecutionaction.NewMdmCommandExecutionAction,
		org_device_release.NewOrgDeviceReleaseAction,
		webhook_ping.NewWebhookPingAction,
		webhook_redelivery.NewWebhookRedeliveryAction,
	}
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &AxmProvider{
			version: version,
		}
	}
}

// resolveRequestsPerSecond returns max_requests_per_second from the configuration, else from AXM_MAX_REQUESTS_PER_SECOND, else the default of 10. The value must be a positive, finite number.
func resolveRequestsPerSecond(configured types.Float64) (float64, error) {
	if !configured.IsNull() && !configured.IsUnknown() {
		v := configured.ValueFloat64()
		if !(v > 0) || math.IsInf(v, 0) {
			return 0, fmt.Errorf("max_requests_per_second must be a positive number, got %v", v)
		}
		return v, nil
	}
	if s := getenv(envMaxRequestsPerSecond); s != "" {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || !(v > 0) || math.IsInf(v, 0) {
			return 0, fmt.Errorf("%s must be a positive number, got %q", envMaxRequestsPerSecond, s)
		}
		return v, nil
	}
	return defaultMaxRequestsPerSecond, nil
}

// getenv is a helper to get an environment variable, returns empty string if not set.
func getenv(key string) string {
	v, _ := os.LookupEnv(key)
	return v
}
