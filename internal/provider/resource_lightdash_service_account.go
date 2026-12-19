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
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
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
	_ resource.Resource                   = &serviceAccountResource{}
	_ resource.ResourceWithConfigure      = &serviceAccountResource{}
	_ resource.ResourceWithImportState    = &serviceAccountResource{}
	_ resource.ResourceWithValidateConfig = &serviceAccountResource{}
)

var serviceAccountProjectAccessObjectType = types.ObjectType{
	AttrTypes: map[string]attr.Type{
		"project_uuid": types.StringType,
		"role":         types.StringType,
		"role_uuid":    types.StringType,
	},
}

func NewServiceAccountResource() resource.Resource {
	return &serviceAccountResource{}
}

type serviceAccountResource struct {
	service *services.ServiceAccountsService
}

type serviceAccountResourceModel struct {
	ID                 types.String `tfsdk:"id"`
	OrganizationUUID   types.String `tfsdk:"organization_uuid"`
	UUID               types.String `tfsdk:"uuid"`
	UserUUID           types.String `tfsdk:"user_uuid"`
	Description        types.String `tfsdk:"description"`
	ExpiresAt          types.String `tfsdk:"expires_at"`
	Scopes             types.Set    `tfsdk:"scopes"`
	RoleUUID           types.String `tfsdk:"role_uuid"`
	ProjectAccess      types.Set    `tfsdk:"project_access"`
	Token              types.String `tfsdk:"token"`
	DeletionProtection types.Bool   `tfsdk:"deletion_protection"`
}

type serviceAccountProjectAccessModel struct {
	ProjectUUID types.String `tfsdk:"project_uuid"`
	Role        types.String `tfsdk:"role"`
	RoleUUID    types.String `tfsdk:"role_uuid"`
}

func (r *serviceAccountResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_service_account"
}

func (r *serviceAccountResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	markdownDescription, err := readMarkdownDescription(ctx, "internal/provider/docs/resources/resource_lightdash_service_account.md")
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to read markdown description",
			fmt.Sprintf("Unable to read schema markdown description file: %s", err.Error()),
		)
		return
	}

	computedString := func(description string) schema.StringAttribute {
		return schema.StringAttribute{
			MarkdownDescription: description,
			Computed:            true,
			PlanModifiers: []planmodifier.String{
				stringplanmodifier.UseStateForUnknown(),
			},
		}
	}
	tokenAttribute := computedString("The service account token (`ldsvc_...`). Returned only on creation and not refreshed on read; remains `null` after import until the resource is replaced.")
	tokenAttribute.Sensitive = true

	resp.Schema = schema.Schema{
		MarkdownDescription: markdownDescription,
		Description:         "Manages a Lightdash service account",
		Attributes: map[string]schema.Attribute{
			"id":                computedString("The resource identifier. It is computed as `organizations/<organization_uuid>/service_accounts/<uuid>`."),
			"organization_uuid": computedString("The UUID of the Lightdash organization associated with the configured API token."),
			"uuid":              computedString("The UUID of the service account."),
			"user_uuid":         computedString("The UUID of the Lightdash user created for the service account. Content and audit logs reference this user."),
			"token":             tokenAttribute,
			"description": schema.StringAttribute{
				MarkdownDescription: "The display name of the service account, shown as the name of its Lightdash user. Updates in place.",
				Required:            true,
				Validators: []validator.String{
					ValidateNonEmptyString{},
				},
			},
			"expires_at": schema.StringAttribute{
				MarkdownDescription: "Token expiration time as an RFC 3339 timestamp (for example, `2027-01-01T00:00:00Z`). Omit for a token that never expires. Adding, removing, or changing this value to a different instant replaces the service account and its token.",
				Optional:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplaceIf(
						expiresAtChanged,
						"Lightdash sets the expiry only when it creates the token.",
						"Lightdash sets the expiry only when it creates the token.",
					),
				},
			},
			"scopes": schema.SetAttribute{
				MarkdownDescription: fmt.Sprintf("Organization scopes for the service account. Valid values: %s. Set exactly one of `scopes` or `role_uuid`. `system:member` cannot be combined with other scopes and requires `project_access`. `scim:manage` is not supported.", "`"+strings.Join(models.ServiceAccountScopes, "`, `")+"`"),
				ElementType:         types.StringType,
				Optional:            true,
			},
			"role_uuid": schema.StringAttribute{
				MarkdownDescription: "The UUID of a custom organization role for the service account. Set exactly one of `scopes` or `role_uuid`. Cannot be used with `project_access`.",
				Optional:            true,
			},
			"project_access": schema.SetNestedAttribute{
				MarkdownDescription: "Project-level access grants for the service account. Required (with at least one entry) when `scopes = [\"system:member\"]`, and cannot be set otherwise. Each `project_uuid` must be unique. Updates replace all project grants.",
				Optional:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"project_uuid": schema.StringAttribute{
							MarkdownDescription: "The UUID of the project.",
							Required:            true,
						},
						"role": schema.StringAttribute{
							MarkdownDescription: "The system project role: `viewer`, `interactive_viewer`, `editor`, `developer`, or `admin`. Set exactly one of `role` or `role_uuid`.",
							Optional:            true,
							Validators: []validator.String{
								ValidateProjectMemberRole{},
							},
						},
						"role_uuid": schema.StringAttribute{
							MarkdownDescription: "The UUID of a custom project role. Set exactly one of `role` or `role_uuid`.",
							Optional:            true,
						},
					},
				},
			},
			"deletion_protection": schema.BoolAttribute{
				MarkdownDescription: "When set to `true`, prevents Terraform from destroying or replacing the service account. Set to `false` and apply before destroying or replacing. Defaults to `true` on import.",
				Required:            true,
			},
		},
	}
}

