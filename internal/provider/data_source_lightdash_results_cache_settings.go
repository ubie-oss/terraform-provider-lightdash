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

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/services"
)

var (
	_ datasource.DataSource              = &resultsCacheSettingsDataSource{}
	_ datasource.DataSourceWithConfigure = &resultsCacheSettingsDataSource{}
)

func NewResultsCacheSettingsDataSource() datasource.DataSource {
	return &resultsCacheSettingsDataSource{}
}

type resultsCacheSettingsDataSource struct {
	client *api.Client
}

type resultsCacheSettingsDataSourceModel struct {
	ID                        types.String `tfsdk:"id"`
	ProjectUUID               types.String `tfsdk:"project_uuid"`
	CacheEnabled              types.Bool   `tfsdk:"cache_enabled"`
	CacheTTLSeconds           types.Int64  `tfsdk:"cache_ttl_seconds"`
	InstanceDefaultTTLSeconds types.Int64  `tfsdk:"instance_default_ttl_seconds"`
	CacheEnabledSetByInstance types.Bool   `tfsdk:"cache_enabled_set_by_instance"`
}

func (d *resultsCacheSettingsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_results_cache_settings"
}

func (d *resultsCacheSettingsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	markdownDescription, err := readMarkdownDescription(ctx, "internal/provider/docs/data_sources/data_source_lightdash_results_cache_settings.md")
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read markdown description",
			fmt.Sprintf("Unable to read schema markdown description file: %s", err.Error()),
		)
		return
	}

	resp.Schema = schema.Schema{
		MarkdownDescription: markdownDescription,
		Description:         "Reads the results cache settings for a Lightdash project.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The data source identifier. It is the project UUID.",
			},
			"project_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the Lightdash project.",
				Required:            true,
			},
			"cache_enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether query results are cached for this project. This is the value the API returns. When `cache_enabled_set_by_instance` is true, an instance-wide setting controls this flag.",
				Computed:            true,
			},
			"cache_ttl_seconds": schema.Int64Attribute{
				MarkdownDescription: "How long cached query results are kept, in seconds. Null when the project uses the instance default.",
				Computed:            true,
			},
			"instance_default_ttl_seconds": schema.Int64Attribute{
				MarkdownDescription: "The instance-wide default cache duration, in seconds. This applies when `cache_ttl_seconds` is null.",
				Computed:            true,
			},
			"cache_enabled_set_by_instance": schema.BoolAttribute{
				MarkdownDescription: "True when an instance-wide setting controls whether caching is on for every project.",
				Computed:            true,
			},
		},
	}
}

func (d *resultsCacheSettingsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	client, ok := req.ProviderData.(*api.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *api.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	d.client = client
}

func (d *resultsCacheSettingsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var state resultsCacheSettingsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectUUID := state.ProjectUUID.ValueString()
	settings, err := services.NewResultsCacheSettingsService(d.client, projectUUID).GetResultsCacheSettings(ctx)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error reading results cache settings",
			"Could not read results cache settings for project "+projectUUID+": "+err.Error(),
		)
		return
	}

	applyResultsCacheSettingsDataSource(&state, settings)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func applyResultsCacheSettingsDataSource(state *resultsCacheSettingsDataSourceModel, settings *models.ResultsCacheSettings) {
	state.ID = types.StringValue(settings.ProjectUUID)
	state.ProjectUUID = types.StringValue(settings.ProjectUUID)
	state.CacheEnabled = types.BoolValue(settings.CacheEnabled)
	if settings.CacheTtlSeconds == nil {
		state.CacheTTLSeconds = types.Int64Null()
	} else {
		state.CacheTTLSeconds = types.Int64Value(*settings.CacheTtlSeconds)
	}
	state.InstanceDefaultTTLSeconds = types.Int64Value(settings.InstanceDefaultTtlSeconds)
	state.CacheEnabledSetByInstance = types.BoolValue(settings.CacheEnabledSetByInstance)
}
