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

package models

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const testServiceAccountKey = `{
  "type":"service_account",
  "project_id": "my-gcp-project",
  "private_key_id": "key-id-1",
  "client_email": "lightdash@my-gcp-project.iam.gserviceaccount.com",
  "private_key": "placeholder-not-a-real-key"
}`

func TestParseServiceAccountKey_accepts(t *testing.T) {
	key, err := ParseServiceAccountKey(testServiceAccountKey)
	if err != nil {
		t.Fatalf("ParseServiceAccountKey: %v", err)
	}
	if key.ClientEmail != "lightdash@my-gcp-project.iam.gserviceaccount.com" {
		t.Fatalf("ClientEmail = %q", key.ClientEmail)
	}
	if key.KeyID != "key-id-1" {
		t.Fatalf("KeyID = %q, want key-id-1", key.KeyID)
	}
}

func TestParseServiceAccountKey_acceptsUnknownFieldsAndKeepsThemRaw(t *testing.T) {
	raw := `{
  "type":"service_account",
  "private_key_id": "key-id-1",
  "client_email": "a@b",
  "private_key": "placeholder",
  "universe_domain": "googleapis.com",
  "future_number": 5,
  "future_object": {"nested": [1, 2]}
}`
	key, err := ParseServiceAccountKey(raw)
	if err != nil {
		t.Fatalf("unknown and non-string fields must not block a save: %v", err)
	}
	if string(key.Fields["future_number"]) != "5" {
		t.Fatalf("future_number = %s, want 5", key.Fields["future_number"])
	}
	if string(key.Fields["future_object"]) != `{"nested": [1, 2]}` {
		t.Fatalf("future_object = %s, want the original JSON", key.Fields["future_object"])
	}
}

