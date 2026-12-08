// Copyright 2023 Ubie, inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package provider

import (
	"context"
	"fmt"
	"strings"

	apiv1 "github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api/v1"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
)

// Ensure LightdashProvider satisfies various provider interfaces.
var (
	_ provider.Provider                   = &lightdashProvider{}
	_ provider.ProviderWithValidateConfig = &lightdashProvider{}
)

// lightdashProvider defines the provider implementation.
type lightdashProvider struct {
	// version is set to the provider version on release, "dev" when the
	// provider is built and ran locally, and "test" when running acceptance
	// testing.
	version string
}

// lightdashProviderModel describes the provider data model.
type lightdashProviderModel struct {
	HostURL               types.String `tfsdk:"host"`
	Token                 types.String `tfsdk:"token"`
	ServiceAccountToken   types.String `tfsdk:"service_account_token"`
	MaxConcurrentRequests types.Int64  `tfsdk:"max_concurrent_requests"`
}

// isCredentialSet reports whether a credential attribute holds a non-blank value.
func isCredentialSet(value types.String) bool {
	return !value.IsNull() && strings.TrimSpace(value.ValueString()) != ""
}

// validateAuthSettings adds an error unless exactly one of token or service_account_token is set.
// Unknown values are skipped here; Configure runs the same check once they are known.
func validateAuthSettings(config lightdashProviderModel, diags *diag.Diagnostics) {
	if config.Token.IsUnknown() || config.ServiceAccountToken.IsUnknown() {
		return
	}
	if isCredentialSet(config.Token) == isCredentialSet(config.ServiceAccountToken) {
		diags.AddError(
			"Invalid Lightdash Authentication Configuration",
			"Set exactly one of `token` (personal access token) or `service_account_token` (service account token).",
		)
	}
}

// newAPIClient builds the Lightdash API client for whichever credential is configured.
func newAPIClient(config lightdashProviderModel, host string, maxConcurrentRequests *int64) (*api.Client, error) {
	if isCredentialSet(config.ServiceAccountToken) {
		return api.NewServiceAccountClient(&host, config.ServiceAccountToken.ValueString(), maxConcurrentRequests)
	}
	token := config.Token.ValueString()
	return api.NewClient(&host, &token, maxConcurrentRequests)
}

// credentialAttributePath returns the attribute that holds the credential in use.
func credentialAttributePath(config lightdashProviderModel) path.Path {
	if isCredentialSet(config.ServiceAccountToken) {
		return path.Root("service_account_token")
	}
	return path.Root("token")
}

func (p *lightdashProvider) Metadata(ctx context.Context, req provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "lightdash"
	resp.Version = p.version
}

func (p *lightdashProvider) Schema(ctx context.Context, req provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A Terraform provider for Lightdash",
		Attributes: map[string]schema.Attribute{
			"host": schema.StringAttribute{
				MarkdownDescription: "Lightdash Host",
				Required:            true,
			},
			"token": schema.StringAttribute{
				MarkdownDescription: "Personal access token for Lightdash. Set exactly one of `token` or `service_account_token`.",
				Optional:            true,
				Sensitive:           true,
			},
			"service_account_token": schema.StringAttribute{
				MarkdownDescription: "Service account token for Lightdash. Set exactly one of `token` or `service_account_token`.",
				Optional:            true,
				Sensitive:           true,
			},
			"max_concurrent_requests": schema.Int64Attribute{
				MarkdownDescription: "Maximum number of concurrent requests to the Lightdash API. Defaults to 10.",
				Optional:            true,
			},
		},
	}
}

func (p *lightdashProvider) ValidateConfig(ctx context.Context, req provider.ValidateConfigRequest, resp *provider.ValidateConfigResponse) {
	var config lightdashProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	validateAuthSettings(config, &resp.Diagnostics)
}

func (p *lightdashProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	// Retrieve provider data from configuration
	var config lightdashProviderModel
	diags := req.Config.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Validate configuration
	if config.HostURL.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("host"),
			"Unknown Lightdash API Host",
			"Please set the `host` attribute to the Lightdash API Host.",
		)
		return
	}
	if config.Token.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("token"),
			"Unknown Lightdash API Token",
			"Please set the `token` attribute to the Lightdash API Token.",
		)
		return
	}
	if config.ServiceAccountToken.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("service_account_token"),
			"Unknown Lightdash Service Account Token",
			"Please set the `service_account_token` attribute to the Lightdash service account token.",
		)
		return
	}
	validateAuthSettings(config, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// Configuration values are now available.
	// if data.Endpoint.IsNull() { /* ... */ }
	host := config.HostURL.ValueString()
	var maxConcurrentRequests *int64
	if !config.MaxConcurrentRequests.IsNull() && !config.MaxConcurrentRequests.IsUnknown() {
		val := config.MaxConcurrentRequests.ValueInt64()
		maxConcurrentRequests = &val
	}
	client, err := newAPIClient(config, host, maxConcurrentRequests)
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("host"),
			"Invalid Lightdash API Host",
			fmt.Sprintf("Could not create the Lightdash API client: %s", err),
		)
		return
	}

	// Check if the credentials are valid as long as the test mode is not disabled
	if !isIntegrationTestMode() {
		if _, err = apiv1.GetMyOrganizationV1(client); err != nil {
			resp.Diagnostics.AddAttributeError(
				credentialAttributePath(config),
				"Invalid Lightdash API Credentials",
				fmt.Sprintf("Could not verify the configured credentials with Lightdash: %s", err),
			)
			return
		}
	}

	resp.DataSourceData = client
	resp.ResourceData = client
}

func (p *lightdashProvider) Resources(ctx context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewOrganizationRoleMemberResource,
		NewProjectRoleMemberResource,
		NewSpaceResource,
		NewGroupResource,
		NewProjectRoleGroupResource,
		NewProjectSchedulerSettingsResource,
		NewProjectUpstreamResource,
		NewProjectAgentResource,
		NewProjectAgentEvaluationsResource,
		NewOAuthApplicationResource,
		NewProjectResource,
		NewUserAttributeResource,
	}
}

func (p *lightdashProvider) DataSources(ctx context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewAuthenticatedUserDataSource,
		NewGroupDataSource,
		NewGroupMembersDataSource,
		NewOrganizationDataSource,
		NewOrganizationGroupsDataSource,
		NewOrganizationMemberDataSource,
		NewOrganizationMembersDataSource,
		NewOrganizationMembersByEmailsDataSource,
		NewProjectDataSource,
		NewProjectAgentDataSource,
		NewProjectsDataSource,
		NewProjectMembersDataSource,
		NewProjectGroupAccessesDataSource,
		NewProjectSchedulerSettingsDataSource,
		NewProjectUpstreamDataSource,
		NewSpacesDataSource,
		NewSpaceDataSource,
		NewOrganizationAgentsDataSource,
		NewOAuthApplicationDataSource,
		NewOAuthApplicationsDataSource,
		NewUserAttributeDataSource,
	}
}

func (p *lightdashProvider) Functions(ctx context.Context) []func() function.Function {
	return []func() function.Function{
		NewNormalizeProjectMembersFunction,
	}
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &lightdashProvider{
			version: version,
		}
	}
}
