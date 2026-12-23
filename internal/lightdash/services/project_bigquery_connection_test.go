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

package services

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
)

const bqServiceProjectUUID = "22222222-2222-4222-8222-222222222222"

const bqServiceCurrentConnection = `{"status":"ok","results":{"warehouseConnection":{
	"type":"bigquery","authenticationType":"private_key","project":"my-gcp","dataset":"analytics",
	"location":"US","requireUserCredentials":true,"allowUserCredentials":true,
	"timeoutSeconds":120,"priority":"batch","maximumBytesBilled":5000,"retries":2}}}`

type bqRecordedCall struct {
	method string
	path   string
	body   map[string]map[string]any
}

func newBigqueryServiceTestServer(t *testing.T, currentJSON string, testOK bool, getStatus int) (*ProjectBigqueryConnectionService, *[]bqRecordedCall) {
	t.Helper()
	var calls []bqRecordedCall
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := bqRecordedCall{method: r.Method, path: r.URL.Path}
		raw, _ := io.ReadAll(r.Body)
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &call.body)
		}
		calls = append(calls, call)

		switch {
		case r.Method == http.MethodGet:
			if getStatus != http.StatusOK {
				w.WriteHeader(getStatus)
				_, _ = io.WriteString(w, `{"status":"error"}`)
				return
			}
			_, _ = io.WriteString(w, currentJSON)
		case strings.HasSuffix(r.URL.Path, "/warehouse/test"):
			_, _ = io.WriteString(w, `{"status":"ok","results":{"ok":`+strconv.FormatBool(testOK)+`,"hops":[{"stage":"database","status":"failed","message":"bad login"}]}}`)
		default:
			_, _ = io.WriteString(w, `{"status":"ok"}`)
		}
	}))
	t.Cleanup(server.Close)

	host := server.URL
	token := "test-token"
	client, err := api.NewClient(&host, &token, nil)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return NewProjectBigqueryConnectionService(client), &calls
}

func TestProjectBigqueryConnectionService_resetWritesBaselineWithPlaceholderKey(t *testing.T) {
	service, calls := newBigqueryServiceTestServer(t, bqServiceCurrentConnection, true, http.StatusOK)

	if err := service.ResetWithoutTest(bqServiceProjectUUID, false); err != nil {
		t.Fatalf("Reset: %v", err)
	}

	if len(*calls) != 2 {
		t.Fatalf("calls = %d, want GET, PUT", len(*calls))
	}
	if (*calls)[0].method != http.MethodGet || (*calls)[1].method != http.MethodPut {
		t.Fatalf("unexpected call order: %+v", *calls)
	}

	saved := (*calls)[1].body["warehouseConnection"]
	keyfile, ok := saved["keyfileContents"].(map[string]any)
	if !ok || keyfile["type"] != "service_account" || keyfile["private_key_id"] != "placeholder" {
		t.Fatalf("reset must send the placeholder key: %v", saved["keyfileContents"])
	}
	if saved["maximumBytesBilled"] != float64(5000) || saved["timeoutSeconds"] != float64(120) || saved["priority"] != "batch" {
		t.Fatalf("reset must keep the cost limits: %v", saved)
	}
	if saved["requireUserCredentials"] != false || saved["allowUserCredentials"] != false {
		t.Fatalf("baseline must turn off user credential toggles: %v", saved)
	}
	if saved["project"] != "my-gcp" || saved["dataset"] != "analytics" || saved["location"] != "US" {
		t.Fatalf("baseline must keep project, dataset and location: %v", saved)
	}
	if saved["retries"] != float64(2) {
		t.Fatalf("baseline must keep unmanaged fields: %v", saved)
	}
}

func TestProjectBigqueryConnectionService_resetSucceedsWhenConnectionTestFails(t *testing.T) {
	service, calls := newBigqueryServiceTestServer(t, bqServiceCurrentConnection, false, http.StatusOK)

	if err := service.ResetWithoutTest(bqServiceProjectUUID, false); err != nil {
		t.Fatalf("Reset must not depend on the connection test: %v", err)
	}
	if (*calls)[len(*calls)-1].method != http.MethodPut {
		t.Fatalf("reset must still write the baseline: %+v", *calls)
	}
}

