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
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/services"
)

func TestApplyResultsCacheSettingsNullTTL(t *testing.T) {
	state := resultsCacheSettingsResourceModel{}
	applyResultsCacheSettings(&state, &models.ResultsCacheSettings{
		ProjectUUID:               "project-1",
		CacheEnabled:              false,
		InstanceDefaultTtlSeconds: 86400,
	})
	if state.ID.ValueString() != "project-1" || state.ProjectUUID.ValueString() != "project-1" {
		t.Fatalf("unexpected ids: %+v", state)
	}
	if !state.CacheTTLSeconds.IsNull() {
		t.Fatalf("expected a null TTL, got %s", state.CacheTTLSeconds)
	}
	if state.InstanceDefaultTTLSeconds.ValueInt64() != 86400 || state.CacheEnabled.ValueBool() {
		t.Fatalf("unexpected settings: %+v", state)
	}
}

func TestInt64PointerFromValue(t *testing.T) {
	if got := int64PointerFromValue(types.Int64Null()); got != nil {
		t.Fatalf("null: got %v", got)
	}
	got := int64PointerFromValue(types.Int64Value(60))
	if got == nil || *got != 60 {
		t.Fatalf("60: got %v", got)
	}
}

func TestAccResultsCacheSettingsResource(t *testing.T) {
	if !isIntegrationTestMode() {
		t.Skip("Skipping acceptance test for resource_lightdash_results_cache_settings")
	}

	host, err := getLightdashUrl()
	if err != nil {
		t.Fatalf("LIGHTDASH_URL: %v", err)
	}
	token, err := getLightdashApiKey()
	if err != nil {
		t.Fatalf("LIGHTDASH_API_KEY: %v", err)
	}
	projectUUID, err := getLightdashProjectUuid()
	if err != nil {
		t.Fatalf("LIGHTDASH_PROJECT: %v", err)
	}
	client, err := api.NewClient(host, token, nil)
	if err != nil {
		t.Fatalf("client: %v", err)
	}
	service := services.NewResultsCacheSettingsService(client, *projectUUID)
	original, err := service.GetResultsCacheSettings(context.Background())
	if err != nil {
		t.Fatalf("read original results cache settings: %v", err)
	}
	t.Cleanup(func() {
		enabled := original.CacheEnabled
		_, restoreErr := service.UpdateResultsCacheSettings(context.Background(), models.ResultsCacheSettingsUpdate{
			CacheEnabled:    &enabled,
			CacheTtlSeconds: original.CacheTtlSeconds,
		})
		if restoreErr != nil {
			t.Errorf("restore results cache settings: %v", restoreErr)
		}
	})

	providerConfig, err := getProviderConfig()
	if err != nil {
		t.Fatalf("provider config: %v", err)
	}
	createConfig, err := ReadAccTestResource([]string{"resources", "lightdash_results_cache_settings", "create", "010_create.tf"})
	if err != nil {
		t.Fatalf("create config: %v", err)
	}
	updateConfig, err := ReadAccTestResource([]string{"resources", "lightdash_results_cache_settings", "update", "020_update.tf"})
	if err != nil {
		t.Fatalf("update config: %v", err)
	}
	defaultConfig, err := ReadAccTestResource([]string{"resources", "lightdash_results_cache_settings", "default", "030_instance_default.tf"})
	if err != nil {
		t.Fatalf("default config: %v", err)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + createConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("lightdash_results_cache_settings.test", "cache_enabled", "true"),
					resource.TestCheckResourceAttr("lightdash_results_cache_settings.test", "cache_ttl_seconds", "3600"),
					resource.TestCheckResourceAttr("lightdash_results_cache_settings.test", "project_uuid", *projectUUID),
					resource.TestCheckResourceAttr("lightdash_results_cache_settings.test", "id", *projectUUID),
					resource.TestCheckResourceAttrSet("lightdash_results_cache_settings.test", "instance_default_ttl_seconds"),
				),
			},
			{
				Config: providerConfig + updateConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("lightdash_results_cache_settings.test", "cache_ttl_seconds", "7200"),
					resource.TestCheckResourceAttr("lightdash_results_cache_settings.test", "cache_enabled", "true"),
				),
			},
			{
				Config: providerConfig + defaultConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("lightdash_results_cache_settings.test", "cache_enabled", "false"),
					resource.TestCheckNoResourceAttr("lightdash_results_cache_settings.test", "cache_ttl_seconds"),
				),
			},
			{
				Config:            providerConfig + defaultConfig,
				ResourceName:      "lightdash_results_cache_settings.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: resultsCacheSettingsImportID,
			},
		},
	})
}

func resultsCacheSettingsImportID(state *terraform.State) (string, error) {
	res, ok := state.RootModule().Resources["lightdash_results_cache_settings.test"]
	if !ok {
		return "", fmt.Errorf("resource not found in state for import")
	}
	projectUUID := res.Primary.Attributes["project_uuid"]
	if projectUUID == "" {
		return "", fmt.Errorf("project_uuid is missing from state")
	}
	return projectUUID, nil
}
