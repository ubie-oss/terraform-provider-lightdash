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

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/services"
)

const bigqueryServiceAccountKeyAttr = "service_account_key"

var (
	_ resource.Resource                   = &bigqueryConnectionResource{}
	_ resource.ResourceWithConfigure      = &bigqueryConnectionResource{}
	_ resource.ResourceWithImportState    = &bigqueryConnectionResource{}
	_ resource.ResourceWithModifyPlan     = &bigqueryConnectionResource{}
	_ resource.ResourceWithUpgradeState   = &bigqueryConnectionResource{}
	_ resource.ResourceWithValidateConfig = &bigqueryConnectionResource{}
)

func NewProjectBigqueryConnectionResource() resource.Resource {
	return &bigqueryConnectionResource{}
}

type bigqueryConnectionResource struct {
	service *services.ProjectBigqueryConnectionService
}

type bigqueryConnectionSettingsModel struct {
	GCPProject             types.String `tfsdk:"gcp_project"`
	Dataset                types.String `tfsdk:"dataset"`
	Location               types.String `tfsdk:"location"`
	RequireUserCredentials types.Bool   `tfsdk:"require_user_credentials"`
	AllowUserCredentials   types.Bool   `tfsdk:"allow_user_credentials"`
	TimeoutSeconds         types.Int64  `tfsdk:"timeout_seconds"`
	Priority               types.String `tfsdk:"priority"`
	MaximumBytesBilled     types.Int64  `tfsdk:"maximum_bytes_billed"`
}

type bigqueryConnectionResourceModel struct {
	bigqueryConnectionSettingsModel
	ID                  types.String `tfsdk:"id"`
	ProjectUUID         types.String `tfsdk:"project_uuid"`
	ServiceAccountKey   types.String `tfsdk:"service_account_key"`
	ServiceAccountKeyID types.String `tfsdk:"service_account_key_id"`
	ClientEmail         types.String `tfsdk:"client_email"`
	DeletionProtection  types.Bool   `tfsdk:"deletion_protection"`
	Authoritative       types.Bool   `tfsdk:"authoritative"`
}

func (r *bigqueryConnectionResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_bigquery_connection"
}

func (r *bigqueryConnectionResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	markdownDescription, err := readMarkdownDescription(ctx, "internal/provider/docs/resources/resource_lightdash_project_bigquery_connection.md")
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read markdown description",
			fmt.Sprintf("Unable to read schema markdown description file: %s", err.Error()),
		)
		return
	}

	resp.Schema = schema.Schema{
		Version:             1,
		MarkdownDescription: markdownDescription,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The project UUID.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"project_uuid": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The UUID of the Lightdash project that owns the connection. Changing it replaces the resource.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
				Validators: []validator.String{
					ValidateNonEmptyString{},
				},
			},
			"gcp_project": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The Google Cloud project ID that BigQuery queries run in.",
				Validators: []validator.String{
					ValidateNonEmptyString{},
				},
			},
			"dataset": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The BigQuery dataset that Lightdash uses. When omitted, a new connection stores an empty dataset, and an update keeps the stored dataset.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"location": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The BigQuery location, for example `US` or `asia-northeast1`. When omitted, Lightdash keeps the current value.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"require_user_credentials": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Whether every user must supply their own credentials. When omitted, a new connection stores `false`, and an update keeps the stored value. The provider sets this to `false` on destroy.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"allow_user_credentials": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Whether users may supply their own credentials. When omitted, a new connection stores `false`, and an update keeps the stored value. The provider sets this to `false` on destroy.",
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			bigqueryServiceAccountKeyAttr: schema.StringAttribute{
				Required:            true,
				Sensitive:           true,
				WriteOnly:           true,
				MarkdownDescription: "The Google service account key JSON. It is write-only: Terraform never stores it in state or plans. Pass it from a secret store, for example `google_secret_manager_secret_version` ephemeral resource. Requires Terraform 1.11 or later.",
			},
			"service_account_key_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The `private_key_id` of the service account key. The key is sent to Lightdash only when this value changes.",
			},
			"client_email": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The `client_email` of the service account key.",
			},
			"timeout_seconds": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The query timeout in seconds. When omitted, Lightdash keeps the current value.",
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"priority": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The BigQuery query priority: `interactive` or `batch`. When omitted, Lightdash keeps the current value.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					ValidateStringOneOf{Values: []string{"interactive", "batch"}},
				},
			},
			"maximum_bytes_billed": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "The maximum number of bytes a query may bill. When omitted, Lightdash keeps the current value.",
				PlanModifiers: []planmodifier.Int64{
					int64planmodifier.UseStateForUnknown(),
				},
			},
			"deletion_protection": schema.BoolAttribute{
				Required:            true,
				MarkdownDescription: "When set to `true`, Terraform refuses to remove the connection from state. Imported connections default to `true`. Destroy never deletes the connection in Lightdash.",
			},
			"authoritative": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "When set to `true`, Terraform is the only source of truth for the connection. Every optional setting must be set, so a change made in the Lightdash UI shows as drift and apply overwrites it. A connection switched to SSO, ADC, or workload identity authentication in Lightdash is switched back to the service account key on the next apply, instead of failing refresh. Defaults to `false`.",
			},
		},
	}
}

