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
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func bigqueryWorkloadIdentityConnection() map[string]any {
	connection := bigqueryStoredConnection()
	connection["authenticationType"] = "workload_identity_federation"
	connection["workloadIdentityProvider"] = "projects/1/locations/global/workloadIdentityPools/p/providers/x"
	connection["workloadIdentityAudience"] = "audience-a"
	return connection
}

func readBigquery(t *testing.T, r *bigqueryConnectionResource, prior bigqueryConnectionResourceModel) (bigqueryConnectionResourceModel, resource.ReadResponse) {
	t.Helper()
	state := bigqueryRaw(t, prior)
	resp := resource.ReadResponse{State: state}
	r.Read(context.Background(), resource.ReadRequest{State: state}, &resp)
	var got bigqueryConnectionResourceModel
	if !resp.Diagnostics.HasError() {
		if diags := resp.State.Get(context.Background(), &got); diags.HasError() {
			t.Fatal(diags)
		}
	}
	return got, resp
}

func TestBigqueryReadNonKeyAuthentication(t *testing.T) {
	t.Run("not authoritative keeps the error", func(t *testing.T) {
		f := &bigqueryFake{verifyOK: true, connection: bigqueryWorkloadIdentityConnection(), savedKeyID: "fake-key-id"}
		_, resp := readBigquery(t, newBigqueryApplyResource(t, f), bigqueryApplyModel())
		if !resp.Diagnostics.HasError() || !diagnosticsContain(resp.Diagnostics, "manages only key-based connections") {
			t.Fatalf("want the key-based connection error, got %v", resp.Diagnostics)
		}
		if !diagnosticsContain(resp.Diagnostics, "terraform apply -refresh=false") {
			t.Fatalf("the error must say how to take the connection over, got %v", resp.Diagnostics)
		}
	})

	t.Run("authoritative records drift", func(t *testing.T) {
		f := &bigqueryFake{verifyOK: true, connection: bigqueryWorkloadIdentityConnection(), savedKeyID: "fake-key-id"}
		prior := bigqueryApplyModel()
		prior.Authoritative = types.BoolValue(true)

		got, resp := readBigquery(t, newBigqueryApplyResource(t, f), prior)
		if resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
		if !got.ServiceAccountKeyID.IsNull() || !got.ClientEmail.IsNull() {
			t.Fatalf("the key identity must be forgotten so the next plan uploads the key, got %q / %q", got.ServiceAccountKeyID, got.ClientEmail)
		}
		if got.GCPProject.ValueString() != "my-gcp" || !got.Authoritative.ValueBool() {
			t.Fatalf("settings and authoritative must be refreshed: %+v", got)
		}
	})
}

func TestBigqueryReadSetsMissingAuthoritativeToFalse(t *testing.T) {
	f := &bigqueryFake{verifyOK: true, connection: bigqueryStoredConnection(), savedKeyID: "fake-key-id"}
	got, resp := readBigquery(t, newBigqueryApplyResource(t, f), bigqueryApplyModel())
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if got.Authoritative.IsNull() || got.Authoritative.ValueBool() {
		t.Fatalf("state from before authoritative existed must read as false, so the next plan shows no change, got %v", got.Authoritative)
	}
}

