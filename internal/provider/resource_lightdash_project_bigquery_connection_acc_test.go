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
)

// The test framework destroys the project.
func TestAccProjectBigqueryConnectionResource_rejectsDummyKey(t *testing.T) {
	skipUnlessProjectAcceptance(t)

	providerConfig, err := getProviderConfig()
	if err != nil {
		t.Fatalf("Failed to get providerConfig: %v", err)
	}
	projectConfig, err := ReadAccTestResource([]string{"resources", "lightdash_project_bigquery_connection", "010_project.tf"})
	if err != nil {
		t.Fatalf("Failed to get project config: %v", err)
	}
	connectionConfig, err := ReadAccTestResource([]string{"resources", "lightdash_project_bigquery_connection", "020_connection_dummy_key.tf"})
	if err != nil {
		t.Fatalf("Failed to get connection config: %v", err)
	}
	dataConfig, err := ReadAccTestResource([]string{"resources", "lightdash_project_bigquery_connection", "050_data.tf"})
	if err != nil {
		t.Fatalf("Failed to get data config: %v", err)
	}

	// The data source fails when the project has no connection, so an error here means Lightdash saved nothing.
	noConnection := regexp.MustCompile(`has\s+no\s+warehouse\s+connection`)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      providerConfig + projectConfig + dataConfig,
				ExpectError: noConnection,
			},
			{
				Config:      providerConfig + projectConfig + connectionConfig,
				ExpectError: regexp.MustCompile(`warehouse\s+connection\s+test\s+failed`),
			},
			{
				// Runs while the project still exists, before the framework destroys it.
				Config:      providerConfig + projectConfig + dataConfig,
				ExpectError: noConnection,
			},
		},
	})
}
