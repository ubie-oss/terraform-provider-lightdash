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

type warehouseConnectionRequestV1 struct {
	WarehouseConnection models.BigqueryConnection `json:"warehouseConnection"`
}

type WarehouseConnectionTestHopV1 struct {
	Stage   string `json:"stage"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
}

type WarehouseConnectionTestResultsV1 struct {
	OK   bool                           `json:"ok"`
	Hops []WarehouseConnectionTestHopV1 `json:"hops,omitempty"`
}

type verifyProjectWarehouseConnectionV1Response struct {
	Results WarehouseConnectionTestResultsV1 `json:"results"`
	Status  string                           `json:"status"`
}

// The request body is never logged because it can contain the key.
func VerifyProjectWarehouseConnectionV1(c *api.Client, projectUUID string, connection models.BigqueryConnection) error {
	body, err := json.Marshal(warehouseConnectionRequestV1{WarehouseConnection: connection})
	if err != nil {
		return fmt.Errorf("error marshaling warehouse connection test request: %w", err)
	}

	path := fmt.Sprintf("%s/api/v1/projects/%s/warehouse/test", c.HostUrl, projectUUID)
	req, err := http.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("error creating request for warehouse connection test: %w", err)
	}

	respBody, err := c.WithTimeout(api.WarehouseOperationTimeout).DoRequest(req)
	if err != nil {
		return fmt.Errorf("error performing warehouse connection test: %w", err)
	}

	var response verifyProjectWarehouseConnectionV1Response
	if err := json.Unmarshal(respBody, &response); err != nil {
		return fmt.Errorf("error unmarshaling warehouse connection test response: %w", err)
	}
	if !response.Results.OK {
		return fmt.Errorf("warehouse connection test failed: %s", describeFailedHop(response.Results.Hops))
	}
	return nil
}

func describeFailedHop(hops []WarehouseConnectionTestHopV1) string {
	for _, hop := range hops {
		if hop.Status == "ok" {
			continue
		}
		if hop.Message != "" {
			return fmt.Sprintf("%s: %s", hop.Stage, hop.Message)
		}
		return fmt.Sprintf("%s: %s", hop.Stage, hop.Status)
	}
	return "no details returned"
}
