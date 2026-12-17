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

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/services"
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
	model := &bigqueryConnectionResourceModel{
		GCPProject:             types.StringValue("my-gcp"),
		Dataset:                types.StringValue("analytics"),
		Location:               types.StringNull(),
		RequireUserCredentials: types.BoolValue(false),
		AllowUserCredentials:   types.BoolValue(true),
		TimeoutSeconds:         types.Int64Value(90),
		Priority:               types.StringUnknown(),
		MaximumBytesBilled:     types.Int64Null(),
	}

	withoutKey := buildBigqueryConnectionForSave(&current, model, key, false)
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

	withKey := buildBigqueryConnectionForSave(&current, model, key, true)
	if rawString(t, withKey.KeyfileContents["client_email"]) != key.ClientEmail {
		t.Fatalf("key must be sent when the key ID changes: %v", withKey.KeyfileContents)
	}
}

func TestValidateStringOneOf(t *testing.T) {
	v := ValidateStringOneOf{Values: []string{"interactive", "batch"}}
	cases := []struct {
		name    string
		value   types.String
		wantErr bool
	}{
		{"allowed", types.StringValue("batch"), false},
		{"null is skipped", types.StringNull(), false},
		{"unknown is skipped", types.StringUnknown(), false},
		{"other value", types.StringValue("Batch"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := validator.StringResponse{}
			v.ValidateString(context.Background(), validator.StringRequest{
				Path:        path.Root("priority"),
				ConfigValue: tc.value,
			}, &resp)
			if resp.Diagnostics.HasError() != tc.wantErr {
				t.Fatalf("HasError = %v, want %v: %v", resp.Diagnostics.HasError(), tc.wantErr, resp.Diagnostics)
			}
		})
	}
}

