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
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
)

const bigqueryTestKeyJSON = `{"type":"service_account","private_key_id":"fake-key-id","client_email":"lightdash@my-gcp.iam.gserviceaccount.com","private_key":"fake"}`

// rawString decodes a JSON string value from a key file field.
func rawString(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("value %s is not a string: %v", raw, err)
	}
	return value
}

func bigqueryTestSchema(t *testing.T) resource.SchemaResponse {
	t.Helper()
	ctx := context.Background()
	resp := resource.SchemaResponse{}
	NewProjectBigqueryConnectionResource().Schema(ctx, resource.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Schema: %v", resp.Diagnostics)
	}
	return resp
}

func TestProjectBigqueryConnectionSchema_isValid(t *testing.T) {
	resp := bigqueryTestSchema(t)
	if diags := resp.Schema.ValidateImplementation(context.Background()); diags.HasError() {
		t.Fatalf("ValidateImplementation: %v", diags)
	}
}

func TestProjectBigqueryConnectionSchema_keyIsWriteOnlyAndSensitive(t *testing.T) {
	resp := bigqueryTestSchema(t)
	attribute, ok := resp.Schema.Attributes[bigqueryServiceAccountKeyAttr]
	if !ok {
		t.Fatalf("missing attribute %q", bigqueryServiceAccountKeyAttr)
	}
	stringAttribute, ok := attribute.(schema.StringAttribute)
	if !ok {
		t.Fatalf("attribute %q is not a string attribute", bigqueryServiceAccountKeyAttr)
	}
	if !stringAttribute.WriteOnly || !stringAttribute.Sensitive {
		t.Fatal("service account key must be write-only and sensitive")
	}
}

func TestUpgradeBigqueryConnectionStateV0DropsRetiredKey(t *testing.T) {
	schemaResp := bigqueryTestSchema(t)
	if schemaResp.Schema.Version != 1 {
		t.Fatalf("schema version = %d", schemaResp.Schema.Version)
	}
	if _, ok := (&bigqueryConnectionResource{}).UpgradeState(context.Background())[0]; !ok {
		t.Fatal("missing version 0 state upgrade")
	}

	prior := []byte(`{
		"id": "11111111-1111-1111-1111-111111111111",
		"project_uuid": "11111111-1111-1111-1111-111111111111",
		"gcp_project": "my-gcp",
		"dataset": "analytics",
		"location": "US",
		"require_user_credentials": false,
		"allow_user_credentials": false,
		"service_account_key_wo": null,
		"service_account_key_id": "fake-key-id",
		"client_email": "lightdash@my-gcp.iam.gserviceaccount.com",
		"timeout_seconds": 300,
		"priority": "batch",
		"maximum_bytes_billed": 1000000000,
		"deletion_protection": true
	}`)

	resp := resource.UpgradeStateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	upgradeBigqueryConnectionStateV0(context.Background(), resource.UpgradeStateRequest{
		RawState: &tfprotov6.RawState{JSON: prior},
	}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}

	var model bigqueryConnectionResourceModel
	if diags := resp.State.Get(context.Background(), &model); diags.HasError() {
		t.Fatal(diags)
	}
	if model.ServiceAccountKeyID.ValueString() != "fake-key-id" || model.GCPProject.ValueString() != "my-gcp" || !model.DeletionProtection.ValueBool() {
		t.Fatalf("upgraded model = %+v", model)
	}
	if !model.ServiceAccountKey.IsNull() {
		t.Fatal("upgraded state must not store the service account key")
	}
}

func TestBuildBigqueryConnectionForSave_keyOnlyWhenUploading(t *testing.T) {
	key, err := models.ParseServiceAccountKey(bigqueryTestKeyJSON)
	if err != nil {
		t.Fatal(err)
	}
	var current models.BigqueryConnection
	if err := json.Unmarshal([]byte(`{
		"type":"bigquery","authenticationType":"private_key","project":"old","dataset":"old_dataset","retries":4
	}`), &current); err != nil {
		t.Fatal(err)
	}
	model := &bigqueryConnectionSettingsModel{
		GCPProject:             types.StringValue("my-gcp"),
		Dataset:                types.StringValue("analytics"),
		Location:               types.StringNull(),
		RequireUserCredentials: types.BoolValue(false),
		AllowUserCredentials:   types.BoolValue(true),
		TimeoutSeconds:         types.Int64Value(90),
		Priority:               types.StringUnknown(),
		MaximumBytesBilled:     types.Int64Null(),
	}

	withoutKey := buildBigqueryConnectionForSave(&current, model.overrides(), nil)
	if withoutKey.KeyfileContents != nil {
		t.Fatalf("key must not be sent when the key ID is unchanged: %v", withoutKey.KeyfileContents)
	}
	if withoutKey.Project != "my-gcp" || withoutKey.Dataset != "analytics" || !withoutKey.AllowUserCredentials {
		t.Fatalf("managed settings not applied: %+v", withoutKey)
	}
	kept, err := json.Marshal(withoutKey)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(kept), `"retries":4`) {
		t.Fatalf("unmanaged fields must be kept: %s", kept)
	}
	if withoutKey.TimeoutSeconds == nil || *withoutKey.TimeoutSeconds != 90 || withoutKey.Priority != nil {
		t.Fatalf("timeout must be applied and unknown priority must be skipped: %+v", withoutKey)
	}

	withKey := buildBigqueryConnectionForSave(&current, model.overrides(), key)
	if rawString(t, withKey.KeyfileContents["client_email"]) != key.ClientEmail {
		t.Fatalf("key must be sent when the key ID changes: %v", withKey.KeyfileContents)
	}
}

