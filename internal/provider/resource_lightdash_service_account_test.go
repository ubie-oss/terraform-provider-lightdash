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

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestExtractServiceAccountResourceID(t *testing.T) {
	t.Parallel()

	organizationUUID, serviceAccountUUID, err := extractServiceAccountResourceID(serviceAccountResourceID("org-uuid", "sa-uuid"))
	if err != nil {
		t.Fatalf("extractServiceAccountResourceID: %v", err)
	}
	if organizationUUID != "org-uuid" || serviceAccountUUID != "sa-uuid" {
		t.Errorf("got %q and %q", organizationUUID, serviceAccountUUID)
	}

	for _, id := range []string{"sa-uuid", "organizations/org-uuid/service-accounts/sa-uuid", "organizations//service_accounts/sa-uuid"} {
		if _, _, err := extractServiceAccountResourceID(id); err == nil {
			t.Errorf("expected an error for %q", id)
		}
	}
}

func TestAccServiceAccountResource_lifecycle(t *testing.T) {
	if !isIntegrationTestMode() {
		t.Skip("Skipping acceptance test for resource_lightdash_service_account")
	}

	providerConfig, err := getProviderConfig()
	if err != nil {
		t.Fatalf("Failed to get providerConfig: %v", err)
	}
	configs := map[string]string{}
	for _, name := range []string{"010_create.tf", "020_update.tf", "030_organization_scope.tf"} {
		config, err := ReadAccTestResource([]string{"resources", "lightdash_service_account", "lifecycle", name})
		if err != nil {
			t.Fatalf("Failed to get %s: %v", name, err)
		}
		configs[name] = providerConfig + config
	}

	const name = "lightdash_service_account.test"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: configs["010_create.tf"],
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet(name, "uuid"),
					resource.TestCheckResourceAttrSet(name, "user_uuid"),
					resource.TestMatchResourceAttr(name, "token", regexp.MustCompile(`^ldsvc_`)),
					resource.TestCheckResourceAttr(name, "project_access.0.role", "viewer"),
				),
			},
			{
				Config: configs["020_update.tf"],
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "description", "test (Acceptance Test - service account lifecycle updated)"),
					resource.TestCheckResourceAttr(name, "project_access.0.role", "interactive_viewer"),
				),
			},
			{
				Config: configs["030_organization_scope.tf"],
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(name, "scopes.#", "1"),
					resource.TestCheckNoResourceAttr(name, "project_access.#"),
				),
			},
			{
				Config:                  configs["030_organization_scope.tf"],
				ResourceName:            name,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"token", "deletion_protection"},
				ImportStateIdFunc: func(state *terraform.State) (string, error) {
					return state.RootModule().Resources[name].Primary.Attributes["id"], nil
				},
			},
		},
	})
}

func TestAccServiceAccountResource_deletionProtection(t *testing.T) {
	if !isIntegrationTestMode() {
		t.Skip("Skipping acceptance test for resource_lightdash_service_account")
	}

	providerConfig, err := getProviderConfig()
	if err != nil {
		t.Fatalf("Failed to get providerConfig: %v", err)
	}
	createConfig, err := ReadAccTestResource([]string{"resources", "lightdash_service_account", "deletion_protection", "010_create.tf"})
	if err != nil {
		t.Fatalf("Failed to get create config: %v", err)
	}
	allowDestroyConfig, err := ReadAccTestResource([]string{"resources", "lightdash_service_account", "deletion_protection", "020_allow_destroy.tf"})
	if err != nil {
		t.Fatalf("Failed to get allow destroy config: %v", err)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + createConfig,
				Check:  resource.TestCheckResourceAttr("lightdash_service_account.test", "deletion_protection", "true"),
			},
			{
				Config:      providerConfig + createConfig,
				Destroy:     true,
				ExpectError: regexp.MustCompile(`Deletion\s+Protection\s+Enabled`),
			},
			{
				Config: providerConfig + allowDestroyConfig,
				Check:  resource.TestCheckResourceAttr("lightdash_service_account.test", "deletion_protection", "false"),
			},
		},
	})
}
