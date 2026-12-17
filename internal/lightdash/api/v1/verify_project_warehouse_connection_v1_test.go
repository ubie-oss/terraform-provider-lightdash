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
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
)

func TestVerifyProjectWarehouseConnectionV1_failureReturnsError(t *testing.T) {
	client := newWarehouseTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"status":"ok","results":{"ok":false,"hops":[
			{"stage":"database","status":"failed","message":"permission denied on dataset"}]}}`)
	})

	err := VerifyProjectWarehouseConnectionV1(client, whProjectUUID, models.BigqueryConnection{Type: models.WarehouseTypeBigquery})
	if err == nil || !strings.Contains(err.Error(), "permission denied on dataset") {
		t.Fatalf("err = %v, want the failed hop message", err)
	}
}

func TestVerifyProjectWarehouseConnectionV1_successReturnsNil(t *testing.T) {
	client := newWarehouseTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/projects/"+whProjectUUID+"/warehouse/test" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"status":"ok","results":{"ok":true,"hops":[{"stage":"database","status":"ok"}]}}`)
	})

	if err := VerifyProjectWarehouseConnectionV1(client, whProjectUUID, models.BigqueryConnection{Type: models.WarehouseTypeBigquery}); err != nil {
		t.Fatalf("VerifyProjectWarehouseConnectionV1: %v", err)
	}
}
