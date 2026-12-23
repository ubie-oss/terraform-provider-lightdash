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
	"testing"
	"time"
)

func TestListServiceAccountsV1ResponseJSON(t *testing.T) {
	body := `{"status":"ok","results":[{"uuid":"sa-1","organizationUuid":"org-1","userUuid":"user-1","description":"mcp","expiresAt":"2027-01-01T00:00:00.000Z","scopes":[],"roleUuid":"role-1","projectAccessCount":0,"createdBy":null}]}`
	var response listServiceAccountsV1Response
	if err := json.Unmarshal([]byte(body), &response); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	account := response.Results[0]
	if !account.ExpiresAt.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) || *account.RoleUUID != "role-1" || account.Token != "" {
		t.Errorf("unexpected account %+v", account)
	}
}
