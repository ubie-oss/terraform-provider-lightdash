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
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
)

type CreateServiceAccountV1Request struct {
	Description string `json:"description"`
	// ExpiresAt is sent as null for a token that never expires. Lightdash requires the key.
	ExpiresAt     *time.Time                      `json:"expiresAt"`
	Scopes        []string                        `json:"scopes,omitempty"`
	RoleUUID      string                          `json:"roleUuid,omitempty"`
	ProjectAccess []ServiceAccountProjectAccessV1 `json:"projectAccess,omitempty"`
}

type createServiceAccountV1Response struct {
	Results ServiceAccountV1 `json:"results"`
	Status  string           `json:"status"`
}

// CreateServiceAccountV1 creates a service account and returns it with its token. Lightdash has no
// idempotency key for this request, so a caller must not retry it after a timeout.
func CreateServiceAccountV1(c *api.Client, request CreateServiceAccountV1Request) (*ServiceAccountV1, error) {
	marshalled, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal create service account request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/api/v1/service-accounts", c.HostUrl), bytes.NewReader(marshalled))
	if err != nil {
		return nil, fmt.Errorf("failed to create create service account request: %w", err)
	}

	body, err := c.DoRequest(req)
	if err != nil {
		return nil, fmt.Errorf("create service account request failed: %w", err)
	}

	var response createServiceAccountV1Response
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to unmarshal create service account response: %w", err)
	}
	if response.Results.UUID == "" {
		return nil, fmt.Errorf("service account UUID is missing in the create service account response")
	}
	return &response.Results, nil
}
