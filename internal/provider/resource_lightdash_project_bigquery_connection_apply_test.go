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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/services"
)

// These tests call Create, Update, and Delete directly, with plans that Terraform config alone cannot produce on demand.

// handlerTransport serves requests from a handler in memory, so a test needs no local port.
type handlerTransport struct{ handler http.Handler }

func (h handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	h.handler.ServeHTTP(recorder, req)
	return recorder.Result(), nil
}

// newBigqueryApplyResource returns a resource configured with its own client, as one Terraform run would have.
func newBigqueryApplyResource(t *testing.T, f *bigqueryFake) *bigqueryConnectionResource {
	t.Helper()
	host := "https://lightdash.test"
	token := "contract-test-token"
	client, err := api.NewClient(&host, &token, nil)
	if err != nil {
		t.Fatal(err)
	}
	client.HTTPClient.Transport = handlerTransport{handler: f.routes()}
	return &bigqueryConnectionResource{service: services.NewProjectBigqueryConnectionService(client)}
}

func bigqueryApplyModel() bigqueryConnectionResourceModel {
	return bigqueryConnectionResourceModel{
		bigqueryConnectionSettingsModel: bigqueryConnectionSettingsModel{
			GCPProject:             types.StringValue("my-gcp"),
			Dataset:                types.StringValue("analytics"),
			Location:               types.StringValue("US"),
			RequireUserCredentials: types.BoolValue(false),
			AllowUserCredentials:   types.BoolValue(false),
			TimeoutSeconds:         types.Int64Value(300),
			Priority:               types.StringValue("batch"),
			MaximumBytesBilled:     types.Int64Value(1000000000),
		},
		ID:                  types.StringValue(contractProjectUUID),
		ProjectUUID:         types.StringValue(contractProjectUUID),
		ServiceAccountKeyID: types.StringValue("fake-key-id"),
		ClientEmail:         types.StringValue("lightdash@my-gcp.iam.gserviceaccount.com"),
		DeletionProtection:  types.BoolValue(false),
	}
}

func bigqueryRaw(t *testing.T, model bigqueryConnectionResourceModel) tfsdk.State {
	t.Helper()
	state := tfsdk.State{Schema: bigqueryTestSchema(t).Schema}
	if diags := state.Set(context.Background(), model); diags.HasError() {
		t.Fatal(diags)
	}
	return state
}

func bigqueryKeyConfig(t *testing.T, keyJSON string) tfsdk.Config {
	t.Helper()
	model := bigqueryApplyModel()
	model.ServiceAccountKeyWO = types.StringValue(keyJSON)
	state := bigqueryRaw(t, model)
	return tfsdk.Config(state)
}

func createBigquery(t *testing.T, r *bigqueryConnectionResource, plan bigqueryConnectionResourceModel, keyJSON string) (tfsdk.State, diag.Diagnostics) {
	t.Helper()
	planned := bigqueryRaw(t, plan)
	resp := resource.CreateResponse{State: tfsdk.State{Schema: planned.Schema}}
	r.Create(context.Background(), resource.CreateRequest{Config: bigqueryKeyConfig(t, keyJSON), Plan: tfsdk.Plan(planned)}, &resp)
	return resp.State, resp.Diagnostics
}

func updateBigquery(t *testing.T, r *bigqueryConnectionResource, plan bigqueryConnectionResourceModel, keyJSON string) (tfsdk.State, diag.Diagnostics) {
	t.Helper()
	planned := bigqueryRaw(t, plan)
	resp := resource.UpdateResponse{State: tfsdk.State{Schema: planned.Schema}}
	r.Update(context.Background(), resource.UpdateRequest{
		Config: bigqueryKeyConfig(t, keyJSON),
		Plan:   tfsdk.Plan(planned),
		State:  bigqueryRaw(t, bigqueryApplyModel()),
	}, &resp)
	return resp.State, resp.Diagnostics
}

func deleteBigquery(t *testing.T, r *bigqueryConnectionResource) diag.Diagnostics {
	t.Helper()
	state := bigqueryRaw(t, bigqueryApplyModel())
	resp := resource.DeleteResponse{State: state}
	r.Delete(context.Background(), resource.DeleteRequest{State: state}, &resp)
	return resp.Diagnostics
}

func diagnosticsContain(diags diag.Diagnostics, text string) bool {
	for _, d := range diags {
		if strings.Contains(d.Summary()+"\n"+d.Detail(), text) {
			return true
		}
	}
	return false
}

func TestBigqueryApplyRefusesKeyChangedSincePlan(t *testing.T) {
	apply := map[string]func(*testing.T, *bigqueryConnectionResource, bigqueryConnectionResourceModel, string) (tfsdk.State, diag.Diagnostics){
		"create": createBigquery,
		"update": updateBigquery,
	}
	for name, run := range apply {
		t.Run(name, func(t *testing.T) {
			f := &bigqueryFake{verifyOK: true}
			if name == "update" {
				f.connection = bigqueryStoredConnection()
				f.savedKeyID = "fake-key-id"
			}
			_, diags := run(t, newBigqueryApplyResource(t, f), bigqueryApplyModel(), bigqueryRotatedTestKeyJSON)
			if !diags.HasError() || !diagnosticsContain(diags, "changed after the plan") {
				t.Fatalf("want an error about the changed key, got %v", diags)
			}
			if f.putCount != 0 {
				t.Fatalf("a key that differs from the plan must not be saved, puts = %d", f.putCount)
			}
		})
	}
}