func (r *bigqueryConnectionResource) UpgradeState(context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: {StateUpgrader: upgradeBigqueryConnectionStateV0},
	}
}

// IgnoreUndefinedAttributes drops service_account_key_wo. Version 0 state may contain it as null.
func upgradeBigqueryConnectionStateV0(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
	if req.RawState == nil || len(req.RawState.JSON) == 0 {
		resp.Diagnostics.AddError(
			"Unable to upgrade BigQuery connection state",
			"The saved state has no JSON data.",
		)
		return
	}

	value, err := req.RawState.UnmarshalWithOpts(
		resp.State.Schema.Type().TerraformType(ctx),
		tfprotov6.UnmarshalOpts{ValueFromJSONOpts: tftypes.ValueFromJSONOpts{IgnoreUndefinedAttributes: true}},
	)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to upgrade BigQuery connection state",
			fmt.Sprintf("The saved state does not match the current schema: %s", err.Error()),
		)
		return
	}
	resp.State.Raw = value
}

func (r *bigqueryConnectionResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
	r.service = services.NewProjectBigqueryConnectionService(client)
}

// The write-only key is never planned or stored, so only its key ID and client email are.
func (r *bigqueryConnectionResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}

	var rawKey types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(bigqueryServiceAccountKeyAttr), &rawKey)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if rawKey.IsUnknown() {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("service_account_key_id"), types.StringUnknown())...)
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("client_email"), types.StringUnknown())...)
		return
	}

	key, diags := serviceAccountKeyFromConfig(ctx, req.Config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("service_account_key_id"), key.KeyID)...)
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("client_email"), key.ClientEmail)...)
}

