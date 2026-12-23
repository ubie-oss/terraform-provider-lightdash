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
	"fmt"
	"net/http"
	"time"

	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
)

type ServiceAccountV1 struct {
	UUID             string     `json:"uuid"`
	OrganizationUUID string     `json:"organizationUuid"`
	UserUUID         string     `json:"userUuid"`
	Description      string     `json:"description"`
	ExpiresAt        *time.Time `json:"expiresAt"`
	Scopes           []string   `json:"scopes"`
	RoleUUID         *string    `json:"roleUuid"`
	// Token is returned only when the account is created or rotated.
	Token string `json:"token,omitempty"`
}

// ServiceAccountProjectAccessV1 is one project grant. It holds exactly one of Role (a system
// project role) or RoleUUID (a custom project role).
type ServiceAccountProjectAccessV1 struct {
	ProjectUUID string `json:"projectUuid"`
	Role        string `json:"role,omitempty"`
	RoleUUID    string `json:"roleUuid,omitempty"`
}

type listServiceAccountsV1Response struct {
	Results []ServiceAccountV1 `json:"results"`
	Status  string             `json:"status"`
}

// ListServiceAccountsV1 lists the organization's service accounts. Lightdash leaves out accounts
// that hold the scim:manage scope.
func ListServiceAccountsV1(c *api.Client) ([]ServiceAccountV1, error) {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/service-accounts", c.HostUrl), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create list service accounts request: %w", err)
	}

	body, err := c.DoRequest(req)
	if err != nil {
		return nil, fmt.Errorf("list service accounts request failed: %w", err)
	}

	var response listServiceAccountsV1Response
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to unmarshal list service accounts response: %w", err)
	}
	return response.Results, nil
}