func TestParseServiceAccountKey_rejects(t *testing.T) {
	cases := map[string]string{
		"not json":                  `{"type":`,
		"not an object":             `["service_account"]`,
		"wrong type":                `{"type":"authorized_user","private_key_id":"k","client_email":"a@b","private_key":"placeholder"}`,
		"missing type":              `{"private_key_id":"k","client_email":"a@b","private_key":"placeholder"}`,
		"missing client_email":      `{"type":"service_account","private_key_id":"k","private_key":"placeholder"}`,
		"empty private_key":         `{"type":"service_account","private_key_id":"k","client_email":"a@b","private_key":""}`,
		"missing private_key_id":    `{"type":"service_account","client_email":"a@b","private_key":"placeholder"}`,
		"non-string private_key_id": `{"type":"service_account","private_key_id":1,"client_email":"a@b","private_key":"placeholder"}`,
		"empty object":              `{}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseServiceAccountKey(raw); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestParseServiceAccountKey_errorDoesNotEchoKeyValues(t *testing.T) {
	raw := `{"type":"service_account","private_key_id":["SECRET-MATERIAL"],"client_email":"a@b","private_key":"placeholder"}`
	_, err := ParseServiceAccountKey(raw)
	if err == nil {
		t.Fatal("expected error for non-string private_key_id")
	}
	if strings.Contains(err.Error(), "SECRET-MATERIAL") {
		t.Fatalf("error leaks key material: %v", err)
	}
}

func TestBigqueryConnection_WithOverrides_keepsUnmanagedFields(t *testing.T) {
	var remote BigqueryConnection
	if err := json.Unmarshal([]byte(`{
		"type":"bigquery","authenticationType":"private_key","project":"old-project","dataset":"old_dataset",
		"location":"US","executionProject":"exec-project","retries":3,"timeoutSeconds":300,"priority":"batch",
		"maximumBytesBilled":1000
	}`), &remote); err != nil {
		t.Fatal(err)
	}

	got := remote.WithOverrides(BigqueryConnectionOverrides{
		Project:                "new-project",
		Dataset:                ptr("new_dataset"),
		RequireUserCredentials: ptr(true),
	})

	if got.Project != "new-project" || got.Dataset != "new_dataset" || !got.RequireUserCredentials {
		t.Fatalf("managed fields not applied: %+v", got)
	}
	if got.Location == nil || *got.Location != "US" {
		t.Fatalf("nil location must keep remote value, got %v", got.Location)
	}
	if got.TimeoutSeconds == nil || *got.TimeoutSeconds != 300 || got.Priority == nil || *got.Priority != "batch" {
		t.Fatalf("nil timeout/priority must keep remote values: %+v", got)
	}
	body, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["executionProject"] != "exec-project" || decoded["retries"] != float64(3) {
		t.Fatalf("unmanaged advanced fields must be kept: %s", body)
	}
}

func TestBigqueryConnection_WithOverrides_clearsKeyfile(t *testing.T) {
	remote := BigqueryConnection{KeyfileContents: PlaceholderServiceAccountKeyFields()}
	got := remote.WithOverrides(BigqueryConnectionOverrides{Project: "p", Dataset: ptr("d")})
	if got.KeyfileContents != nil {
		t.Fatalf("KeyfileContents = %v, want nil; the key must be set explicitly", got.KeyfileContents)
	}
}

func TestBigqueryConnection_roundTripKeepsPerRoleAndAgentLimits(t *testing.T) {
	stored := `{"type":"bigquery","authenticationType":"private_key","project":"p","dataset":"d",
		"maximumBytesBilled":1000,"maximumBytesBilledByRole":{"analyst":500},"agentMaximumBytesBilled":200}`
	var remote BigqueryConnection
	if err := json.Unmarshal([]byte(stored), &remote); err != nil {
		t.Fatal(err)
	}

	for name, connection := range map[string]BigqueryConnection{
		"save":     remote.WithOverrides(BigqueryConnectionOverrides{Project: "p", Dataset: ptr("d")}),
		"baseline": remote.Baseline(),
	} {
		body, err := json.Marshal(connection)
		if err != nil {
			t.Fatal(err)
		}
		var decoded map[string]any
		if err := json.Unmarshal(body, &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded["agentMaximumBytesBilled"] != float64(200) {
			t.Fatalf("%s must keep agentMaximumBytesBilled, got %s", name, body)
		}
		if roles, ok := decoded["maximumBytesBilledByRole"].(map[string]any); !ok || roles["analyst"] != float64(500) {
			t.Fatalf("%s must keep maximumBytesBilledByRole, got %s", name, body)
		}
	}
}

func TestBigqueryConnection_Baseline_JSON(t *testing.T) {
	var remote BigqueryConnection
	if err := json.Unmarshal([]byte(`{
		"type":"bigquery","authenticationType":"private_key","project":"my-project","dataset":"analytics",
		"location":"EU","requireUserCredentials":true,"allowUserCredentials":true,
		"timeoutSeconds":120,"priority":"interactive","maximumBytesBilled":5000,"retries":2
	}`), &remote); err != nil {
		t.Fatal(err)
	}

	body, err := json.Marshal(remote.Baseline())
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}

	if key, ok := decoded["keyfileContents"].(map[string]any); !ok || key["private_key_id"] != "placeholder" {
		t.Fatalf("baseline must replace the key with the placeholder, got %s", body)
	}
	if decoded["timeoutSeconds"] != float64(120) || decoded["priority"] != "interactive" || decoded["maximumBytesBilled"] != float64(5000) {
		t.Fatalf("baseline must keep the cost limits, got %s", body)
	}
	if decoded["requireUserCredentials"] != false || decoded["allowUserCredentials"] != false {
		t.Fatalf("baseline must turn off user credential toggles, got %s", body)
	}
	if decoded["project"] != "my-project" || decoded["dataset"] != "analytics" || decoded["location"] != "EU" {
		t.Fatalf("baseline must keep project, dataset and location, got %s", body)
	}
	if decoded["retries"] != float64(2) {
		t.Fatalf("baseline must keep unmanaged fields, got %s", body)
	}
}

func TestBigqueryConnection_keepsJSONThatATypedFieldWouldDrop(t *testing.T) {
	raw := `{
		"type":"bigquery","authenticationType":"private_key","project":"p","dataset":"d",
		"retries":null,"maximumBytesBilledByRole":{"analyst":"unlimited"}
	}`
	var connection BigqueryConnection
	if err := json.Unmarshal([]byte(raw), &connection); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(connection.Baseline())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"retries":null`) {
		t.Fatalf("baseline must keep a null unmanaged field, got %s", body)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	roles, ok := decoded["maximumBytesBilledByRole"].(map[string]any)
	if !ok || roles["analyst"] != "unlimited" {
		t.Fatalf("baseline must keep a role limit that is not a number, got %s", body)
	}
}

func TestBigqueryConnection_keepsJSONKeysTheStructDoesNotName(t *testing.T) {
	raw := `{
  "type": "bigquery",
  "authenticationType": "private_key",
  "project": "my-project",
  "dataset": "analytics",
  "workloadIdentityProvider": "projects/1/providers/p",
  "workloadIdentityAudience": "audience-a",
  "someFutureField": {"nested": [1, 2]}
}`
	var connection BigqueryConnection
	if err := json.Unmarshal([]byte(raw), &connection); err != nil {
		t.Fatal(err)
	}

	body, err := json.Marshal(connection.WithOverrides(BigqueryConnectionOverrides{Project: "my-project", Dataset: ptr("analytics")}))
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["workloadIdentityProvider"] != "projects/1/providers/p" || decoded["workloadIdentityAudience"] != "audience-a" {
		t.Fatalf("PUT body must keep workload identity fields, got %s", body)
	}
	future, ok := decoded["someFutureField"].(map[string]any)
	if !ok || len(future) != 1 {
		t.Fatalf("PUT body must keep unknown nested fields, got %s", body)
	}

	baselineBody, err := json.Marshal(connection.Baseline())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(baselineBody), `"someFutureField"`) {
		t.Fatalf("baseline must keep unknown fields, got %s", baselineBody)
	}
}