func (r *bigqueryConnectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan bigqueryConnectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	key, diags := serviceAccountKeyFromConfig(ctx, req.Config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(checkKeyMatchesPlan(&plan, key)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Create refuses every connection that does not use a key, so it reads one even when authoritative is false.
	existing, err := r.service.GetIfExists(plan.ProjectUUID.ValueString(), true)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creating BigQuery connection",
			fmt.Sprintf("Could not read the current warehouse connection of project %s: %s", plan.ProjectUUID.ValueString(), err.Error()),
		)
		return
	}
	if existing != nil && !existing.UsesKeyAuthentication() {
		resp.Diagnostics.AddError(
			"BigQuery connection already exists",
			fmt.Sprintf("Project %s already has a warehouse connection that uses %q authentication, and import accepts only a connection that uses a service account key. Switch the connection to a service account key in Lightdash, and then run `terraform import` for lightdash_project_bigquery_connection with this project UUID.", plan.ProjectUUID.ValueString(), existing.AuthenticationType),
		)
		return
	}
	if existing != nil && !r.service.WasResetInThisRun(plan.ProjectUUID.ValueString()) {
		resp.Diagnostics.AddError(
			"BigQuery connection already exists",
			fmt.Sprintf("Project %s already has a warehouse connection. Run `terraform import` for lightdash_project_bigquery_connection with this project UUID instead of creating it.", plan.ProjectUUID.ValueString()),
		)
		return
	}

	recovery := saveRecovery{
		save:     "If the connection test failed, nothing was saved and apply can be retried. If saving failed, the next apply tells you to import when a connection already exists.",
		readBack: "The connection was saved. Import lightdash_project_bigquery_connection with this project UUID. Another apply will refuse it because the connection already exists.",
	}
	if existing != nil {
		recovery.save = "The delete step of this replacement saved a placeholder key, so BigQuery queries in the project may fail. Import lightdash_project_bigquery_connection with this project UUID, and then apply."
	}
	saved, diags := r.save(plan.ProjectUUID.ValueString(), existing, plan.overrides(), key, recovery)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	plan.record(saved, key)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *bigqueryConnectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state bigqueryConnectionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if state.Authoritative.IsNull() {
		state.Authoritative = types.BoolValue(false)
	}

	connection, err := r.service.GetIfExists(state.ProjectUUID.ValueString(), state.Authoritative.ValueBool())
	if errors.Is(err, api.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Error reading BigQuery connection",
			fmt.Sprintf("Could not read the warehouse connection of project %s: %s%s", state.ProjectUUID.ValueString(), err.Error(), nonKeyRecovery(err)),
		)
		return
	}

	if connection != nil {
		state.applyConnection(connection)
	}
	if connection == nil || !connection.UsesKeyAuthentication() {
		state.forgetKeySoNextPlanUploadsIt()
	}
	state.ID = state.ProjectUUID
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *bigqueryConnectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state bigqueryConnectionResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	key, diags := serviceAccountKeyFromConfig(ctx, req.Config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(checkKeyMatchesPlan(&plan, key)...)
	if resp.Diagnostics.HasError() {
		return
	}

	current, err := r.service.GetIfExists(plan.ProjectUUID.ValueString(), plan.Authoritative.ValueBool())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error saving BigQuery connection",
			fmt.Sprintf("Could not read the current warehouse connection of project %s: %s%s", plan.ProjectUUID.ValueString(), err.Error(), nonKeyRecovery(err)),
		)
		return
	}

	var upload *models.ServiceAccountKey
	if current == nil || !current.UsesKeyAuthentication() || key.KeyID != state.ServiceAccountKeyID.ValueString() {
		upload = key
	}

	saved := current
	if overrides := plan.overrides(); upload != nil || !current.MatchesOverrides(overrides) {
		saved, diags = r.save(plan.ProjectUUID.ValueString(), current, overrides, upload, saveRecovery{
			save:     "If the failure came after the connection test, Lightdash may have saved part of the change. The next plan shows any difference.",
			readBack: "The next plan shows any difference.",
		})
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	plan.record(saved, key)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Lightdash has no endpoint that deletes a warehouse connection, so the managed settings are reset
// and the saved key is replaced with a placeholder.
func (r *bigqueryConnectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state bigqueryConnectionResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if state.DeletionProtection.ValueBool() {
		resp.Diagnostics.AddError(
			"Deletion Protection Enabled",
			fmt.Sprintf("Cannot remove the BigQuery connection of project %s because deletion_protection is set to true. Set deletion_protection to false and apply before destroying.", state.ProjectUUID.ValueString()),
		)
		return
	}

	err := r.service.ResetWithoutTest(state.ProjectUUID.ValueString(), state.Authoritative.ValueBool())
	if errors.Is(err, api.ErrNotFound) {
		return
	}
	if errors.Is(err, services.ErrNoConnectionToReset) {
		resp.Diagnostics.AddWarning(
			"No BigQuery connection to reset",
			fmt.Sprintf("Project %s has no warehouse connection, so there was nothing to reset.", state.ProjectUUID.ValueString()),
		)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Error resetting BigQuery connection",
			fmt.Sprintf("Could not reset the warehouse connection of project %s: %s", state.ProjectUUID.ValueString(), err.Error()),
		)
		return
	}

	resp.Diagnostics.AddWarning(
		"Lightdash warehouse connection was reset, not deleted",
		fmt.Sprintf("Terraform removed the BigQuery connection of project %s from state. Lightdash has no endpoint to delete a warehouse connection, so its user credential settings were turned off, its cost limits were kept, and the saved service account key was replaced with a placeholder. BigQuery queries in this project now fail, unless this apply is replacing the resource and the create step succeeds. To restore the connection, run `terraform import` for lightdash_project_bigquery_connection with this project UUID, and then apply.", state.ProjectUUID.ValueString()),
	)
}

