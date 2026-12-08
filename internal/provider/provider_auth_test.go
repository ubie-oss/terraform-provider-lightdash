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
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestValidateAuthSettings(t *testing.T) {
	tests := []struct {
		name      string
		token     types.String
		saToken   types.String
		wantError bool
	}{
		{"personal access token only", types.StringValue("ldpat_x"), types.StringNull(), false},
		{"service account token only", types.StringNull(), types.StringValue("ldsvc_x"), false},
		{"both set", types.StringValue("ldpat_x"), types.StringValue("ldsvc_x"), true},
		{"neither set", types.StringNull(), types.StringNull(), true},
		{"blank service account token alone", types.StringNull(), types.StringValue(""), true},
		{"blank token with service account token", types.StringValue(" "), types.StringValue("ldsvc_x"), false},
		{"token unknown", types.StringUnknown(), types.StringNull(), false},
		{"service account token unknown", types.StringNull(), types.StringUnknown(), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var diags diag.Diagnostics
			validateAuthSettings(lightdashProviderModel{Token: tt.token, ServiceAccountToken: tt.saToken}, &diags)
			if got := diags.HasError(); got != tt.wantError {
				t.Errorf("HasError() = %v, want %v (diags: %v)", got, tt.wantError, diags)
			}
		})
	}
}

// TestProviderRejectsBothCredentials runs offline: validation fails before any API call.
func TestProviderRejectsBothCredentials(t *testing.T) {
	skipInAcceptanceMode(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
provider "lightdash" {
  host                  = "https://example.invalid"
  token                 = "ldpat_x"
  service_account_token = "ldsvc_x"
}

data "lightdash_authenticated_user" "me" {}
`,
				ExpectError: regexp.MustCompile(`Invalid Lightdash Authentication Configuration`),
			},
		},
	})
}
