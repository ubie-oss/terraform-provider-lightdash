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
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// managedBigqueryAttributes are the settings that both the resource state and the data source hold.
var managedBigqueryAttributes = []string{
	"gcp_project",
	"dataset",
	"require_user_credentials",
	"allow_user_credentials",
	"timeout_seconds",
	"priority",
	"maximum_bytes_billed",
}

// checkStateMatchesLightdash compares each managed attribute in state with what the data source reads from the fake Lightdash.
// The key and key ID are not compared, because Lightdash never returns them.
func checkStateMatchesLightdash() resource.TestCheckFunc {
	checks := make([]resource.TestCheckFunc, 0, len(managedBigqueryAttributes))
	for _, attribute := range managedBigqueryAttributes {
		checks = append(checks, resource.TestCheckResourceAttrPair(bqContractResource, attribute, bqDataSourceAddress, attribute))
	}
	return resource.ComposeTestCheckFunc(checks...)
}

// bigqueryStateConfig declares the resource and a data source that reads it back. The data source waits for the resource,
// so it is not read before the connection exists.
func bigqueryStateConfig(f *bigqueryFake, maximumBytesBilled int64) string {
	return fmt.Sprintf(`
provider "lightdash" {
  host  = %q
  token = "contract-test-token"
}

resource "lightdash_project_bigquery_connection" "test" {
  project_uuid             = %q
  gcp_project              = "my-gcp"
  dataset                  = "analytics"
  require_user_credentials = false
  allow_user_credentials   = false
  service_account_key_wo   = %q
  timeout_seconds          = 300
  priority                 = "batch"
  maximum_bytes_billed     = %d
  deletion_protection      = false
}

data "lightdash_project_bigquery_connection" "test" {
  project_uuid = %q
  depends_on   = [lightdash_project_bigquery_connection.test]
}
`, f.url, contractProjectUUID, bigqueryTestKeyJSON, maximumBytesBilled, contractProjectUUID)
}

func TestContractBigqueryConnectionStateMatchesLightdash(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: bigqueryStateConfig(f, 1000000000),
				Check: resource.ComposeTestCheckFunc(
					checkStateMatchesLightdash(),
					resource.TestCheckResourceAttr(bqDataSourceAddress, "maximum_bytes_billed", "1000000000"),
				),
			},
			{
				Config: bigqueryStateConfig(f, 2000000000),
				Check: resource.ComposeTestCheckFunc(
					checkStateMatchesLightdash(),
					resource.TestCheckResourceAttr(bqDataSourceAddress, "maximum_bytes_billed", "2000000000"),
				),
			},
			{
				// Lightdash changes the limit outside Terraform. The next refresh must show the drift as a planned change.
				PreConfig: func() {
					f.mu.Lock()
					defer f.mu.Unlock()
					f.connection["maximumBytesBilled"] = 3000000000
				},
				Config:             bigqueryStateConfig(f, 2000000000),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}
