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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
)

const bqContractResource = "lightdash_project_bigquery_connection.test"

// bigqueryRotatedTestKeyJSON is a second key with its own private_key_id, used to check that a changed key is sent again.
const bigqueryRotatedTestKeyJSON = `{"type":"service_account","private_key_id":"rotated-key-id","client_email":"rotated@my-gcp.iam.gserviceaccount.com","private_key":"fake-rotated"}`

// bigqueryFake stands in for the Lightdash endpoints the resource calls. Like Lightdash, it keeps the saved key
// apart from the connection, never returns it, and keeps it when a PUT omits it. It records the key ID of each key,
// so tests can tell which key was sent.
type bigqueryFake struct {
	mu              sync.Mutex
	url             string
	connection      map[string]any // nil means the project has no warehouse connection
	savedKeyID      string         // key ID of the key Lightdash holds; empty when none
	lastPutKeyID    string         // key ID of the key the last PUT sent; empty when it sent none
	putCount        int
	putSucceeded    bool
	verifyOK        bool
	projectMissing  bool
	failPut         bool
	failGetAfterPut bool
	storeDatasetAs  string // when set, a PUT stores this dataset instead of the requested one
}

func newBigqueryFake(t *testing.T) *bigqueryFake {
	t.Helper()
	f := &bigqueryFake{verifyOK: true}
	server := httptest.NewServer(f.routes())
	t.Cleanup(server.Close)
	f.url = server.URL
	return f
}

func (f *bigqueryFake) routes() http.Handler {
	project := "/api/v1/projects/" + contractProjectUUID
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/org", fixedResult(map[string]any{"organizationUuid": contractOrgUUID, "name": "contract-org"}))
	mux.HandleFunc("GET "+project, f.getProject)
	mux.HandleFunc("POST "+project+"/warehouse/test", f.verify)
	mux.HandleFunc("PUT "+project+"/warehouse-credentials", f.put)
	return mux
}

func (f *bigqueryFake) getProject(w http.ResponseWriter, _ *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.projectMissing {
		writeContractError(w, http.StatusNotFound, "project not found")
		return
	}
	if f.failGetAfterPut && f.putSucceeded {
		writeContractError(w, http.StatusInternalServerError, "temporarily unavailable")
		return
	}
	writeContractOK(w, map[string]any{"warehouseConnection": f.connection})
}

func (f *bigqueryFake) verify(w http.ResponseWriter, r *http.Request) {
	connection := decodeWarehouseConnectionBody(r)
	f.mu.Lock()
	defer f.mu.Unlock()
	_, sendsKey := connection["keyfileContents"]
	ok := f.verifyOK && (sendsKey || f.savedKeyID != "")
	hops := []map[string]any{}
	if !ok {
		hops = append(hops, map[string]any{"stage": "database", "status": "failed", "message": "bad login"})
	}
	writeContractOK(w, map[string]any{"ok": ok, "hops": hops})
}