func (r *serviceAccountResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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
	r.service = services.NewServiceAccountsService(client)
}

func (r *serviceAccountResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var config serviceAccountResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(validateServiceAccountConfig(ctx, config)...)
}

// validateServiceAccountConfig rejects at plan time the permission shapes that Lightdash rejects on
// create or update. A value that is not known yet is checked once Terraform knows it.
func validateServiceAccountConfig(ctx context.Context, config serviceAccountResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics

	if !config.ExpiresAt.IsNull() && !config.ExpiresAt.IsUnknown() {
		if _, err := time.Parse(time.RFC3339, config.ExpiresAt.ValueString()); err != nil {
			diags.AddAttributeError(path.Root("expires_at"), "Invalid expires_at", fmt.Sprintf("expires_at must be an RFC 3339 timestamp such as 2027-01-01T00:00:00Z: %s", err))
		}
	}

	if !config.Scopes.IsUnknown() && !config.RoleUUID.IsUnknown() && config.Scopes.IsNull() == config.RoleUUID.IsNull() {
		diags.AddAttributeError(path.Root("scopes"), "Invalid permissions", "Set exactly one of scopes or role_uuid.")
	}

	scopes, scopesKnown := knownStrings(config.Scopes)
	if scopesKnown {
		if len(scopes) == 0 {
			diags.AddAttributeError(path.Root("scopes"), "Empty scopes", "scopes must hold at least one scope. Use role_uuid for a custom role.")
		}
		for _, scope := range scopes {
			if !slices.Contains(models.ServiceAccountScopes, scope) {
				diags.AddAttributeError(path.Root("scopes"), "Invalid scope", fmt.Sprintf("%q is not one of %s.", scope, strings.Join(models.ServiceAccountScopes, ", ")))
			}
		}
		if slices.Contains(scopes, models.ServiceAccountMemberScope) && len(scopes) > 1 {
			diags.AddAttributeError(path.Root("scopes"), "Invalid scopes", fmt.Sprintf("%s cannot be combined with other scopes.", models.ServiceAccountMemberScope))
		}
	}
	memberOnly := scopesKnown && len(scopes) == 1 && scopes[0] == models.ServiceAccountMemberScope

	if config.ProjectAccess.IsUnknown() {
		return diags
	}
	if config.ProjectAccess.IsNull() {
		if memberOnly {
			diags.AddAttributeError(path.Root("project_access"), "Missing project_access", fmt.Sprintf("A service account with scopes = [%q] needs at least one project_access.", models.ServiceAccountMemberScope))
		}
		return diags
	}
	if (scopesKnown && !memberOnly) || (!config.RoleUUID.IsNull() && !config.RoleUUID.IsUnknown()) {
		diags.AddAttributeError(path.Root("project_access"), "Invalid project_access", fmt.Sprintf("project_access requires scopes = [%q].", models.ServiceAccountMemberScope))
	}

	grants, grantDiags := serviceAccountProjectAccessFromSet(ctx, config.ProjectAccess)
	diags.Append(grantDiags...)
	if len(grants) == 0 && !grantDiags.HasError() {
		diags.AddAttributeError(path.Root("project_access"), "Empty project_access", "project_access must hold at least one project.")
	}
	projectUUIDs := make([]string, 0, len(grants))
	for _, grant := range grants {
		if !grant.Role.IsUnknown() && !grant.RoleUUID.IsUnknown() && grant.Role.IsNull() == grant.RoleUUID.IsNull() {
			diags.AddAttributeError(path.Root("project_access"), "Invalid project_access", "Each project_access must set exactly one of role or role_uuid.")
		}
		if !grant.ProjectUUID.IsUnknown() {
			projectUUIDs = append(projectUUIDs, grant.ProjectUUID.ValueString())
		}
	}
	for _, duplicate := range findDuplicateStrings(projectUUIDs) {
		diags.AddAttributeError(path.Root("project_access"), "Duplicate project_uuid", fmt.Sprintf("The project %q appears more than once.", duplicate))
	}
	return diags
}