func TestBigqueryUpdateAcceptsKeyUnknownDuringPlan(t *testing.T) {
	f := &bigqueryFake{verifyOK: true, connection: bigqueryStoredConnection(), savedKeyID: "fake-key-id"}
	plan := bigqueryApplyModel()
	plan.ServiceAccountKeyID = types.StringUnknown()
	plan.ClientEmail = types.StringUnknown()

	_, diags := updateBigquery(t, newBigqueryApplyResource(t, f), plan, bigqueryRotatedTestKeyJSON)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if f.savedKeyID != "rotated-key-id" {
		t.Fatalf("saved key = %q, want the rotated key", f.savedKeyID)
	}
}

func TestBigqueryUpdateSkipStoresOnlyKnownValues(t *testing.T) {
	f := &bigqueryFake{verifyOK: true, connection: bigqueryStoredConnection(), savedKeyID: "fake-key-id"}
	delete(f.connection, "priority") // Lightdash leaves out a setting that is not set.
	plan := bigqueryApplyModel()
	plan.Dataset = types.StringUnknown()
	plan.Location = types.StringUnknown()
	plan.RequireUserCredentials = types.BoolUnknown()
	plan.AllowUserCredentials = types.BoolUnknown()
	plan.TimeoutSeconds = types.Int64Unknown()
	plan.Priority = types.StringUnknown()
	plan.MaximumBytesBilled = types.Int64Unknown()
	plan.ServiceAccountKeyID = types.StringUnknown()
	plan.ClientEmail = types.StringUnknown()
	plan.DeletionProtection = types.BoolValue(true)

	state, diags := updateBigquery(t, newBigqueryApplyResource(t, f), plan, bigqueryTestKeyJSON)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if f.putCount != 0 {
		t.Fatalf("matching settings must not be saved again, puts = %d", f.putCount)
	}
	if !state.Raw.IsFullyKnown() {
		t.Fatalf("state holds unknown values: %s", state.Raw)
	}
	var got bigqueryConnectionResourceModel
	if diags := state.Get(context.Background(), &got); diags.HasError() {
		t.Fatal(diags)
	}
	want := bigqueryApplyModel()
	want.Priority = types.StringNull()
	want.DeletionProtection = types.BoolValue(true)
	if got != want {
		t.Fatalf("state = %+v, want the stored settings, the key identity, and the planned deletion_protection: %+v", got, want)
	}
}

func TestBigqueryReplaceRestoresConnectionAndKeepsUnmanagedFields(t *testing.T) {
	f := &bigqueryFake{verifyOK: true, connection: bigqueryStoredConnection(), savedKeyID: "fake-key-id"}
	r := newBigqueryApplyResource(t, f)
	if diags := deleteBigquery(t, r); diags.HasError() {
		t.Fatal(diags)
	}
	if f.savedKeyID != "placeholder" {
		t.Fatalf("delete must save the placeholder key, got %q", f.savedKeyID)
	}

	plan := bigqueryApplyModel()
	plan.ID = types.StringUnknown()
	plan.MaximumBytesBilled = types.Int64Unknown()
	state, diags := createBigquery(t, r, plan, bigqueryTestKeyJSON)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if f.savedKeyID != "fake-key-id" || f.connection["retries"] != float64(2) || f.connection["maximumBytesBilled"] != float64(1000000000) {
		t.Fatalf("replace must restore the key and keep other settings: key %q connection %v", f.savedKeyID, f.connection)
	}
	if !state.Raw.IsFullyKnown() {
		t.Fatalf("state holds unknown values: %s", state.Raw)
	}
}

func TestBigqueryCreateInLaterRunRefusesResetConnection(t *testing.T) {
	f := &bigqueryFake{verifyOK: true, connection: bigqueryStoredConnection(), savedKeyID: "fake-key-id"}
	diags := deleteBigquery(t, newBigqueryApplyResource(t, f))
	if diags.HasError() || !diagnosticsContain(diags, "terraform import") {
		t.Fatalf("destroy must warn that an import is needed: %v", diags)
	}

	_, diags = createBigquery(t, newBigqueryApplyResource(t, f), bigqueryApplyModel(), bigqueryTestKeyJSON)
	if !diagnosticsContain(diags, "already exists") {
		t.Fatalf("a later run must not adopt the connection, got %v", diags)
	}
}

func TestBigqueryReplaceWithRejectedKeySaysToImport(t *testing.T) {
	f := &bigqueryFake{verifyOK: true, connection: bigqueryStoredConnection(), savedKeyID: "fake-key-id"}
	r := newBigqueryApplyResource(t, f)
	if diags := deleteBigquery(t, r); diags.HasError() {
		t.Fatal(diags)
	}
	f.verifyOK = false

	_, diags := createBigquery(t, r, bigqueryApplyModel(), bigqueryTestKeyJSON)
	if !diags.HasError() || !diagnosticsContain(diags, "placeholder key") || !diagnosticsContain(diags, "Import") {
		t.Fatalf("the error must explain the placeholder key and the import, got %v", diags)
	}
}
