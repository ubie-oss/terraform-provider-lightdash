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

package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewClient(t *testing.T) {
	// Test case 1: Both host and token provided
	host := "example.com"
	expectedHost := "https://example.com"
	token := "abc123"
	maxRequests := int64(15)
	client, err := NewClient(&host, &token, &maxRequests)
	if err != nil {
		t.Errorf("Error creating client: %s", err.Error())
	}

	// Assert client properties
	if client.HTTPClient == nil {
		t.Error("Expected non-nil HTTPClient")
	}
	if client.HostUrl != expectedHost {
		t.Errorf("Expected HostUrl: %s, got: %s", expectedHost, client.HostUrl)
	}
	if client.Token != token {
		t.Errorf("Expected Token: %s, got: %s", token, client.Token)
	}
	if cap(client.Semaphore) != 15 {
		t.Errorf("Expected Semaphore capacity: 15, got: %d", cap(client.Semaphore))
	}

	// Test case 2: Only host provided
	host = "example.com"
	expectedHost = "https://example.com"
	token = ""
	client, err = NewClient(&host, nil, nil)
	if err != nil {
		t.Errorf("Error creating client: %s", err.Error())
	}

	// Assert client properties
	if client.HTTPClient == nil {
		t.Error("Expected non-nil HTTPClient")
	}
	if client.HostUrl != expectedHost {
		t.Errorf("Expected HostUrl: %s, got: %s", expectedHost, client.HostUrl)
	}
	if client.Token != "" {
		t.Errorf("Expected empty Token, got: %s", client.Token)
	}
	if cap(client.Semaphore) != 10 {
		t.Errorf("Expected default Semaphore capacity: 10, got: %d", cap(client.Semaphore))
	}

	// Test case 3: Only token provided
	host = ""
	token = "abc123"
	client, err = NewClient(nil, &token, nil)
	if err != nil {
		t.Errorf("Error creating client: %s", err.Error())
	}

	// Assert client properties
	if client.HTTPClient == nil {
		t.Error("Expected non-nil HTTPClient")
	}
	if client.HostUrl != "" {
		t.Errorf("Expected empty HostUrl, got: %s", client.HostUrl)
	}
	if client.Token != token {
		t.Errorf("Expected Token: %s, got: %s", token, client.Token)
	}

	// Test case 4: Neither host nor token provided
	host = ""
	token = ""
	client, err = NewClient(nil, nil, nil)
	if err != nil {
		t.Errorf("Error creating client: %s", err.Error())
	}

	// Assert client properties
	if client.HTTPClient == nil {
		t.Error("Expected non-nil HTTPClient")
	}
	if client.HostUrl != "" {
		t.Errorf("Expected empty HostUrl, got: %s", client.HostUrl)
	}
	if client.Token != "" {
		t.Errorf("Expected empty Token, got: %s", client.Token)
	}
}

// authorizationHeaderSentBy sends one request through a client built by newClient
// against a local test server, and returns the Authorization header the server received.
func authorizationHeaderSentBy(t *testing.T, newClient func(host *string) (*Client, error)) string {
	t.Helper()
	received := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client, err := newClient(&server.URL)
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	req, err := http.NewRequest(http.MethodGet, server.URL+"/api/v1/org", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if _, err := client.DoRequest(req); err != nil {
		t.Fatalf("DoRequest: %v", err)
	}
	return <-received
}

func TestClientAuthorizationHeader(t *testing.T) {
	personalToken := "ldpat_abc123"
	serviceAccountToken := "ldsvc_abc123"

	tests := []struct {
		name      string
		newClient func(host *string) (*Client, error)
		want      string
	}{
		{
			name: "personal access token uses ApiKey",
			newClient: func(host *string) (*Client, error) {
				return NewClient(host, &personalToken, nil)
			},
			want: "ApiKey ldpat_abc123",
		},
		{
			name: "service account token uses Bearer",
			newClient: func(host *string) (*Client, error) {
				return NewServiceAccountClient(host, serviceAccountToken, nil)
			},
			want: "Bearer ldsvc_abc123",
		},
		{
			name: "service account token takes precedence when both are set",
			newClient: func(host *string) (*Client, error) {
				client, err := NewClient(host, &personalToken, nil)
				if err != nil {
					return nil, err
				}
				client.ServiceAccountToken = serviceAccountToken
				return client, nil
			},
			want: "Bearer ldsvc_abc123",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := authorizationHeaderSentBy(t, tt.newClient); got != tt.want {
				t.Errorf("Authorization header = %q, want %q", got, tt.want)
			}
		})
	}
}