// knownStrings returns the values of a set whose elements are all known.
func knownStrings(set types.Set) ([]string, bool) {
	if set.IsNull() || set.IsUnknown() {
		return nil, false
	}
	values := make([]string, 0, len(set.Elements()))
	for _, element := range set.Elements() {
		value, ok := element.(types.String)
		if !ok || value.IsUnknown() || value.IsNull() {
			return nil, false
		}
		values = append(values, value.ValueString())
	}
	return values, true
}

// expiresAtChanged replaces the account unless the new expires_at names the same instant as the
// old one, such as the same time written with another offset.
func expiresAtChanged(ctx context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = !sameInstant(req.StateValue, req.PlanValue)
}

func sameInstant(a types.String, b types.String) bool {
	if a.IsNull() || b.IsNull() {
		return a.IsNull() && b.IsNull()
	}
	at, aErr := time.Parse(time.RFC3339, a.ValueString())
	bt, bErr := time.Parse(time.RFC3339, b.ValueString())
	return aErr == nil && bErr == nil && at.Equal(bt)
}

func (r *serviceAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan serviceAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, diags := serviceAccountFromResourceModel(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.service.Create(account)
	if err != nil {
		resp.Diagnostics.AddError(
			"Error creating service account",
			err.Error()+"\n\nIf the request timed out, Lightdash may still have created the account. Check its service accounts before you apply again, then import or revoke the account.",
		)
		return
	}

	resp.Diagnostics.Append(setServiceAccountResourceModel(ctx, &plan, *created)...)
	plan.Token = types.StringValue(created.Token)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	if created.Token == "" {
		resp.Diagnostics.AddError(
			"Error creating service account",
			fmt.Sprintf("Lightdash created service account %s but did not return its token. Terraform marks it tainted, so the next apply replaces it.", created.UUID),
		)
	}
}

func (r *serviceAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state serviceAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, err := r.service.Get(state.UUID.ValueString())
	if err != nil {
		if errors.Is(err, services.ErrServiceAccountNotFound) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading service account", err.Error())
		return
	}

	resp.Diagnostics.Append(setServiceAccountResourceModel(ctx, &state, *account)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *serviceAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state serviceAccountResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	account, diags := serviceAccountFromResourceModel(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	account.UUID = state.UUID.ValueString()

	updated, err := r.service.Update(account)
	if err != nil {
		resp.Diagnostics.AddError("Error updating service account", err.Error())
		return
	}

	resp.Diagnostics.Append(setServiceAccountResourceModel(ctx, &plan, *updated)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *serviceAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state serviceAccountResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if state.DeletionProtection.ValueBool() {
		resp.Diagnostics.AddError(
			"Deletion Protection Enabled",
			"Cannot delete service account because deletion_protection is set to true. Set deletion_protection to false to allow deletion.",
		)
		return
	}

	if err := r.service.Delete(state.UUID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error deleting service account", err.Error())
	}
}

func (r *serviceAccountResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	organizationUUID, serviceAccountUUID, err := extractServiceAccountResourceID(req.ID)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}

	account, err := r.service.Get(serviceAccountUUID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading service account for import", err.Error())
		return
	}
	if !strings.EqualFold(account.OrganizationUUID, organizationUUID) {
		resp.Diagnostics.AddError(
			"Service account is in another organization",
			fmt.Sprintf("Import ID organization %s does not match the organization %s of the service account.", organizationUUID, account.OrganizationUUID),
		)
		return
	}

	state := serviceAccountResourceModel{
		ExpiresAt:          types.StringNull(),
		Token:              types.StringNull(),
		DeletionProtection: types.BoolValue(true),
	}
	resp.Diagnostics.Append(setServiceAccountResourceModel(ctx, &state, *account)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func serviceAccountFromResourceModel(ctx context.Context, model serviceAccountResourceModel) (models.ServiceAccount, diag.Diagnostics) {
	var diags diag.Diagnostics
	account := models.ServiceAccount{
		Description: model.Description.ValueString(),
		RoleUUID:    model.RoleUUID.ValueString(),
	}
	if !model.ExpiresAt.IsNull() {
		expiresAt, err := time.Parse(time.RFC3339, model.ExpiresAt.ValueString())
		if err != nil {
			diags.AddAttributeError(path.Root("expires_at"), "Invalid expires_at", err.Error())
		}
		account.ExpiresAt = &expiresAt
	}
	if !model.Scopes.IsNull() {
		scopes, scopeDiags := stringSetToStringSlice(ctx, model.Scopes)
		diags.Append(scopeDiags...)
		account.Scopes = scopes
	}
	grants, grantDiags := serviceAccountProjectAccessFromSet(ctx, model.ProjectAccess)
	diags.Append(grantDiags...)
	for _, grant := range grants {
		account.ProjectAccess = append(account.ProjectAccess, models.ServiceAccountProjectAccess{
			ProjectUUID: grant.ProjectUUID.ValueString(),
			Role:        grant.Role.ValueString(),
			RoleUUID:    grant.RoleUUID.ValueString(),
		})
	}
	return account, diags
}

// setServiceAccountResourceModel writes everything but token and deletion_protection. It keeps the
// expires_at already in model when it names the same instant as Lightdash's value, so that a time
// written with an offset or without milliseconds does not show a diff.
func setServiceAccountResourceModel(ctx context.Context, model *serviceAccountResourceModel, account models.ServiceAccount) diag.Diagnostics {
	var diags diag.Diagnostics

	model.ID = types.StringValue(serviceAccountResourceID(account.OrganizationUUID, account.UUID))
	model.OrganizationUUID = types.StringValue(account.OrganizationUUID)
	model.UUID = types.StringValue(account.UUID)
	model.UserUUID = types.StringValue(account.UserUUID)
	model.Description = types.StringValue(account.Description)

	expiresAt := types.StringNull()
	if account.ExpiresAt != nil {
		expiresAt = types.StringValue(account.ExpiresAt.UTC().Format(time.RFC3339Nano))
	}
	if !sameInstant(model.ExpiresAt, expiresAt) {
		model.ExpiresAt = expiresAt
	}

	model.Scopes = types.SetNull(types.StringType)
	model.RoleUUID = types.StringNull()
	if account.RoleUUID != "" {
		model.RoleUUID = types.StringValue(account.RoleUUID)
	} else {
		scopes, scopeDiags := stringSliceToStringSet(ctx, uniqueStrings(account.Scopes))
		diags.Append(scopeDiags...)
		model.Scopes = scopes
	}

	model.ProjectAccess = types.SetNull(serviceAccountProjectAccessObjectType)
	if len(account.ProjectAccess) > 0 {
		elements := make([]attr.Value, 0, len(account.ProjectAccess))
		for _, grant := range account.ProjectAccess {
			element, elementDiags := types.ObjectValue(serviceAccountProjectAccessObjectType.AttrTypes, map[string]attr.Value{
				"project_uuid": types.StringValue(grant.ProjectUUID),
				"role":         stringOrNull(grant.Role),
				"role_uuid":    stringOrNull(grant.RoleUUID),
			})
			diags.Append(elementDiags...)
			elements = append(elements, element)
		}
		projectAccess, setDiags := types.SetValue(serviceAccountProjectAccessObjectType, elements)
		diags.Append(setDiags...)
		model.ProjectAccess = projectAccess
	}
	return diags
}

func serviceAccountProjectAccessFromSet(ctx context.Context, set types.Set) ([]serviceAccountProjectAccessModel, diag.Diagnostics) {
	if set.IsNull() || set.IsUnknown() {
		return nil, nil
	}
	var grants []serviceAccountProjectAccessModel
	diags := set.ElementsAs(ctx, &grants, false)
	return grants, diags
}

func stringOrNull(value string) types.String {
	if value == "" {
		return types.StringNull()
	}
	return types.StringValue(value)
}

func serviceAccountResourceID(organizationUUID string, serviceAccountUUID string) string {
	return fmt.Sprintf("organizations/%s/service_accounts/%s", organizationUUID, serviceAccountUUID)
}

func extractServiceAccountResourceID(id string) (string, string, error) {
	parts := strings.Split(id, "/")
	if len(parts) != 4 || parts[0] != "organizations" || parts[2] != "service_accounts" || parts[1] == "" || parts[3] == "" {
		return "", "", fmt.Errorf("expected organizations/<organization_uuid>/service_accounts/<uuid>, got %q", id)
	}
	return parts[1], parts[3], nil
}
