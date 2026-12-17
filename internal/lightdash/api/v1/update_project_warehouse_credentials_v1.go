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

	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
)

type updateProjectWarehouseCredentialsV1Response struct {
	Status string `json:"status"`
}

// Lightdash keeps the saved key when KeyfileContents is nil.
// The request body is never logged because it can contain the key.
func UpdateProjectWarehouseCredentialsV1(c *api.Client, projectUUID string, connection models.BigqueryConnection) error {
	body, err := json.Marshal(warehouseConnectionRequestV1{WarehouseConnection: connection})
	if err != nil {
		return fmt.Errorf("error marshaling warehouse credentials request: %w", err)
	}

	path := fmt.Sprintf("%s/api/v1/projects/%s/warehouse-credentials", c.HostUrl, projectUUID)
	req, err := http.NewRequest(http.MethodPut, path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("error creating request for warehouse credentials: %w", err)
	}

	respBody, err := c.WithTimeout(api.WarehouseOperationTimeout).DoRequest(req)
	if err != nil {
		return fmt.Errorf("error performing warehouse credentials update: %w", err)
	}

	var response updateProjectWarehouseCredentialsV1Response
	if err := json.Unmarshal(respBody, &response); err != nil {
		return fmt.Errorf("error unmarshaling warehouse credentials response: %w", err)
	}
	if response.Status != "ok" {
		return fmt.Errorf("warehouse credentials update returned status %q", response.Status)
	}
	return nil
}
