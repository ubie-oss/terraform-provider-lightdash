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
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestValidateOrganizationMemberRole(t *testing.T) {
	tests := []struct {
		name    string
		value   types.String
		wantErr bool
	}{
		{name: "member", value: types.StringValue("member"), wantErr: false},
		{name: "interactive_viewer", value: types.StringValue("interactive_viewer"), wantErr: false},
		{name: "mixed case is rejected", value: types.StringValue("Viewer"), wantErr: true},
		{name: "space is rejected", value: types.StringValue("interactive viewer"), wantErr: true},
		{name: "unknown role", value: types.StringValue("superadmin"), wantErr: true},
		{name: "null is skipped", value: types.StringNull(), wantErr: false},
		{name: "unknown is skipped", value: types.StringUnknown(), wantErr: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validator.StringRequest{Path: path.Root("role"), ConfigValue: tt.value}
			resp := &validator.StringResponse{}
			ValidateOrganizationMemberRole{}.ValidateString(context.Background(), req, resp)
			if got := resp.Diagnostics.HasError(); got != tt.wantErr {
				t.Errorf("HasError() = %v, want %v (diagnostics: %v)", got, tt.wantErr, resp.Diagnostics)
			}
		})
	}
}

func TestValidateNonEmptyString(t *testing.T) {
	tests := []struct {
		name    string
		value   types.String
		wantErr bool
	}{
		{name: "non-empty", value: types.StringValue("analytics"), wantErr: false},
		{name: "unknown is skipped", value: types.StringUnknown(), wantErr: false},
		{name: "null", value: types.StringNull(), wantErr: true},
		{name: "empty", value: types.StringValue("  "), wantErr: true},
		{name: "empty string", value: types.StringValue(""), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := validator.StringResponse{}
			ValidateNonEmptyString{}.ValidateString(context.Background(), validator.StringRequest{
				Path:        path.Root("dataset"),
				ConfigValue: tt.value,
			}, &resp)
			if got := resp.Diagnostics.HasError(); got != tt.wantErr {
				t.Errorf("HasError() = %v, want %v (diagnostics: %v)", got, tt.wantErr, resp.Diagnostics)
			}
		})
	}
}

func TestValidateStringOneOf(t *testing.T) {
	v := ValidateStringOneOf{Values: []string{"interactive", "batch"}}
	cases := []struct {
		name    string
		value   types.String
		wantErr bool
	}{
		{"allowed", types.StringValue("batch"), false},
		{"null is skipped", types.StringNull(), false},
		{"unknown is skipped", types.StringUnknown(), false},
		{"other value", types.StringValue("Batch"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := validator.StringResponse{}
			v.ValidateString(context.Background(), validator.StringRequest{
				Path:        path.Root("priority"),
				ConfigValue: tc.value,
			}, &resp)
			if resp.Diagnostics.HasError() != tc.wantErr {
				t.Fatalf("HasError = %v, want %v: %v", resp.Diagnostics.HasError(), tc.wantErr, resp.Diagnostics)
			}
		})
	}
}

func TestValidateLowercase(t *testing.T) {
	cases := []struct {
		name    string
		value   types.String
		wantErr bool
	}{
		{"lowercase", types.StringValue("abcdef12-0000-4000-8000-000000000000"), false},
		{"null is skipped", types.StringNull(), false},
		{"unknown is skipped", types.StringUnknown(), false},
		{"uppercase", types.StringValue("ABCDEF12-0000-4000-8000-000000000000"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := validator.StringResponse{}
			ValidateLowercase{}.ValidateString(context.Background(), validator.StringRequest{
				Path:        path.Root("role_uuid"),
				ConfigValue: tc.value,
			}, &resp)
			if resp.Diagnostics.HasError() != tc.wantErr {
				t.Fatalf("HasError = %v, want %v: %v", resp.Diagnostics.HasError(), tc.wantErr, resp.Diagnostics)
			}
		})
	}
}

func TestValidateTimestamp(t *testing.T) {
	tests := map[string]struct {
		value   types.String
		wantErr bool
	}{
		"seconds":                     {value: types.StringValue("2027-01-01T00:00:00Z")},
		"milliseconds":                {value: types.StringValue("2027-01-01T00:00:00.123Z")},
		"offset":                      {value: types.StringValue("2027-01-01T09:00:00+09:00")},
		"null is skipped":             {value: types.StringNull()},
		"unknown is skipped":          {value: types.StringUnknown()},
		"finer than a millisecond":    {value: types.StringValue("2027-01-01T00:00:00.123456Z"), wantErr: true},
		"without a zone is not valid": {value: types.StringValue("2027-01-01 00:00:00"), wantErr: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			resp := &validator.StringResponse{}
			ValidateTimestamp{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("expires_at"), ConfigValue: tt.value}, resp)
			if resp.Diagnostics.HasError() != tt.wantErr {
				t.Errorf("HasError = %v, want %v: %v", resp.Diagnostics.HasError(), tt.wantErr, resp.Diagnostics)
			}
		})
	}
}
