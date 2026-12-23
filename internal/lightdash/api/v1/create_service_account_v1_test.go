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

func TestCreateServiceAccountV1RequestJSON(t *testing.T) {
	expiresAt := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		request CreateServiceAccountV1Request
		want    string
	}{
		"never expires with a custom role": {
			request: CreateServiceAccountV1Request{Description: "mcp", RoleUUID: "role-1"},
			want:    `{"description":"mcp","expiresAt":null,"roleUuid":"role-1"}`,
		},
		"project grants": {
			request: CreateServiceAccountV1Request{
				Description: "bot",
				ExpiresAt:   &expiresAt,
				Scopes:      []string{"system:member"},
				ProjectAccess: []ServiceAccountProjectAccessV1{
					{ProjectUUID: "p1", Role: "viewer"},
					{ProjectUUID: "p2", RoleUUID: "role-2"},
				},
			},
			want: `{"description":"bot","expiresAt":"2027-01-01T00:00:00Z","scopes":["system:member"],"projectAccess":[{"projectUuid":"p1","role":"viewer"},{"projectUuid":"p2","roleUuid":"role-2"}]}`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			raw, err := json.Marshal(tc.request)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(raw) != tc.want {
				t.Errorf("got %s, want %s", raw, tc.want)
			}
		})
	}
}
