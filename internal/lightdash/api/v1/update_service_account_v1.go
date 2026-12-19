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
	"strings"

	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
)

// UpdateServiceAccountV1Request describes the permissions the account should end with. ProjectAccess
// replaces every project grant, and organization Scopes or RoleUUID drop them. The token and its
// expiry do not change.
type UpdateServiceAccountV1Request struct {
	Description   string                          `json:"description"`
	Scopes        []string                        `json:"scopes,omitempty"`
	RoleUUID      string                          `json:"roleUuid,omitempty"`
	ProjectAccess []ServiceAccountProjectAccessV1 `json:"projectAccess,omitempty"`
}

type updateServiceAccountV1Response struct {
	Results ServiceAccountV1 `json:"results"`
	Status  string           `json:"status"`
}

func UpdateServiceAccountV1(c *api.Client, serviceAccountUUID string, request UpdateServiceAccountV1Request) (*ServiceAccountV1, error) {
	if strings.TrimSpace(serviceAccountUUID) == "" {
		return nil, fmt.Errorf("service account UUID is empty")
	}

	marshalled, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal update service account request: %w", err)
	}

	path := fmt.Sprintf("%s/api/v1/service-accounts/%s", c.HostUrl, serviceAccountUUID)
	req, err := http.NewRequest(http.MethodPatch, path, bytes.NewReader(marshalled))
	if err != nil {
		return nil, fmt.Errorf("failed to create update service account request: %w", err)
	}

	body, err := c.DoRequest(req)
	if err != nil {
		return nil, fmt.Errorf("update service account %s request failed: %w", serviceAccountUUID, err)
	}

	var response updateServiceAccountV1Response
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to unmarshal update service account response: %w", err)
	}
	if response.Results.UUID == "" {
		return nil, fmt.Errorf("service account UUID is missing in the update service account response")
	}
	return &response.Results, nil
}
