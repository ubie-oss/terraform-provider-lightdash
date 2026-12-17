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
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
)

func TestUpdateProjectWarehouseCredentialsV1_omitsKeyWhenNil(t *testing.T) {
	var body map[string]map[string]any
	client := newWarehouseTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/api/v1/projects/"+whProjectUUID+"/warehouse-credentials" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = io.WriteString(w, `{"status":"ok"}`)
	})

	err := UpdateProjectWarehouseCredentialsV1(client, whProjectUUID, models.BigqueryConnection{
		Type:    models.WarehouseTypeBigquery,
		Project: "my-gcp",
		Dataset: "analytics",
	})
	if err != nil {
		t.Fatalf("UpdateProjectWarehouseCredentialsV1: %v", err)
	}
	connection, ok := body["warehouseConnection"]
	if !ok {
		t.Fatalf("body has no warehouseConnection: %v", body)
	}
	if _, ok := connection["keyfileContents"]; ok {
		t.Fatalf("keyfileContents must be omitted when nil, got %v", connection)
	}
}

func TestUpdateProjectWarehouseCredentialsV1_sendsKeyWhenSet(t *testing.T) {
	var body map[string]map[string]any
	client := newWarehouseTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		_, _ = io.WriteString(w, `{"status":"ok"}`)
	})

	err := UpdateProjectWarehouseCredentialsV1(client, whProjectUUID, models.BigqueryConnection{
		Type:            models.WarehouseTypeBigquery,
		KeyfileContents: map[string]json.RawMessage{"type": json.RawMessage(`"service_account"`), "client_email": json.RawMessage(`"a@b"`)},
	})
	if err != nil {
		t.Fatalf("UpdateProjectWarehouseCredentialsV1: %v", err)
	}
	keyfile, ok := body["warehouseConnection"]["keyfileContents"].(map[string]any)
	if !ok || keyfile["client_email"] != "a@b" {
		t.Fatalf("keyfileContents not sent: %v", body)
	}
}

func TestUpdateProjectWarehouseCredentialsV1_notOkStatusReturnsError(t *testing.T) {
	client := newWarehouseTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"status":"error"}`)
	})

	err := UpdateProjectWarehouseCredentialsV1(client, whProjectUUID, models.BigqueryConnection{Type: models.WarehouseTypeBigquery})
	if err == nil {
		t.Fatal("expected error for a non-ok status")
	}
}
