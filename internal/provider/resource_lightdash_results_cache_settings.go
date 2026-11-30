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
	"errors"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/services"
)

var (
	_ resource.Resource                = &resultsCacheSettingsResource{}
	_ resource.ResourceWithConfigure   = &resultsCacheSettingsResource{}
	_ resource.ResourceWithImportState = &resultsCacheSettingsResource{}
)

func NewResultsCacheSettingsResource() resource.Resource {
	return &resultsCacheSettingsResource{}
}

type resultsCacheSettingsResource struct {
	client *api.Client
}

type resultsCacheSettingsResourceModel struct {
	ID                        types.String `tfsdk:"id"`
	ProjectUUID               types.String `tfsdk:"project_uuid"`
	CacheEnabled              types.Bool   `tfsdk:"cache_enabled"`
	CacheTTLSeconds           types.Int64  `tfsdk:"cache_ttl_seconds"`
	InstanceDefaultTTLSeconds types.Int64  `tfsdk:"instance_default_ttl_seconds"`
	CacheEnabledSetByInstance types.Bool   `tfsdk:"cache_enabled_set_by_instance"`
}

func (r *resultsCacheSettingsResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_results_cache_settings"
}

func (r *resultsCacheSettingsResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	markdownDescription, err := readMarkdownDescription(ctx, "internal/provider/docs/resources/resource_lightdash_results_cache_settings.md")
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read markdown description",
			fmt.Sprintf("Unable to read schema markdown description file: %s", err.Error()),
		)
		return
	}
	resp.Schema = schema.Schema{
		MarkdownDescription: markdownDescription,
		Description:         "Manages the results cache settings for a Lightdash project.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The resource identifier. It is the project UUID.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of the Lightdash project.",
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"cache_enabled": schema.BoolAttribute{
				MarkdownDescription: "Whether query results are cached for this project. When `cache_enabled_set_by_instance` is true, the instance-wide setting wins and this value does not change it.",
				Required:            true,
			},
			"cache_ttl_seconds": schema.Int64Attribute{
				MarkdownDescription: "How long cached query results are kept, in seconds. Leave this unset to use the instance default. The API accepts 60 to 2592000 seconds (30 days).",
				Optional:            true,
				Validators: []validator.Int64{
					ValidateResultsCacheTTL{},
				},
			},
			"instance_default_ttl_seconds": schema.Int64Attribute{
				MarkdownDescription: "The instance-wide default cache duration, in seconds. This applies when `cache_ttl_seconds` is unset.",
				Computed:            true,
			},
			"cache_enabled_set_by_instance": schema.BoolAttribute{
				MarkdownDescription: "True when an instance-wide setting controls whether caching is on for every project.",
				Computed:            true,
			},
		},
	}
}

func (r *resultsCacheSettingsResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*api.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *api.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	r.client = client
}