func TestBigqueryConnection_managedFieldsAreNotDuplicatedAsUnmanaged(t *testing.T) {
	raw := `{"type":"bigquery","authenticationType":"private_key","project":"p","dataset":"d","timeoutSeconds":120}`
	var connection BigqueryConnection
	if err := json.Unmarshal([]byte(raw), &connection); err != nil {
		t.Fatal(err)
	}

	body, err := json.Marshal(connection.Baseline())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(body), "timeoutSeconds") != 1 || !strings.Contains(string(body), `"timeoutSeconds":120`) {
		t.Fatalf("baseline must keep managed timeoutSeconds exactly once, got %s", body)
	}
}

func TestPlaceholderServiceAccountKeyFields_passesKeyParser(t *testing.T) {
	raw, err := json.Marshal(PlaceholderServiceAccountKeyFields())
	if err != nil {
		t.Fatal(err)
	}
	key, err := ParseServiceAccountKey(string(raw))
	if err != nil {
		t.Fatalf("placeholder must parse as a service account key: %v", err)
	}
	if key.ClientEmail == "" || key.KeyID == "" {
		t.Fatal("placeholder must have a client_email and a private_key_id")
	}
}

func TestPlaceholderServiceAccountKeyFields_returnsCopy(t *testing.T) {
	first := PlaceholderServiceAccountKeyFields()
	first["private_key"] = json.RawMessage(`"changed"`)
	if string(PlaceholderServiceAccountKeyFields()["private_key"]) != `"placeholder"` {
		t.Fatal("changing a returned placeholder must not change later calls")
	}
}

func ptr[T any](v T) *T { return &v }

