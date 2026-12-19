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
	"strings"

	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
)

type getServiceAccountProjectGrantsV1Response struct {
	Results []ServiceAccountProjectAccessV1 `json:"results"`
	Status  string                          `json:"status"`
}

func GetServiceAccountProjectGrantsV1(c *api.Client, serviceAccountUUID string) ([]ServiceAccountProjectAccessV1, error) {
	if strings.TrimSpace(serviceAccountUUID) == "" {
		return nil, fmt.Errorf("service account UUID is empty")
	}

	path := fmt.Sprintf("%s/api/v1/service-accounts/%s/projects", c.HostUrl, serviceAccountUUID)
	req, err := http.NewRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create get service account project grants request: %w", err)
	}

	body, err := c.DoRequest(req)
	if err != nil {
		return nil, fmt.Errorf("get service account %s project grants request failed: %w", serviceAccountUUID, err)
	}

	var response getServiceAccountProjectGrantsV1Response
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to unmarshal service account project grants response: %w", err)
	}
	return response.Results, nil
}
