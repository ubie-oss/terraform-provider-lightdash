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
	"errors"
	"fmt"
	"net/http"

	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
)

// ErrNoWarehouseConnection means the project has no warehouse row yet. Projects created without
// a connection, such as those made by lightdash_project, start in this state.
var ErrNoWarehouseConnection = errors.New("project has no warehouse connection")

type getProjectWarehouseConnectionV1Response struct {
	Results struct {
		WarehouseConnection                  json.RawMessage `json:"warehouseConnection"`
		OrganizationWarehouseCredentialsUUID string          `json:"organizationWarehouseCredentialsUuid"`
	} `json:"results"`
	Status string `json:"status"`
}

// The saved service account key is never returned by Lightdash.
func GetProjectWarehouseConnectionV1(c *api.Client, projectUUID string) (*models.BigqueryConnection, error) {
	path := fmt.Sprintf("%s/api/v1/projects/%s", c.HostUrl, projectUUID)
	req, err := http.NewRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request for project warehouse connection: %w", err)
	}

	body, err := c.DoRequest(req)
	if err != nil {
		return nil, fmt.Errorf("error performing request for project warehouse connection: %w", err)
	}

	var response getProjectWarehouseConnectionV1Response
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("error unmarshaling project warehouse connection response: %w", err)
	}

	// Lightdash returns the organization's credentials as warehouseConnection here, but a save writes the
	// project's own credentials, which Lightdash does not use while the project is linked.
	if uuid := response.Results.OrganizationWarehouseCredentialsUUID; uuid != "" {
		return nil, fmt.Errorf("project (%s) uses organization warehouse credentials (%s), not its own connection", projectUUID, uuid)
	}

	raw := response.Results.WarehouseConnection
	if len(raw) == 0 || string(raw) == "null" {
		return nil, fmt.Errorf("project (%s): %w", projectUUID, ErrNoWarehouseConnection)
	}

	var connectionType struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(raw, &connectionType); err != nil {
		return nil, fmt.Errorf("error unmarshaling warehouse connection type: %w", err)
	}
	if connectionType.Type != models.WarehouseTypeBigquery {
		return nil, fmt.Errorf("project (%s) warehouse connection is %q, not %q", projectUUID, connectionType.Type, models.WarehouseTypeBigquery)
	}

	var connection models.BigqueryConnection
	if err := json.Unmarshal(raw, &connection); err != nil {
		return nil, fmt.Errorf("error unmarshaling BigQuery warehouse connection: %w", err)
	}
	// Saving would replace the authentication method with a key, which breaks SSO, ADC, and workload identity connections.
	if connection.AuthenticationType != models.BigqueryAuthPrivateKey {
		return nil, fmt.Errorf("project (%s) warehouse connection uses %q authentication, not %q; this resource manages only key-based connections", projectUUID, connection.AuthenticationType, models.BigqueryAuthPrivateKey)
	}
	return &connection, nil
}