func TestBigqueryConnectionMatchesOverrides(t *testing.T) {
	location := "US"
	timeout := int64(120)
	connection := BigqueryConnection{
		Type:                   WarehouseTypeBigquery,
		AuthenticationType:     BigqueryAuthPrivateKey,
		Project:                "my-gcp",
		Dataset:                "analytics",
		Location:               &location,
		RequireUserCredentials: false,
		AllowUserCredentials:   true,
		TimeoutSeconds:         &timeout,
	}

	tests := []struct {
		name     string
		settings BigqueryConnectionOverrides
		want     bool
	}{
		{
			name:     "managed fields match, nil optionals are not checked",
			settings: BigqueryConnectionOverrides{Project: "my-gcp", Dataset: ptr("analytics"), AllowUserCredentials: ptr(true)},
			want:     true,
		},
		{
			name:     "dataset differs",
			settings: BigqueryConnectionOverrides{Project: "my-gcp", Dataset: ptr("other"), AllowUserCredentials: ptr(true)},
			want:     false,
		},
		{
			name:     "toggle differs",
			settings: BigqueryConnectionOverrides{Project: "my-gcp", Dataset: ptr("analytics"), AllowUserCredentials: ptr(false)},
			want:     false,
		},
		{
			name:     "set location differs",
			settings: BigqueryConnectionOverrides{Project: "my-gcp", Dataset: ptr("analytics"), AllowUserCredentials: ptr(true), Location: ptr("EU")},
			want:     false,
		},
		{
			name:     "set timeout differs",
			settings: BigqueryConnectionOverrides{Project: "my-gcp", Dataset: ptr("analytics"), AllowUserCredentials: ptr(true), TimeoutSeconds: ptr(int64(60))},
			want:     false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := connection.MatchesOverrides(tt.settings); got != tt.want {
				t.Fatalf("MatchesOverrides() = %v, want %v", got, tt.want)
			}
		})
	}

	sso := connection
	sso.AuthenticationType = "sso"
	if sso.MatchesOverrides(BigqueryConnectionOverrides{Project: "my-gcp"}) {
		t.Fatal("a connection that does not use a key must not match, so a save replaces its authentication")
	}
}

func TestBigqueryConnectionWithKeyAuthentication_dropsWorkloadIdentityFields(t *testing.T) {
	var connection BigqueryConnection
	if err := json.Unmarshal([]byte(`{"type":"bigquery","authenticationType":"workload_identity_federation","project":"my-gcp","dataset":"analytics",
		"workloadIdentityProvider":"projects/1/locations/global/workloadIdentityPools/p/providers/x","workloadIdentityAudience":"aud","retries":3}`), &connection); err != nil {
		t.Fatal(err)
	}

	converted := connection.WithKeyAuthentication()
	body, err := json.Marshal(converted)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["authenticationType"] != BigqueryAuthPrivateKey {
		t.Fatalf("authenticationType = %v, want %q", fields["authenticationType"], BigqueryAuthPrivateKey)
	}
	for _, name := range []string{"workloadIdentityProvider", "workloadIdentityAudience"} {
		if _, ok := fields[name]; ok {
			t.Fatalf("%s must be dropped: %s", name, body)
		}
	}
	if fields["retries"] != float64(3) {
		t.Fatalf("other unmanaged fields must be kept: %s", body)
	}

	original, err := json.Marshal(connection)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(original), "workloadIdentityProvider") {
		t.Fatalf("the original connection must not change: %s", original)
	}
}

func TestServiceAccountKeyFields_areHiddenWhenFormattedButSentAsJSON(t *testing.T) {
	const secret = "placeholder-not-a-real-key"
	key, err := ParseServiceAccountKey(testServiceAccountKey)
	if err != nil {
		t.Fatal(err)
	}
	connection := BigqueryConnection{Project: "my-gcp", KeyfileContents: key.Fields}

	for name, value := range map[string]any{
		"fields":             key.Fields,
		"key":                *key,
		"key pointer":        key,
		"connection":         connection,
		"connection pointer": &connection,
	} {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
			got := fmt.Sprintf(verb, value)
			if !strings.Contains(got, "[REDACTED]") {
				t.Errorf("%s with %s must show that the key is redacted: %s", name, verb, got)
			}
		}
	}

	body, err := json.Marshal(connection)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), secret) {
		t.Fatal("the request body must still hold the key")
	}
}