func (r *bigqueryConnectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	projectUUID := strings.TrimSpace(req.ID)
	if projectUUID == "" {
		resp.Diagnostics.AddError("Error importing BigQuery connection", "The import ID is empty. Pass the project UUID.")
		return
	}

	connection, err := r.service.GetIfExists(projectUUID, false)
	if err != nil {
		recovery := ""
		var nonKey *services.NonKeyAuthenticationError
		if errors.As(err, &nonKey) {
			recovery = ". Switch the connection to a service account key in Lightdash, and then import again."
		}
		resp.Diagnostics.AddError(
			"Error importing BigQuery connection",
			fmt.Sprintf("Could not read the warehouse connection of project %s: %s%s", projectUUID, err.Error(), recovery),
		)
		return
	}
	if connection == nil {
		resp.Diagnostics.AddError(
			"No BigQuery connection to import",
			fmt.Sprintf("Project %s has no warehouse connection. Create lightdash_project_bigquery_connection for it instead of importing.", projectUUID),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_uuid"), projectUUID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("deletion_protection"), true)...)
}

// Only the settings Lightdash stores as optional need checking here. Unknown values are set later, so they pass.
func (r *bigqueryConnectionResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config bigqueryConnectionResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || !config.Authoritative.ValueBool() {
		return
	}

	settings := []struct {
		name  string
		value attr.Value
	}{
		{"dataset", config.Dataset},
		{"location", config.Location},
		{"require_user_credentials", config.RequireUserCredentials},
		{"allow_user_credentials", config.AllowUserCredentials},
		{"timeout_seconds", config.TimeoutSeconds},
		{"priority", config.Priority},
		{"maximum_bytes_billed", config.MaximumBytesBilled},
	}
	for _, setting := range settings {
		if setting.value.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root(setting.name),
				"Missing setting for an authoritative connection",
				fmt.Sprintf("Set %s, or set authoritative to false. When authoritative is true, every setting must be in the configuration, so that Terraform overwrites changes made in the Lightdash UI.", setting.name),
			)
		}
	}
}

// Refresh reads authoritative from state, so turning it on in the configuration takes effect only after an apply.
func nonKeyRecovery(err error) string {
	var nonKey *services.NonKeyAuthenticationError
	if !errors.As(err, &nonKey) {
		return ""
	}
	return ". To replace this authentication with the service account key, set authoritative to true with every setting it requires, and then run `terraform apply -refresh=false` once. Otherwise, switch the connection back to a key in Lightdash, or remove the resource from state."
}

// Terraform rejects a result that differs from a known planned value, and that error would come after the save.
func checkKeyMatchesPlan(plan *bigqueryConnectionResourceModel, key *models.ServiceAccountKey) diag.Diagnostics {
	var diags diag.Diagnostics
	if (!plan.ServiceAccountKeyID.IsUnknown() && plan.ServiceAccountKeyID.ValueString() != key.KeyID) ||
		(!plan.ClientEmail.IsUnknown() && plan.ClientEmail.ValueString() != key.ClientEmail) {
		diags.AddAttributeError(
			path.Root(bigqueryServiceAccountKeyAttr),
			"Service account key changed after the plan",
			fmt.Sprintf("The plan was made with key ID %q, but the key is now %q. This step saved nothing. Run plan and apply again.", plan.ServiceAccountKeyID.ValueString(), key.KeyID),
		)
	}
	return diags
}

type saveRecovery struct {
	save     string
	readBack string
}

func (r *bigqueryConnectionResource) save(projectUUID string, current *models.BigqueryConnection, overrides models.BigqueryConnectionOverrides, upload *models.ServiceAccountKey, recovery saveRecovery) (*models.BigqueryConnection, diag.Diagnostics) {
	var diags diag.Diagnostics
	if err := r.service.Save(projectUUID, buildBigqueryConnectionForSave(current, overrides, upload)); err != nil {
		diags.AddError(
			"Error saving BigQuery connection",
			fmt.Sprintf("Could not save the warehouse connection of project %s: %s. %s", projectUUID, err.Error(), recovery.save),
		)
		return nil, diags
	}

	saved, err := r.service.GetIfExists(projectUUID, false)
	if err != nil {
		diags.AddError(
			"Error reading BigQuery connection",
			fmt.Sprintf("Saved the warehouse connection of project %s, but could not read it back: %s. The change may be applied. %s", projectUUID, err.Error(), recovery.readBack),
		)
		return nil, diags
	}
	if saved == nil {
		diags.AddError(
			"Error reading BigQuery connection",
			fmt.Sprintf("The warehouse connection of project %s was not found after saving it. The change may be applied. %s", projectUUID, recovery.readBack),
		)
		return nil, diags
	}
	if !saved.MatchesOverrides(overrides) {
		diags.AddError(
			"Saved BigQuery connection does not match",
			fmt.Sprintf("The warehouse connection of project %s does not match the requested settings after saving. The change may be partly applied. %s", projectUUID, recovery.readBack),
		)
		return nil, diags
	}
	return saved, diags
}