func TestProjectBigqueryConnectionService_saveSkipsPutWhenTestFails(t *testing.T) {
	service, calls := newBigqueryServiceTestServer(t, bqServiceCurrentConnection, false, http.StatusOK)

	err := service.Save(bqServiceProjectUUID, models.BigqueryConnection{
		Type:    models.WarehouseTypeBigquery,
		Project: "my-gcp",
		Dataset: "analytics",
	})
	if err == nil {
		t.Fatal("expected error when the connection test fails")
	}
	for _, call := range *calls {
		if call.method == http.MethodPut {
			t.Fatal("PUT must not run after a failed connection test")
		}
	}
}

func TestProjectBigqueryConnectionService_resetReturnsNotFound(t *testing.T) {
	service, _ := newBigqueryServiceTestServer(t, "", true, http.StatusNotFound)

	err := service.ResetWithoutTest(bqServiceProjectUUID, false)
	if !errors.Is(err, api.ErrNotFound) {
		t.Fatalf("err = %v, want api.ErrNotFound", err)
	}
}

func TestProjectBigqueryConnectionService_getReturnsNilWhenProjectHasNoConnection(t *testing.T) {
	service, _ := newBigqueryServiceTestServer(t, `{"status":"ok","results":{"warehouseConnection":null}}`, true, http.StatusOK)

	connection, err := service.GetIfExists(bqServiceProjectUUID, false)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if connection != nil {
		t.Fatalf("connection = %+v, want nil", connection)
	}
}

func TestProjectBigqueryConnectionService_resetWithoutConnectionWritesNothing(t *testing.T) {
	service, calls := newBigqueryServiceTestServer(t, `{"status":"ok","results":{"warehouseConnection":null}}`, true, http.StatusOK)

	err := service.ResetWithoutTest(bqServiceProjectUUID, false)
	if !errors.Is(err, ErrNoConnectionToReset) {
		t.Fatalf("err = %v, want ErrNoConnectionToReset", err)
	}
	for _, call := range *calls {
		if call.method != http.MethodGet {
			t.Fatalf("reset without a connection must only read, got %s %s", call.method, call.path)
		}
	}
}

type bqCannedResponse string

func (c bqCannedResponse) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(c)))}, nil
}

func newBigqueryServiceCannedClient(t *testing.T, body string) *ProjectBigqueryConnectionService {
	t.Helper()
	host := "https://lightdash.test"
	token := "test-token"
	client, err := api.NewClient(&host, &token, nil)
	if err != nil {
		t.Fatal(err)
	}
	client.HTTPClient.Transport = bqCannedResponse(body)
	return NewProjectBigqueryConnectionService(client)
}

const bqServiceSSOConnection = `{"status":"ok","results":{"warehouseConnection":{
	"type":"bigquery","authenticationType":"sso","project":"my-gcp","dataset":"analytics"}}}`

func TestProjectBigqueryConnectionService_getIfExistsRejectsNonKeyAuthentication(t *testing.T) {
	service := newBigqueryServiceCannedClient(t, bqServiceSSOConnection)

	connection, err := service.GetIfExists(bqServiceProjectUUID, false)
	var nonKey *NonKeyAuthenticationError
	if !errors.As(err, &nonKey) {
		t.Fatalf("err = %v, want NonKeyAuthenticationError", err)
	}
	if connection != nil {
		t.Fatal("GetIfExists must not return a connection that does not use a key")
	}
	if !strings.Contains(err.Error(), `"sso" authentication`) {
		t.Fatalf("error must name the authentication type: %v", err)
	}
}

func TestProjectBigqueryConnectionService_getIfExistsForAuthoritativeReturnsNonKeyConnection(t *testing.T) {
	service := newBigqueryServiceCannedClient(t, bqServiceSSOConnection)

	connection, err := service.GetIfExists(bqServiceProjectUUID, true)
	if err != nil {
		t.Fatal(err)
	}
	if connection == nil || connection.AuthenticationType != "sso" || connection.Project != "my-gcp" {
		t.Fatalf("connection = %+v, want the sso connection", connection)
	}
}

func TestProjectBigqueryConnectionService_getIfExistsForAuthoritativeKeepsOtherErrors(t *testing.T) {
	service := newBigqueryServiceCannedClient(t, `{"status":"ok","results":{"warehouseConnection":{"type":"snowflake"}}}`)

	if _, err := service.GetIfExists(bqServiceProjectUUID, true); err == nil {
		t.Fatal("another warehouse type must still fail, because overwriting it is not a key change")
	}
}