func (f *bigqueryFake) put(w http.ResponseWriter, r *http.Request) {
	connection := decodeWarehouseConnectionBody(r)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.putCount++
	if f.failPut {
		writeContractError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	f.lastPutKeyID = ""
	if keyfile, sendsKey := connection["keyfileContents"]; sendsKey {
		f.lastPutKeyID = fakeKeyID(keyfile)
		f.savedKeyID = f.lastPutKeyID
	}
	delete(connection, "keyfileContents")
	if f.storeDatasetAs != "" {
		connection["dataset"] = f.storeDatasetAs
	}
	f.connection = connection
	f.putSucceeded = true
	writeContractOK(w, map[string]any{})
}

// fakeKeyID reads a keyfile's key ID the way the provider does, so tests compare keys, not only presence.
func fakeKeyID(keyfile any) string {
	raw, err := json.Marshal(keyfile)
	if err != nil {
		return "unparseable"
	}
	key, err := models.ParseServiceAccountKey(string(raw))
	if err != nil {
		return "invalid"
	}
	return key.KeyID
}

func decodeWarehouseConnectionBody(r *http.Request) map[string]any {
	var body struct {
		WarehouseConnection map[string]any `json:"warehouseConnection"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.WarehouseConnection == nil {
		return map[string]any{}
	}
	return body.WarehouseConnection
}

func (f *bigqueryFake) dropConnection() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connection = nil
	f.savedKeyID = ""
}

func (f *bigqueryFake) checkConnection(check func(connection map[string]any, savedKeyID string) error) resource.TestCheckFunc {
	return func(*terraform.State) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.connection == nil {
			return fmt.Errorf("project has no warehouse connection")
		}
		return check(f.connection, f.savedKeyID)
	}
}

func bigqueryContractConfig(f *bigqueryFake, dataset string) string {
	return bigqueryContractConfigWithKey(f, dataset, bigqueryTestKeyJSON)
}

func bigqueryContractConfigWithKey(f *bigqueryFake, dataset string, keyJSON string) string {
	return fmt.Sprintf(`
provider "lightdash" {
  host  = %q
  token = "contract-test-token"
}

resource "lightdash_project_bigquery_connection" "test" {
  project_uuid             = %q
  gcp_project              = "my-gcp"
  dataset                  = %q
  require_user_credentials = false
  allow_user_credentials   = false
  service_account_key_wo   = %q
  deletion_protection      = false
}
`, f.url, contractProjectUUID, dataset, keyJSON)
}

// contractKeyID returns the key ID the provider computes for a key.
func contractKeyID(t *testing.T, keyJSON string) string {
	t.Helper()
	key, err := models.ParseServiceAccountKey(keyJSON)
	if err != nil {
		t.Fatal(err)
	}
	return key.KeyID
}

// contractPlaceholderKeyID returns the key ID of the placeholder that destroy sends.
func contractPlaceholderKeyID(t *testing.T) string {
	t.Helper()
	raw, err := json.Marshal(models.PlaceholderServiceAccountKeyFields())
	if err != nil {
		t.Fatal(err)
	}
	return contractKeyID(t, string(raw))
}

func TestContractBigqueryConnectionLifecycle(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)
	keyID := contractKeyID(t, bigqueryTestKeyJSON)
	placeholder := contractPlaceholderKeyID(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: f.checkConnection(func(connection map[string]any, savedKeyID string) error {
			if connection["allowUserCredentials"] != false || connection["requireUserCredentials"] != false {
				return fmt.Errorf("destroy must turn off user credential toggles: %v", connection)
			}
			if savedKeyID != placeholder {
				return fmt.Errorf("destroy must replace the saved key with the placeholder, got key ID %q", savedKeyID)
			}
			return nil
		}),
		Steps: []resource.TestStep{
			{
				// Starts without a connection, so the first apply creates it with the key.
				Config: bigqueryContractConfig(f, "analytics"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(bqContractResource, "service_account_key_id", keyID),
					f.checkConnection(func(connection map[string]any, savedKeyID string) error {
						if connection["dataset"] != "analytics" || savedKeyID != keyID || f.lastPutKeyID != keyID {
							return fmt.Errorf("create must send the key with dataset analytics: %v", connection)
						}
						return nil
					}),
				),
			},
			{
				Config: bigqueryContractConfig(f, "analytics_v2"),
				Check: f.checkConnection(func(connection map[string]any, savedKeyID string) error {
					if connection["dataset"] != "analytics_v2" || savedKeyID != keyID || f.lastPutKeyID != "" {
						return fmt.Errorf("dataset update must not resend the key: %v", connection)
					}
					return nil
				}),
			},
			{
				PreConfig: f.dropConnection,
				Config:    bigqueryContractConfig(f, "analytics_v2"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(bqContractResource, "service_account_key_id", keyID),
					f.checkConnection(func(connection map[string]any, savedKeyID string) error {
						if connection["dataset"] != "analytics_v2" || savedKeyID != keyID || f.lastPutKeyID != keyID {
							return fmt.Errorf("recreate must send the key: %v", connection)
						}
						return nil
					}),
				),
			},
		},
	})
}

func TestContractBigqueryConnectionOmittedDatasetAndFlagsUseCreateDefaults(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)
	config := fmt.Sprintf(`
provider "lightdash" {
  host  = %q
  token = "contract-test-token"
}

resource "lightdash_project_bigquery_connection" "test" {
  project_uuid           = %q
  gcp_project            = "my-gcp"
  service_account_key_wo = %q
  deletion_protection    = false
}
`, f.url, contractProjectUUID, bigqueryTestKeyJSON)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(bqContractResource, "dataset", ""),
					resource.TestCheckResourceAttr(bqContractResource, "require_user_credentials", "false"),
					resource.TestCheckResourceAttr(bqContractResource, "allow_user_credentials", "false"),
					f.checkConnection(func(connection map[string]any, _ string) error {
						if connection["dataset"] != "" || connection["requireUserCredentials"] != false || connection["allowUserCredentials"] != false {
							return fmt.Errorf("create must send an empty dataset and both flags false: %v", connection)
						}
						return nil
					}),
				),
			},
		},
	})
}

func TestContractBigqueryConnectionKeyChangeResendsKey(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)
	rotated := contractKeyID(t, bigqueryRotatedTestKeyJSON)
	placeholder := contractPlaceholderKeyID(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: f.checkConnection(func(_ map[string]any, savedKeyID string) error {
			if savedKeyID != placeholder {
				return fmt.Errorf("destroy must replace the saved key with the placeholder, got key ID %q", savedKeyID)
			}
			return nil
		}),
		Steps: []resource.TestStep{
			{
				Config: bigqueryContractConfig(f, "analytics"),
			},
			{
				// The config key changed, so the new key is sent even though no other setting changed.
				Config: bigqueryContractConfigWithKey(f, "analytics", bigqueryRotatedTestKeyJSON),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(bqContractResource, "service_account_key_id", rotated),
					f.checkConnection(func(_ map[string]any, savedKeyID string) error {
						if savedKeyID != rotated || f.lastPutKeyID != rotated {
							return fmt.Errorf("a changed key must be sent: saved=%q sent=%q", savedKeyID, f.lastPutKeyID)
						}
						return nil
					}),
				),
			},
		},
	})
}

func TestContractBigqueryConnectionDestroySucceedsWhenKeyIsRevoked(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: f.checkConnection(func(connection map[string]any, _ string) error {
			if connection["requireUserCredentials"] != false {
				return fmt.Errorf("destroy must write the baseline: %v", connection)
			}
			return nil
		}),
		Steps: []resource.TestStep{
			{
				Config: bigqueryContractConfig(f, "analytics"),
			},
			{
				// The connection test now fails, as it does after the key is revoked. The config stays the same,
				// so this step plans nothing, and the destroy at the end must still succeed.
				PreConfig: func() {
					f.mu.Lock()
					defer f.mu.Unlock()
					f.verifyOK = false
				},
				Config: bigqueryContractConfig(f, "analytics"),
			},
		},
	})
}

func TestContractBigqueryConnectionDestroyKeepsCostLimits(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)
	config := fmt.Sprintf(`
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
  maximum_bytes_billed     = 1000000000
  deletion_protection      = false
}
`, f.url, contractProjectUUID, bigqueryTestKeyJSON)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy: f.checkConnection(func(connection map[string]any, _ string) error {
			if connection["timeoutSeconds"] != float64(300) || connection["priority"] != "batch" || connection["maximumBytesBilled"] != float64(1000000000) {
				return fmt.Errorf("destroy must keep the cost limits: %v", connection)
			}
			return nil
		}),
		Steps: []resource.TestStep{
			{
				Config: config,
			},
		},
	})
}

func TestContractBigqueryConnectionRejectedKeySavesNothing(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)
	f.verifyOK = false

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      bigqueryContractConfig(f, "analytics"),
				ExpectError: regexp.MustCompile(`warehouse\s+connection\s+test\s+failed`),
			},
		},
	})

	f.mu.Lock()
	defer f.mu.Unlock()
	if f.putCount != 0 || f.connection != nil {
		t.Fatalf("a rejected key must not save anything: puts=%d connection=%v", f.putCount, f.connection)
	}
}

func TestContractBigqueryConnectionCreateRefusesExistingConnection(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)
	f.connection = map[string]any{
		"type":               "bigquery",
		"authenticationType": "private_key",
		"project":            "my-gcp",
		"dataset":            "old",
		"location":           "EU",
		"retries":            4,
	}
	f.savedKeyID = "existing-key-id"

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: bigqueryContractConfig(f, "analytics"),
				// Terraform wraps long diagnostics, so the expected phrases allow any whitespace between words.
				ExpectError: regexp.MustCompile(`already\s+has\s+a\s+warehouse\s+connection`),
			},
		},
	})

	f.mu.Lock()
	defer f.mu.Unlock()
	if f.putCount != 0 || f.connection["dataset"] != "old" {
		t.Fatalf("create must not overwrite an existing connection: puts=%d connection=%v", f.putCount, f.connection)
	}
}

func TestContractBigqueryConnectionFailedPutSavesNothing(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)
	f.failPut = true

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      bigqueryContractConfig(f, "analytics"),
				ExpectError: regexp.MustCompile(`Could\s+not\s+save\s+the\s+warehouse\s+connection`),
			},
		},
	})

	f.mu.Lock()
	defer f.mu.Unlock()
	if f.putCount != 1 || f.connection != nil {
		t.Fatalf("a failed PUT must leave the project unchanged: puts=%d connection=%v", f.putCount, f.connection)
	}
}

func TestContractBigqueryConnectionReadBackFailureIsReported(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)
	f.failGetAfterPut = true

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      bigqueryContractConfig(f, "analytics"),
				ExpectError: regexp.MustCompile(`could\s+not\s+read\s+it\s+back`),
			},
		},
	})

	f.mu.Lock()
	defer f.mu.Unlock()
	if f.connection == nil || f.connection["dataset"] != "analytics" {
		t.Fatalf("the PUT succeeded, so the connection must be saved: %v", f.connection)
	}
}

func TestContractBigqueryConnectionMismatchAfterSaveIsReported(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)
	f.storeDatasetAs = "stored_elsewhere"

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      bigqueryContractConfig(f, "analytics"),
				ExpectError: regexp.MustCompile(`does\s+not\s+match\s+the\s+requested\s+settings`),
			},
		},
	})
}

func TestContractBigqueryConnectionMissingProjectDoesNotCreate(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)
	f.projectMissing = true

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      bigqueryContractConfig(f, "analytics"),
				ExpectError: regexp.MustCompile(`Could\s+not\s+read\s+the\s+current\s+warehouse\s+connection`),
			},
		},
	})

	f.mu.Lock()
	defer f.mu.Unlock()
	if f.putCount != 0 {
		t.Fatalf("an unreadable project must not be written: puts=%d", f.putCount)
	}
}

func TestContractBigqueryConnectionImportRequiresConnection(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newBigqueryFake(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:        bigqueryContractConfig(f, "analytics"),
				ResourceName:  bqContractResource,
				ImportState:   true,
				ImportStateId: contractProjectUUID,
				ExpectError:   regexp.MustCompile(`No\s+BigQuery\s+connection\s+to\s+import`),
			},
		},
	})
}
