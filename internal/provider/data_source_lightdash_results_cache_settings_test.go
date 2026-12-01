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
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
)

func TestApplyResultsCacheSettingsDataSourceNullTTL(t *testing.T) {
	state := resultsCacheSettingsDataSourceModel{}
	applyResultsCacheSettingsDataSource(&state, &models.ResultsCacheSettings{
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
	if state.CacheEnabled.ValueBool() || state.InstanceDefaultTTLSeconds.ValueInt64() != 86400 {
		t.Fatalf("unexpected settings: %+v", state)
	}
}

func TestApplyResultsCacheSettingsDataSourceCopiesForcedEnabled(t *testing.T) {
	ttl := int64(3600)
	state := resultsCacheSettingsDataSourceModel{}
	applyResultsCacheSettingsDataSource(&state, &models.ResultsCacheSettings{
		ProjectUUID:               "project-1",
		CacheEnabled:              false,
		CacheTtlSeconds:           &ttl,
		CacheEnabledSetByInstance: true,
		InstanceDefaultTtlSeconds: 86400,
	})
	if state.CacheEnabled.ValueBool() || !state.CacheEnabledSetByInstance.ValueBool() {
		t.Fatalf("data source should copy the API flag when the instance forces caching, got %+v", state)
	}
	if state.CacheTTLSeconds.ValueInt64() != 3600 {
		t.Fatalf("expected TTL 3600, got %s", state.CacheTTLSeconds)
	}
}

func TestAccResultsCacheSettingsDataSource(t *testing.T) {
	if !isIntegrationTestMode() {
		t.Skip("Skipping acceptance test for data_source_lightdash_results_cache_settings")
	}

	providerConfig, err := getProviderConfig()
	if err != nil {
		t.Fatalf("Failed to get providerConfig: %v", err)
	}
	dataSourceConfig, err := ReadAccTestResource([]string{"data_sources", "lightdash_results_cache_settings", "data", "01_data.tf"})
	if err != nil {
		t.Fatalf("Failed to get data source config: %v", err)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + dataSourceConfig,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.lightdash_results_cache_settings.test", "id"),
					resource.TestCheckResourceAttrSet("data.lightdash_results_cache_settings.test", "project_uuid"),
					resource.TestCheckResourceAttrSet("data.lightdash_results_cache_settings.test", "cache_enabled"),
					resource.TestCheckResourceAttrSet("data.lightdash_results_cache_settings.test", "cache_enabled_set_by_instance"),
					resource.TestCheckResourceAttrSet("data.lightdash_results_cache_settings.test", "instance_default_ttl_seconds"),
				),
			},
		},
	})
}
