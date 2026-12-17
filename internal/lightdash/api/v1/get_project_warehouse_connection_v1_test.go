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

package v1

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
)

const whProjectUUID = "22222222-2222-4222-8222-222222222222"

func newWarehouseTestClient(t *testing.T, handler http.HandlerFunc) *api.Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	host := server.URL
	token := "test-token"
	client, err := api.NewClient(&host, &token, nil)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return client
}

func TestGetProjectWarehouseConnectionV1_bigquery(t *testing.T) {
	client := newWarehouseTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/projects/"+whProjectUUID {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"status":"ok","results":{"projectUuid":"`+whProjectUUID+`","warehouseConnection":{
			"type":"bigquery","authenticationType":"private_key","project":"my-gcp","dataset":"analytics",
			"location":"US","requireUserCredentials":false,"allowUserCredentials":true,"timeoutSeconds":120,"priority":"batch"}}}`)
	})

	connection, err := GetProjectWarehouseConnectionV1(client, whProjectUUID)
	if err != nil {
		t.Fatalf("GetProjectWarehouseConnectionV1: %v", err)
	}
	if connection.Project != "my-gcp" || connection.Dataset != "analytics" || !connection.AllowUserCredentials {
		t.Fatalf("connection = %+v", connection)
	}
	if connection.Location == nil || *connection.Location != "US" || connection.TimeoutSeconds == nil || *connection.TimeoutSeconds != 120 {
		t.Fatalf("optional fields not decoded: %+v", connection)
	}
}

func TestGetProjectWarehouseConnectionV1_rejectsOtherWarehouse(t *testing.T) {
	client := newWarehouseTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"status":"ok","results":{"warehouseConnection":{"type":"snowflake","account":"acc"}}}`)
	})

	if _, err := GetProjectWarehouseConnectionV1(client, whProjectUUID); err == nil {
		t.Fatal("expected error for a non-BigQuery warehouse")
	}
}

func TestGetProjectWarehouseConnectionV1_missingConnectionReturnsSentinel(t *testing.T) {
	client := newWarehouseTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"status":"ok","results":{"warehouseConnection":null}}`)
	})

	_, err := GetProjectWarehouseConnectionV1(client, whProjectUUID)
	if !errors.Is(err, ErrNoWarehouseConnection) {
		t.Fatalf("err = %v, want ErrNoWarehouseConnection", err)
	}
}

func TestGetProjectWarehouseConnectionV1_rejectsNonKeyAuthentication(t *testing.T) {
	for _, authType := range []string{"sso", "adc", "workload_identity_federation"} {
		t.Run(authType, func(t *testing.T) {
			client := newWarehouseTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, `{"status":"ok","results":{"warehouseConnection":{"type":"bigquery","authenticationType":"`+authType+`","project":"my-gcp","dataset":"analytics"}}}`)
			})

			if _, err := GetProjectWarehouseConnectionV1(client, whProjectUUID); err == nil {
				t.Fatalf("expected error for %s authentication, so a save cannot replace it with a key", authType)
			}
		})
	}
}

func TestGetProjectWarehouseConnectionV1_rejectsOrganizationCredentials(t *testing.T) {
	host := "https://lightdash.test"
	token := "test-token"
	client, err := api.NewClient(&host, &token, nil)
	if err != nil {
		t.Fatal(err)
	}
	client.HTTPClient.Transport = cannedResponse(`{"status":"ok","results":{"organizationWarehouseCredentialsUuid":"org-credentials-uuid",
		"warehouseConnection":{"type":"bigquery","authenticationType":"private_key","project":"my-gcp","dataset":"analytics"}}}`)

	_, err = GetProjectWarehouseConnectionV1(client, whProjectUUID)
	if err == nil || !strings.Contains(err.Error(), "organization warehouse credentials") {
		t.Fatalf("err = %v, want an error about organization warehouse credentials", err)
	}
}

// cannedResponse answers every request with the same body, without a local port.
type cannedResponse string

func (c cannedResponse) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(c)))}, nil
}