func (m *bigqueryConnectionResourceModel) forgetKeySoNextPlanUploadsIt() {
	m.ServiceAccountKeyID = types.StringNull()
	m.ClientEmail = types.StringNull()
}

// A value that was unknown during plan can still be unknown at apply, so none is taken from the plan.
func (m *bigqueryConnectionResourceModel) record(connection *models.BigqueryConnection, key *models.ServiceAccountKey) {
	m.applyConnection(connection)
	m.ID = m.ProjectUUID
	m.ServiceAccountKeyID = types.StringValue(key.KeyID)
	m.ClientEmail = types.StringValue(key.ClientEmail)
}

// Lightdash keeps the saved key when KeyfileContents is nil.
func buildBigqueryConnectionForSave(current *models.BigqueryConnection, overrides models.BigqueryConnectionOverrides, upload *models.ServiceAccountKey) models.BigqueryConnection {
	base := models.BigqueryConnection{}
	if current != nil {
		base = *current
	}
	connection := base.WithOverrides(overrides)
	if upload != nil {
		connection.KeyfileContents = upload.Fields
	}
	return connection
}

func serviceAccountKeyFromConfig(ctx context.Context, config tfsdk.Config) (*models.ServiceAccountKey, diag.Diagnostics) {
	var diags diag.Diagnostics
	var rawKey types.String
	diags.Append(config.GetAttribute(ctx, path.Root(bigqueryServiceAccountKeyAttr), &rawKey)...)
	if diags.HasError() {
		return nil, diags
	}

	key, err := models.ParseServiceAccountKey(rawKey.ValueString())
	if err != nil {
		diags.AddAttributeError(path.Root(bigqueryServiceAccountKeyAttr), "Invalid service account key", err.Error())
		return nil, diags
	}
	return key, diags
}

func (m *bigqueryConnectionSettingsModel) overrides() models.BigqueryConnectionOverrides {
	return models.BigqueryConnectionOverrides{
		Project:                m.GCPProject.ValueString(),
		Dataset:                stringValueOrNil(m.Dataset),
		Location:               stringValueOrNil(m.Location),
		RequireUserCredentials: boolValueOrNil(m.RequireUserCredentials),
		AllowUserCredentials:   boolValueOrNil(m.AllowUserCredentials),
		TimeoutSeconds:         int64ValueOrNil(m.TimeoutSeconds),
		Priority:               stringValueOrNil(m.Priority),
		MaximumBytesBilled:     int64ValueOrNil(m.MaximumBytesBilled),
	}
}

func (m *bigqueryConnectionSettingsModel) applyConnection(connection *models.BigqueryConnection) {
	m.GCPProject = types.StringValue(connection.Project)
	m.Dataset = types.StringValue(connection.Dataset)
	m.Location = types.StringPointerValue(connection.Location)
	m.RequireUserCredentials = types.BoolValue(connection.RequireUserCredentials)
	m.AllowUserCredentials = types.BoolValue(connection.AllowUserCredentials)
	m.TimeoutSeconds = types.Int64PointerValue(connection.TimeoutSeconds)
	m.Priority = types.StringPointerValue(connection.Priority)
	m.MaximumBytesBilled = types.Int64PointerValue(connection.MaximumBytesBilled)
}

func boolValueOrNil(value types.Bool) *bool {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	b := value.ValueBool()
	return &b
}

func stringValueOrNil(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	s := value.ValueString()
	return &s
}

func int64ValueOrNil(value types.Int64) *int64 {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	i := value.ValueInt64()
	return &i
}