func TestBigqueryAuthoritativeUpdateReplacesWorkloadIdentityWithKey(t *testing.T) {
	f := &bigqueryFake{verifyOK: true, connection: bigqueryWorkloadIdentityConnection()}
	plan := bigqueryApplyModel()
	plan.Authoritative = types.BoolValue(true)

	planned := bigqueryRaw(t, plan)
	prior := plan
	prior.ServiceAccountKeyID = types.StringNull()
	prior.ClientEmail = types.StringNull()
	resp := resource.UpdateResponse{State: tfsdk.State{Schema: planned.Schema}}
	newBigqueryApplyResource(t, f).Update(context.Background(), resource.UpdateRequest{
		Config: bigqueryKeyConfig(t, bigqueryTestKeyJSON),
		Plan:   tfsdk.Plan(planned),
		State:  bigqueryRaw(t, prior),
	}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	if f.lastPutKeyID != "fake-key-id" {
		t.Fatalf("the key must be uploaded, last PUT key = %q", f.lastPutKeyID)
	}
	if f.connection["authenticationType"] != "private_key" {
		t.Fatalf("authenticationType = %v, want private_key", f.connection["authenticationType"])
	}
	for _, name := range []string{"workloadIdentityProvider", "workloadIdentityAudience"} {
		if _, ok := f.connection[name]; ok {
			t.Fatalf("%s must be dropped: %v", name, f.connection)
		}
	}
	if f.connection["retries"] != float64(2) {
		t.Fatalf("other unmanaged fields must be kept: %v", f.connection)
	}
}

func TestBigqueryUpdateWithoutAuthoritativeRefusesNonKeyConnection(t *testing.T) {
	f := &bigqueryFake{verifyOK: true, connection: bigqueryWorkloadIdentityConnection()}
	_, diags := updateBigquery(t, newBigqueryApplyResource(t, f), bigqueryApplyModel(), bigqueryTestKeyJSON)
	if !diags.HasError() || f.putCount != 0 {
		t.Fatalf("a connection that does not use a key must not be saved unless authoritative, puts = %d, diags = %v", f.putCount, diags)
	}
	if !diagnosticsContain(diags, "terraform apply -refresh=false") {
		t.Fatalf("the error must say how to take the connection over, got %v", diags)
	}
}

// This is the apply that the refresh error recommends: state still has authoritative = false and the old key ID.
func TestBigqueryTurningAuthoritativeOnReplacesNonKeyConnection(t *testing.T) {
	f := &bigqueryFake{verifyOK: true, connection: bigqueryWorkloadIdentityConnection()}
	plan := bigqueryApplyModel()
	plan.Authoritative = types.BoolValue(true)

	_, diags := updateBigquery(t, newBigqueryApplyResource(t, f), plan, bigqueryTestKeyJSON)
	if diags.HasError() {
		t.Fatal(diags)
	}
	if f.lastPutKeyID != "fake-key-id" || f.connection["authenticationType"] != "private_key" {
		t.Fatalf("the key must replace the authentication, key = %q, connection = %v", f.lastPutKeyID, f.connection)
	}
}

func TestBigqueryCreateOverNonKeyConnectionSaysToSwitchToKey(t *testing.T) {
	for _, authoritative := range []bool{true, false} {
		t.Run(fmt.Sprintf("authoritative %t", authoritative), func(t *testing.T) {
			f := &bigqueryFake{verifyOK: true, connection: bigqueryWorkloadIdentityConnection()}
			plan := bigqueryApplyModel()
			plan.Authoritative = types.BoolValue(authoritative)

			_, diags := createBigquery(t, newBigqueryApplyResource(t, f), plan, bigqueryTestKeyJSON)
			if !diagnosticsContain(diags, "Switch the connection to a service account key in Lightdash") || f.putCount != 0 {
				t.Fatalf("puts = %d, diags = %v", f.putCount, diags)
			}
		})
	}
}

func TestBigqueryImportNonKeyConnectionSaysToSwitchToKey(t *testing.T) {
	f := &bigqueryFake{verifyOK: true, connection: bigqueryWorkloadIdentityConnection()}
	resp := resource.ImportStateResponse{State: tfsdk.State{Schema: bigqueryTestSchema(t).Schema}}
	newBigqueryApplyResource(t, f).ImportState(context.Background(), resource.ImportStateRequest{ID: contractProjectUUID}, &resp)
	if !diagnosticsContain(resp.Diagnostics, "Switch the connection to a service account key in Lightdash, and then import again") {
		t.Fatalf("the error must say what to do next, got %v", resp.Diagnostics)
	}
}

func TestBigqueryDeleteNonKeyConnection(t *testing.T) {
	for _, authoritative := range []bool{true, false} {
		t.Run(fmt.Sprintf("authoritative %t", authoritative), func(t *testing.T) {
			f := &bigqueryFake{verifyOK: true, connection: bigqueryWorkloadIdentityConnection()}
			model := bigqueryApplyModel()
			model.Authoritative = types.BoolValue(authoritative)
			state := bigqueryRaw(t, model)
			resp := resource.DeleteResponse{State: state}
			newBigqueryApplyResource(t, f).Delete(context.Background(), resource.DeleteRequest{State: state}, &resp)

			if !authoritative {
				if !resp.Diagnostics.HasError() || f.putCount != 0 {
					t.Fatalf("the connection must not be reset, puts = %d, diags = %v", f.putCount, resp.Diagnostics)
				}
				return
			}
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			if f.lastPutKeyID != "placeholder" || f.connection["authenticationType"] != "private_key" {
				t.Fatalf("reset must save the placeholder key, key = %q, connection = %v", f.lastPutKeyID, f.connection)
			}
			if _, ok := f.connection["workloadIdentityProvider"]; ok {
				t.Fatalf("reset must drop the workload identity fields: %v", f.connection)
			}
		})
	}
}

func validateBigqueryConfig(t *testing.T, model bigqueryConnectionResourceModel) resource.ValidateConfigResponse {
	t.Helper()
	model.ServiceAccountKey = types.StringValue(bigqueryTestKeyJSON)
	resp := resource.ValidateConfigResponse{}
	(&bigqueryConnectionResource{}).ValidateConfig(context.Background(), resource.ValidateConfigRequest{Config: tfsdk.Config(bigqueryRaw(t, model))}, &resp)
	return resp
}

func TestBigqueryValidateConfigAuthoritative(t *testing.T) {
	omitted := func() bigqueryConnectionResourceModel {
		model := bigqueryApplyModel()
		model.Dataset = types.StringNull()
		model.Location = types.StringNull()
		model.RequireUserCredentials = types.BoolNull()
		model.AllowUserCredentials = types.BoolNull()
		model.TimeoutSeconds = types.Int64Null()
		model.Priority = types.StringNull()
		model.MaximumBytesBilled = types.Int64Null()
		return model
	}

	t.Run("authoritative requires every setting", func(t *testing.T) {
		model := omitted()
		model.Authoritative = types.BoolValue(true)
		resp := validateBigqueryConfig(t, model)

		// Taken from the schema, so a setting added there but not to ValidateConfig fails here.
		var schemaResp resource.SchemaResponse
		(&bigqueryConnectionResource{}).Schema(context.Background(), resource.SchemaRequest{}, &schemaResp)
		var want []string
		for name, attribute := range schemaResp.Schema.Attributes {
			if name != "authoritative" && attribute.IsOptional() && attribute.IsComputed() {
				want = append(want, name)
			}
		}
		if len(want) == 0 {
			t.Fatal("the schema has no optional settings")
		}
		if resp.Diagnostics.ErrorsCount() != len(want) {
			t.Fatalf("errors = %d, want %d: %v", resp.Diagnostics.ErrorsCount(), len(want), resp.Diagnostics)
		}
		for _, name := range want {
			if !hasAttributeError(resp, name) {
				t.Fatalf("missing error for %s: %v", name, resp.Diagnostics)
			}
		}
	})

	t.Run("not authoritative allows omitted settings", func(t *testing.T) {
		if resp := validateBigqueryConfig(t, omitted()); resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
	})

	t.Run("unknown values pass", func(t *testing.T) {
		model := bigqueryApplyModel()
		model.Authoritative = types.BoolValue(true)
		model.Dataset = types.StringUnknown()
		model.MaximumBytesBilled = types.Int64Unknown()
		if resp := validateBigqueryConfig(t, model); resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
	})

	t.Run("unknown authoritative passes", func(t *testing.T) {
		model := omitted()
		model.Authoritative = types.BoolUnknown()
		if resp := validateBigqueryConfig(t, model); resp.Diagnostics.HasError() {
			t.Fatal(resp.Diagnostics)
		}
	})
}

func hasAttributeError(resp resource.ValidateConfigResponse, name string) bool {
	for _, d := range resp.Diagnostics.Errors() {
		if withPath, ok := d.(diag.DiagnosticWithPath); ok && withPath.Path().Equal(path.Root(name)) {
			return true
		}
	}
	return false
}
