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
	"errors"
	"fmt"
	"sync"

	apiv1 "github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api/v1"

	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
)

type ProjectBigqueryConnectionService struct {
	client *api.Client
}

func NewProjectBigqueryConnectionService(client *api.Client) *ProjectBigqueryConnectionService {
	return &ProjectBigqueryConnectionService{client: client}
}

// resetConnections holds the connections that Reset wrote a placeholder key to. Lightdash never returns the key,
// so this is the only way to recognize them. Each Terraform run configures a new client, so an entry lasts one run.
var resetConnections sync.Map

type resetConnection struct {
	client      *api.Client
	projectUUID string
}

var ErrNoConnectionToReset = errors.New("project has no warehouse connection to reset")

// Get returns nil when the project has no warehouse connection yet.
func (s *ProjectBigqueryConnectionService) Get(projectUUID string) (*models.BigqueryConnection, error) {
	connection, err := apiv1.GetProjectWarehouseConnectionV1(s.client, projectUUID)
	if errors.Is(err, apiv1.ErrNoWarehouseConnection) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get warehouse connection of project (%s): %w", projectUUID, err)
	}
	return connection, nil
}

func (s *ProjectBigqueryConnectionService) Save(projectUUID string, connection models.BigqueryConnection) error {
	if err := apiv1.VerifyProjectWarehouseConnectionV1(s.client, projectUUID, connection); err != nil {
		return fmt.Errorf("warehouse connection test failed for project (%s): %w", projectUUID, err)
	}
	if err := apiv1.UpdateProjectWarehouseCredentialsV1(s.client, projectUUID, connection); err != nil {
		return fmt.Errorf("failed to save warehouse connection of project (%s): %w", projectUUID, err)
	}
	return nil
}

// Reset writes the baseline connection back with a placeholder key, without testing it, so a revoked key does not block destroy.
func (s *ProjectBigqueryConnectionService) Reset(projectUUID string) error {
	current, err := s.Get(projectUUID)
	if err != nil {
		return err
	}
	if current == nil {
		return ErrNoConnectionToReset
	}
	baseline := current.Baseline()
	baseline.KeyfileContents = models.PlaceholderServiceAccountKeyFields()
	if err := apiv1.UpdateProjectWarehouseCredentialsV1(s.client, projectUUID, baseline); err != nil {
		return fmt.Errorf("failed to reset warehouse connection of project (%s): %w", projectUUID, err)
	}
	resetConnections.Store(resetConnection{s.client, projectUUID}, true)
	return nil
}

// WasReset reports whether Reset ran for the project earlier in this Terraform run.
func (s *ProjectBigqueryConnectionService) WasReset(projectUUID string) bool {
	_, ok := resetConnections.Load(resetConnection{s.client, projectUUID})
	return ok
}