func (r *resultsCacheSettingsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan resultsCacheSettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.applyResultsCache(ctx, &plan, &resp.Diagnostics); err != nil {
		resp.Diagnostics.AddError("Error creating results cache settings", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *resultsCacheSettingsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state resultsCacheSettingsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectUUID := state.ProjectUUID.ValueString()
	settings, err := r.service(projectUUID).GetResultsCacheSettings(ctx)
	if err != nil {
		if errors.Is(err, api.ErrNotFound) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError(
			"Error reading results cache settings",
			"Could not read results cache settings for project "+projectUUID+": "+err.Error(),
		)
		return
	}
	applyResultsCacheSettings(&state, settings)
	warnIfCacheEnabledSetByInstance(&resp.Diagnostics, settings)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *resultsCacheSettingsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan resultsCacheSettingsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.applyResultsCache(ctx, &plan, &resp.Diagnostics); err != nil {
		resp.Diagnostics.AddError("Error updating results cache settings", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *resultsCacheSettingsResource) applyResultsCache(ctx context.Context, plan *resultsCacheSettingsResourceModel, diagnostics *diag.Diagnostics) error {
	service := r.service(plan.ProjectUUID.ValueString())
	current, err := service.GetResultsCacheSettings(ctx)
	if err != nil {
		return err
	}
	// The API returns 403 and skips the TTL when cacheEnabled disagrees with an instance-wide setting.
	settings, err := service.UpdateResultsCacheSettings(ctx, resultsCacheSettingsUpdate(
		plan.CacheEnabled.ValueBool(),
		int64PointerFromValue(plan.CacheTTLSeconds),
		current.CacheEnabledSetByInstance,
	))
	if err != nil {
		return err
	}
	applyResultsCacheSettings(plan, settings)
	warnIfCacheEnabledSetByInstance(diagnostics, settings)
	return nil
}

func (r *resultsCacheSettingsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state resultsCacheSettingsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// A null TTL selects the instance default. cache_enabled is left as it is,
	// because the API keeps omitted fields and there is no separate "unset" for it.
	_, err := r.service(state.ProjectUUID.ValueString()).UpdateResultsCacheSettings(ctx, models.ResultsCacheSettingsUpdate{})
	if err != nil && !errors.Is(err, api.ErrNotFound) {
		resp.Diagnostics.AddError(
			"Error deleting results cache settings",
			fmt.Sprintf("Could not reset the results cache TTL for project %s, unexpected error: %s", state.ProjectUUID.ValueString(), err.Error()),
		)
	}
}

func (r *resultsCacheSettingsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	projectUUID := strings.TrimSpace(req.ID)
	if projectUUID == "" {
		resp.Diagnostics.AddError(
			"Error importing results cache settings",
			"The import ID is the project UUID.",
		)
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), projectUUID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_uuid"), projectUUID)...)
}

func (r *resultsCacheSettingsResource) service(projectUUID string) *services.ResultsCacheSettingsService {
	return services.NewResultsCacheSettingsService(r.client, projectUUID)
}

func resultsCacheSettingsUpdate(enabled bool, ttl *int64, setByInstance bool) models.ResultsCacheSettingsUpdate {
	update := models.ResultsCacheSettingsUpdate{CacheTtlSeconds: ttl}
	if !setByInstance {
		value := enabled
		update.CacheEnabled = &value
	}
	return update
}

func applyResultsCacheSettings(state *resultsCacheSettingsResourceModel, settings *models.ResultsCacheSettings) {
	configuredEnabled := state.CacheEnabled
	state.ID = types.StringValue(settings.ProjectUUID)
	state.ProjectUUID = types.StringValue(settings.ProjectUUID)
	// Keep the configured flag when the instance forces caching. Copying the forced value back would plan a change on every refresh.
	if settings.CacheEnabledSetByInstance && !configuredEnabled.IsNull() && !configuredEnabled.IsUnknown() {
		state.CacheEnabled = configuredEnabled
	} else {
		state.CacheEnabled = types.BoolValue(settings.CacheEnabled)
	}
	if settings.CacheTtlSeconds == nil {
		state.CacheTTLSeconds = types.Int64Null()
	} else {
		state.CacheTTLSeconds = types.Int64Value(*settings.CacheTtlSeconds)
	}
	state.InstanceDefaultTTLSeconds = types.Int64Value(settings.InstanceDefaultTtlSeconds)
	state.CacheEnabledSetByInstance = types.BoolValue(settings.CacheEnabledSetByInstance)
}

func warnIfCacheEnabledSetByInstance(diagnostics *diag.Diagnostics, settings *models.ResultsCacheSettings) {
	if !settings.CacheEnabledSetByInstance {
		return
	}
	diagnostics.AddWarning(
		"Results cache is set by the instance",
		"cache_enabled_set_by_instance is true, so an instance-wide setting controls whether caching is on. cache_enabled in this resource does not change that.",
	)
}

func int64PointerFromValue(value types.Int64) *int64 {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	seconds := value.ValueInt64()
	return &seconds
}
