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
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
)

// ValidateNonEmptyString validates that a string attribute is not empty or null.
type ValidateNonEmptyString struct{}

// Description returns a plain text description of the validator's behavior.
func (v ValidateNonEmptyString) Description(ctx context.Context) string {
	return "string must not be empty or null"
}

// MarkdownDescription returns a markdown formatted description of the validator's behavior.
func (v ValidateNonEmptyString) MarkdownDescription(ctx context.Context) string {
	return "string must not be empty or null"
}

// ValidateString performs the validation.
func (v ValidateNonEmptyString) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	// Unknown values are checked again once Terraform knows them, for example during validate with a variable.
	if req.ConfigValue.IsUnknown() {
		return
	}
	if req.ConfigValue.IsNull() {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid String Value",
			"String cannot be null",
		)
		return
	}

	value := strings.TrimSpace(req.ConfigValue.ValueString())
	if value == "" {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid String Value",
			fmt.Sprintf("String cannot be empty. Got: %q", req.ConfigValue.ValueString()),
		)
		return
	}
}

// ValidateLowercase rejects uppercase letters in a UUID. Lightdash returns UUIDs in lowercase, so another
// spelling would show a diff on every plan.
type ValidateLowercase struct{}

func (v ValidateLowercase) Description(ctx context.Context) string {
	return "must be lowercase"
}

func (v ValidateLowercase) MarkdownDescription(ctx context.Context) string {
	return "must be lowercase"
}

func (v ValidateLowercase) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	if lower := strings.ToLower(value); lower != value {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid UUID",
			fmt.Sprintf("Lightdash returns UUIDs in lowercase. Use %q instead of %q.", lower, value),
		)
	}
}

// ValidateTimestamp accepts an RFC 3339 timestamp no more precise than a millisecond.
type ValidateTimestamp struct{}

const timestampDescription = "must be an RFC 3339 timestamp no more precise than a millisecond"

func (v ValidateTimestamp) Description(ctx context.Context) string {
	return timestampDescription
}

func (v ValidateTimestamp) MarkdownDescription(ctx context.Context) string {
	return timestampDescription
}

func (v ValidateTimestamp) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	summary := fmt.Sprintf("Invalid %s", req.Path)
	timestamp, err := time.Parse(time.RFC3339, req.ConfigValue.ValueString())
	switch {
	case err != nil:
		resp.Diagnostics.AddAttributeError(req.Path, summary, fmt.Sprintf("%s must be an RFC 3339 timestamp such as 2027-01-01T00:00:00Z: %s", req.Path, err))
	case timestamp.Nanosecond()%int(time.Millisecond) != 0:
		resp.Diagnostics.AddAttributeError(req.Path, summary, fmt.Sprintf("%s must not be more precise than a millisecond, because Lightdash drops the rest.", req.Path))
	}
}

// ValidateProjectMemberRole accepts only the lowercase project role slugs. The provider
// stores the slug it gets back from the API, so a spelling such as "Editor" would fail
// the apply with an inconsistent result.
type ValidateProjectMemberRole struct{}

const projectMemberRoleDescription = "must be one of: viewer, interactive_viewer, editor, developer, admin"

// Description returns a plain text description of the validator's behavior.
func (v ValidateProjectMemberRole) Description(ctx context.Context) string {
	return projectMemberRoleDescription
}

// MarkdownDescription returns a markdown formatted description of the validator's behavior.
func (v ValidateProjectMemberRole) MarkdownDescription(ctx context.Context) string {
	return projectMemberRoleDescription
}

// ValidateString performs the validation.
func (v ValidateProjectMemberRole) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if !models.ProjectMemberRole(req.ConfigValue.ValueString()).IsValid() {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Project Role",
			fmt.Sprintf("%s. Got: %q", projectMemberRoleDescription, req.ConfigValue.ValueString()),
		)
	}
}

type ValidateProjectType struct{}

const projectTypeDescription = "must be one of: DEFAULT, PREVIEW, TRAINING"

func (v ValidateProjectType) Description(ctx context.Context) string {
	return projectTypeDescription
}

func (v ValidateProjectType) MarkdownDescription(ctx context.Context) string {
	return projectTypeDescription
}

func (v ValidateProjectType) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if !models.ProjectType(req.ConfigValue.ValueString()).IsValid() {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid project type",
			fmt.Sprintf("%s. Got: %q", projectTypeDescription, req.ConfigValue.ValueString()),
		)
	}
}

// ValidateOrganizationMemberRole accepts only the lowercase organization role slugs, for the same
// reason as ValidateProjectMemberRole: a spelling such as "Viewer" would fail the apply with an
// inconsistent result.
type ValidateOrganizationMemberRole struct{}

const organizationMemberRoleDescription = "must be one of: member, viewer, interactive_viewer, editor, developer, admin"

// Description returns a plain text description of the validator's behavior.
func (v ValidateOrganizationMemberRole) Description(ctx context.Context) string {
	return organizationMemberRoleDescription
}

// MarkdownDescription returns a markdown formatted description of the validator's behavior.
func (v ValidateOrganizationMemberRole) MarkdownDescription(ctx context.Context) string {
	return organizationMemberRoleDescription
}

// ValidateString performs the validation.
func (v ValidateOrganizationMemberRole) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if !models.OrganizationMemberRole(req.ConfigValue.ValueString()).IsValid() {
		resp.Diagnostics.AddAttributeError(
			req.Path,
			"Invalid Organization Role",
			fmt.Sprintf("%s. Got: %q", organizationMemberRoleDescription, req.ConfigValue.ValueString()),
		)
	}
}

type ValidateStringOneOf struct {
	Values []string
}

func (v ValidateStringOneOf) Description(ctx context.Context) string {
	return fmt.Sprintf("must be one of: %s", strings.Join(v.Values, ", "))
}

func (v ValidateStringOneOf) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v ValidateStringOneOf) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if slices.Contains(v.Values, req.ConfigValue.ValueString()) {
		return
	}
	resp.Diagnostics.AddAttributeError(
		req.Path,
		"Invalid String Value",
		fmt.Sprintf("%s. Got: %q", v.Description(ctx), req.ConfigValue.ValueString()),
	)
}