func TestNeedsWarehouseWrite(t *testing.T) {
	location := "US"
	current := &models.BigqueryConnection{
		Project:  "my-gcp",
		Dataset:  "analytics",
		Location: &location,
	}
	matching := models.BigqueryConnectionSettings{
		Project:  "my-gcp",
		Dataset:  "analytics",
		Location: &location,
	}
	changedDataset := matching
	changedDataset.Dataset = "other"

	cases := []struct {
		name       string
		current    *models.BigqueryConnection
		settings   models.BigqueryConnectionSettings
		keyChanged bool
		want       bool
	}{
		{"matching settings and key id", current, matching, false, false},
		{"changed key id", current, matching, true, true},
		{"changed setting", current, changedDataset, false, true},
		{"nil current", nil, matching, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := needsWarehouseWrite(tc.current, tc.settings, tc.keyChanged); got != tc.want {
				t.Fatalf("needsWarehouseWrite = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBuildBigqueryConnectionForSave_nilCurrentStartsFromEmptyConnection(t *testing.T) {
	key, err := models.ParseServiceAccountKey(bigqueryTestKeyJSON)
	if err != nil {
		t.Fatal(err)
	}
	model := &bigqueryConnectionResourceModel{
		GCPProject: types.StringValue("my-gcp"),
		Dataset:    types.StringValue("analytics"),
	}

	connection := buildBigqueryConnectionForSave(nil, model, key, true)

	if connection.Type != models.WarehouseTypeBigquery || connection.AuthenticationType != models.BigqueryAuthPrivateKey {
		t.Fatalf("type/auth = %q/%q, want bigquery/private_key", connection.Type, connection.AuthenticationType)
	}
	if connection.Project != "my-gcp" || connection.Dataset != "analytics" {
		t.Fatalf("project/dataset = %q/%q", connection.Project, connection.Dataset)
	}
	if rawString(t, connection.KeyfileContents["client_email"]) != key.ClientEmail {
		t.Fatal("key must be included when uploadKey is true")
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
	omitted := []*bigqueryConnectionResourceModel{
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
		created := buildBigqueryConnectionForSave(nil, model, key, true)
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

		kept := buildBigqueryConnectionForSave(current, model, key, false)
		if kept.Dataset != "analytics" || !kept.RequireUserCredentials || !kept.AllowUserCredentials {
			t.Fatalf("update must keep stored values: dataset %q require %v allow %v", kept.Dataset, kept.RequireUserCredentials, kept.AllowUserCredentials)
		}
	}

	explicit := &bigqueryConnectionResourceModel{
		GCPProject:             types.StringValue("my-gcp"),
		Dataset:                types.StringValue(""),
		RequireUserCredentials: types.BoolValue(false),
		AllowUserCredentials:   types.BoolValue(false),
	}
	replaced := buildBigqueryConnectionForSave(current, explicit, key, false)
	if replaced.Dataset != "" || replaced.RequireUserCredentials || replaced.AllowUserCredentials {
		t.Fatalf("explicit empty dataset and false flags must replace stored values: dataset %q require %v allow %v", replaced.Dataset, replaced.RequireUserCredentials, replaced.AllowUserCredentials)
	}
}

func TestUpdateSkipRecordsKeyIdentityWhenPlanIsUnknown(t *testing.T) {
	f := newBigqueryFake(t)
	f.mu.Lock()
	f.connection = map[string]any{
		"type":                   "bigquery",
		"authenticationType":     "private_key",
		"project":                "my-gcp",
		"dataset":                "analytics",
		"requireUserCredentials": false,
		"allowUserCredentials":   false,
	}
	f.mu.Unlock()

	host := f.url
	token := "contract-test-token"
	client, err := api.NewClient(&host, &token, nil)
	if err != nil {
		t.Fatal(err)
	}
	connection := &bigqueryConnectionResource{service: services.NewProjectBigqueryConnectionService(client)}

	schemaResp := bigqueryTestSchema(t)
	ctx := context.Background()
	managed := bigqueryConnectionResourceModel{
		ID:                     types.StringValue(contractProjectUUID),
		ProjectUUID:            types.StringValue(contractProjectUUID),
		GCPProject:             types.StringValue("my-gcp"),
		Dataset:                types.StringValue("analytics"),
		Location:               types.StringNull(),
		RequireUserCredentials: types.BoolValue(false),
		AllowUserCredentials:   types.BoolValue(false),
		ServiceAccountKeyWO:    types.StringNull(),
		TimeoutSeconds:         types.Int64Null(),
		Priority:               types.StringNull(),
		MaximumBytesBilled:     types.Int64Null(),
	}
	stateModel := managed
	stateModel.ServiceAccountKeyID = types.StringValue("fake-key-id")
	stateModel.ClientEmail = types.StringValue("lightdash@my-gcp.iam.gserviceaccount.com")
	stateModel.DeletionProtection = types.BoolValue(false)
	planModel := managed
	planModel.ServiceAccountKeyID = types.StringUnknown()
	planModel.ClientEmail = types.StringUnknown()
	planModel.DeletionProtection = types.BoolValue(true)
	configModel := managed
	configModel.ServiceAccountKeyWO = types.StringValue(bigqueryTestKeyJSON)
	configModel.ServiceAccountKeyID = types.StringNull()
	configModel.ClientEmail = types.StringNull()
	configModel.DeletionProtection = types.BoolValue(true)

	state := tfsdk.State{Schema: schemaResp.Schema}
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	configValue := tfsdk.State{Schema: schemaResp.Schema}
	if diags := state.Set(ctx, stateModel); diags.HasError() {
		t.Fatalf("state: %v", diags)
	}
	if diags := plan.Set(ctx, planModel); diags.HasError() {
		t.Fatalf("plan: %v", diags)
	}
	if diags := configValue.Set(ctx, configModel); diags.HasError() {
		t.Fatalf("config: %v", diags)
	}
	config := tfsdk.Config{Raw: configValue.Raw, Schema: schemaResp.Schema}

	resp := resource.UpdateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	connection.Update(ctx, resource.UpdateRequest{Config: config, Plan: plan, State: state}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("Update: %v", resp.Diagnostics)
	}

	f.mu.Lock()
	puts := f.putCount
	f.mu.Unlock()
	if puts != 0 {
		t.Fatalf("skip path must not save the connection, put count %d", puts)
	}

	var got bigqueryConnectionResourceModel
	if diags := resp.State.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.ServiceAccountKeyID.IsUnknown() || got.ServiceAccountKeyID.ValueString() != "fake-key-id" {
		t.Fatalf("service_account_key_id = %#v", got.ServiceAccountKeyID)
	}
	if got.ClientEmail.IsUnknown() || got.ClientEmail.ValueString() != "lightdash@my-gcp.iam.gserviceaccount.com" {
		t.Fatalf("client_email = %#v", got.ClientEmail)
	}
	if !got.DeletionProtection.ValueBool() {
		t.Fatal("deletion_protection must be the planned value")
	}
}
