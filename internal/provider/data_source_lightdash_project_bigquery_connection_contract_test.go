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
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

const bqDataSourceAddress = "data.lightdash_project_bigquery_connection.test"

func bigqueryDataSourceConfig(f *bigqueryFake) string {
	return fmt.Sprintf(`
provider "lightdash" {
  host  = %q
  token = "contract-test-token"
}

data "lightdash_project_bigquery_connection" "test" {
  project_uuid = %q
}
`, f.url, contractProjectUUID)
}

// bigqueryStoredConnection is what Lightdash returns: the key is never included, and per-role and agent limits are stored.
func bigqueryStoredConnection() map[string]any {
	return map[string]any{
		"type":                   "bigquery",
		"authenticationType":     "private_key",
		"project":                "my-gcp",
		"dataset":                "analytics",
		"location":               "US",
		"requireUserCredentials": false,
		"allowUserCredentials":   false,
		"timeoutSeconds":         300,
		"priority":               "batch",
		"maximumBytesBilled":     1000000000,
		"maximumBytesBilledByRole": map[string]any{
			"analyst": 500,
		},
		"agentMaximumBytesBilled": 200,
		"retries":                 2,
	}
}

func TestContractBigqueryConnectionDataSourceReadsManagedSettings(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)
	f.connection = bigqueryStoredConnection()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: bigqueryDataSourceConfig(f),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(bqDataSourceAddress, "id", contractProjectUUID),
					resource.TestCheckResourceAttr(bqDataSourceAddress, "gcp_project", "my-gcp"),
					resource.TestCheckResourceAttr(bqDataSourceAddress, "dataset", "analytics"),
					resource.TestCheckResourceAttr(bqDataSourceAddress, "location", "US"),
					resource.TestCheckResourceAttr(bqDataSourceAddress, "require_user_credentials", "false"),
					resource.TestCheckResourceAttr(bqDataSourceAddress, "allow_user_credentials", "false"),
					resource.TestCheckResourceAttr(bqDataSourceAddress, "timeout_seconds", "300"),
					resource.TestCheckResourceAttr(bqDataSourceAddress, "priority", "batch"),
					resource.TestCheckResourceAttr(bqDataSourceAddress, "maximum_bytes_billed", "1000000000"),
					resource.TestCheckNoResourceAttr(bqDataSourceAddress, "service_account_key_wo"),
					resource.TestCheckNoResourceAttr(bqDataSourceAddress, "service_account_key_id"),
					resource.TestCheckNoResourceAttr(bqDataSourceAddress, "client_email"),
				),
			},
		},
	})
}

func TestContractBigqueryConnectionDataSourceLeavesMissingLimitNull(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)
	connection := bigqueryStoredConnection()
	delete(connection, "maximumBytesBilled")
	f.connection = connection

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: bigqueryDataSourceConfig(f),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(bqDataSourceAddress, "maximum_bytes_billed"),
				),
			},
		},
	})
}

func TestContractBigqueryConnectionDataSourceFailsWithoutConnection(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)
	f.connection = nil

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      bigqueryDataSourceConfig(f),
				ExpectError: regexp.MustCompile(`has\s+no\s+warehouse\s+connection`),
			},
		},
	})
}
