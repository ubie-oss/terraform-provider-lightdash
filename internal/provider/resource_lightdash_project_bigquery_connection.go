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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/services"
)

const bigqueryServiceAccountKeyAttr = "service_account_key_wo"

var (
	_ resource.Resource                = &bigqueryConnectionResource{}
	_ resource.ResourceWithConfigure   = &bigqueryConnectionResource{}
	_ resource.ResourceWithImportState = &bigqueryConnectionResource{}
	_ resource.ResourceWithModifyPlan  = &bigqueryConnectionResource{}
)

func NewProjectBigqueryConnectionResource() resource.Resource {
	return &bigqueryConnectionResource{}
}

type bigqueryConnectionResource struct {
	service *services.ProjectBigqueryConnectionService
}

// bigqueryConnectionSettingsModel holds the managed settings that the resource and the data source share.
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
	ServiceAccountKeyWO types.String `tfsdk:"service_account_key_wo"`
	ServiceAccountKeyID types.String `tfsdk:"service_account_key_id"`
	ClientEmail         types.String `tfsdk:"client_email"`
	DeletionProtection  types.Bool   `tfsdk:"deletion_protection"`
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
		},
	}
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

	// Creating over an existing connection would silently overwrite its unmanaged settings, so import it instead.
	// The exception is a replacement, whose delete step reset this connection earlier in the same run.
	existing, err := r.service.Get(plan.ProjectUUID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creating BigQuery connection",
			fmt.Sprintf("Could not read the current warehouse connection of project %s: %s", plan.ProjectUUID.ValueString(), err.Error()),
		)
		return
	}
	if existing != nil && !r.service.WasReset(plan.ProjectUUID.ValueString()) {
		resp.Diagnostics.AddError(
			"BigQuery connection already exists",
			fmt.Sprintf("Project %s already has a warehouse connection. Run `terraform import` for lightdash_project_bigquery_connection with this project UUID instead of creating it.", plan.ProjectUUID.ValueString()),
		)
		return
	}

	// Create stores no state when it fails, and the next apply refuses an existing connection, so these say to import.
	recovery := saveRecovery{
		save:     "If the connection test failed, nothing was saved and apply can be retried. If saving failed, the next apply tells you to import when a connection already exists.",
		readBack: "The connection was saved. Import lightdash_project_bigquery_connection with this project UUID. Another apply will refuse it because the connection already exists.",
	}
	if existing != nil {
		recovery.save = "The delete step of this replacement saved a placeholder key, so BigQuery queries in the project may fail. Import lightdash_project_bigquery_connection with this project UUID, and then apply."
	}
	saved, diags := r.save(plan.ProjectUUID.ValueString(), existing, plan.settings(), key, recovery)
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

	connection, err := r.service.Get(state.ProjectUUID.ValueString())
	if errors.Is(err, api.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Error reading BigQuery connection",
			fmt.Sprintf("Could not read the warehouse connection of project %s: %s", state.ProjectUUID.ValueString(), err.Error()),
		)
		return
	}

	if connection == nil {
		// Clearing the key ID makes the next plan an update that uploads the key.
		// The resource stays in state, so deletion_protection is kept.
		state.ServiceAccountKeyID = types.StringNull()
		state.ClientEmail = types.StringNull()
	} else {
		state.applyConnection(connection)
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

	current, err := r.service.Get(plan.ProjectUUID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Error saving BigQuery connection",
			fmt.Sprintf("Could not read the current warehouse connection of project %s: %s", plan.ProjectUUID.ValueString(), err.Error()),
		)
		return
	}

	var upload *models.ServiceAccountKey
	if current == nil || key.KeyID != state.ServiceAccountKeyID.ValueString() {
		upload = key
	}

	// With the same key and matching settings, for example a deletion_protection-only change, nothing is tested or saved.
	saved := current
	if settings := plan.settings(); upload != nil || !current.MatchesSettings(settings) {
		saved, diags = r.save(plan.ProjectUUID.ValueString(), current, settings, upload, saveRecovery{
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

	err := r.service.Reset(state.ProjectUUID.ValueString())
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

	connection, err := r.service.Get(projectUUID)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error importing BigQuery connection",
			fmt.Sprintf("Could not read the warehouse connection of project %s: %s", projectUUID, err.Error()),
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

// checkKeyMatchesPlan stops an apply whose ephemeral key was rotated after the plan, before anything is written.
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

// saveRecovery tells the user what to do when a save fails, or when a save cannot be confirmed by reading it back.
type saveRecovery struct {
	save     string
	readBack string
}

// save writes settings onto current, which the caller read just before, and returns the connection that Lightdash then holds.
// current is nil when the project has no connection. upload is nil to keep the saved key.
func (r *bigqueryConnectionResource) save(projectUUID string, current *models.BigqueryConnection, settings models.BigqueryConnectionSettings, upload *models.ServiceAccountKey, recovery saveRecovery) (*models.BigqueryConnection, diag.Diagnostics) {
	var diags diag.Diagnostics
	if err := r.service.Save(projectUUID, buildBigqueryConnectionForSave(current, settings, upload)); err != nil {
		diags.AddError(
			"Error saving BigQuery connection",
			fmt.Sprintf("Could not save the warehouse connection of project %s: %s. %s", projectUUID, err.Error(), recovery.save),
		)
		return nil, diags
	}

	// Terraform state is written only after this read-back matches, so a mismatch never looks like success.
	saved, err := r.service.Get(projectUUID)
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
	if !saved.MatchesSettings(settings) {
		diags.AddError(
			"Saved BigQuery connection does not match",
			fmt.Sprintf("The warehouse connection of project %s does not match the requested settings after saving. The change may be partly applied. %s", projectUUID, recovery.readBack),
		)
		return nil, diags
	}
	return saved, diags
}

// record fills every computed value from Lightdash and the key. A value that was unknown during plan
// can still be unknown at apply, so none is taken from the plan.
func (m *bigqueryConnectionResourceModel) record(connection *models.BigqueryConnection, key *models.ServiceAccountKey) {
	m.applyConnection(connection)
	m.ID = m.ProjectUUID
	m.ServiceAccountKeyID = types.StringValue(key.KeyID)
	m.ClientEmail = types.StringValue(key.ClientEmail)
}

// Lightdash keeps the saved key when KeyfileContents is nil.
func buildBigqueryConnectionForSave(current *models.BigqueryConnection, settings models.BigqueryConnectionSettings, upload *models.ServiceAccountKey) models.BigqueryConnection {
	base := models.BigqueryConnection{}
	if current != nil {
		base = *current
	}
	connection := base.WithSettings(settings)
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

// settings leaves null and unknown values nil, so a save keeps their stored values.
func (m *bigqueryConnectionSettingsModel) settings() models.BigqueryConnectionSettings {
	return models.BigqueryConnectionSettings{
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