func TestBuildBigqueryConnectionForSave_nilCurrentStartsFromEmptyConnection(t *testing.T) {
	key, err := models.ParseServiceAccountKey(bigqueryTestKeyJSON)
	if err != nil {
		t.Fatal(err)
	}
	model := &bigqueryConnectionSettingsModel{
		GCPProject: types.StringValue("my-gcp"),
		Dataset:    types.StringValue("analytics"),
	}

	connection := buildBigqueryConnectionForSave(nil, model.overrides(), key)

	if connection.Type != models.WarehouseTypeBigquery || connection.AuthenticationType != models.BigqueryAuthPrivateKey {
		t.Fatalf("type/auth = %q/%q, want bigquery/private_key", connection.Type, connection.AuthenticationType)
	}
	if connection.Project != "my-gcp" || connection.Dataset != "analytics" {
		t.Fatalf("project/dataset = %q/%q", connection.Project, connection.Dataset)
	}
	if rawString(t, connection.KeyfileContents["client_email"]) != key.ClientEmail {
		t.Fatal("key must be included when it is uploaded")
	}
}

func TestBuildBigqueryConnectionForSave_omittedDatasetAndCredentialFlags(t *testing.T) {
	key, err := models.ParseServiceAccountKey(bigqueryTestKeyJSON)
	if err != nil {
		t.Fatal(err)
	}
	current := &models.BigqueryConnection{
		Project:                "my-gcp",
		Dataset:                "analytics",
		RequireUserCredentials: true,
		AllowUserCredentials:   true,
	}
	omitted := []*bigqueryConnectionSettingsModel{
		{
			GCPProject:             types.StringValue("my-gcp"),
			Dataset:                types.StringNull(),
			RequireUserCredentials: types.BoolNull(),
			AllowUserCredentials:   types.BoolNull(),
		},
		{
			GCPProject:             types.StringValue("my-gcp"),
			Dataset:                types.StringUnknown(),
			RequireUserCredentials: types.BoolUnknown(),
			AllowUserCredentials:   types.BoolUnknown(),
		},
	}
	for _, model := range omitted {
		created := buildBigqueryConnectionForSave(nil, model.overrides(), key)
		if created.Dataset != "" || created.RequireUserCredentials || created.AllowUserCredentials {
			t.Fatalf("create defaults = dataset %q require %v allow %v", created.Dataset, created.RequireUserCredentials, created.AllowUserCredentials)
		}
		body, err := json.Marshal(created)
		if err != nil {
			t.Fatal(err)
		}
		encoded := string(body)
		if !strings.Contains(encoded, `"dataset":""`) || !strings.Contains(encoded, `"requireUserCredentials":false`) || !strings.Contains(encoded, `"allowUserCredentials":false`) {
			t.Fatalf("create body must send the defaults: %s", encoded)
		}

		kept := buildBigqueryConnectionForSave(current, model.overrides(), nil)
		if kept.Dataset != "analytics" || !kept.RequireUserCredentials || !kept.AllowUserCredentials {
			t.Fatalf("update must keep stored values: dataset %q require %v allow %v", kept.Dataset, kept.RequireUserCredentials, kept.AllowUserCredentials)
		}
	}

	explicit := &bigqueryConnectionSettingsModel{
		GCPProject:             types.StringValue("my-gcp"),
		Dataset:                types.StringValue(""),
		RequireUserCredentials: types.BoolValue(false),
		AllowUserCredentials:   types.BoolValue(false),
	}
	replaced := buildBigqueryConnectionForSave(current, explicit.overrides(), nil)
	if replaced.Dataset != "" || replaced.RequireUserCredentials || replaced.AllowUserCredentials {
		t.Fatalf("explicit empty dataset and false flags must replace stored values: dataset %q require %v allow %v", replaced.Dataset, replaced.RequireUserCredentials, replaced.AllowUserCredentials)
	}
}
