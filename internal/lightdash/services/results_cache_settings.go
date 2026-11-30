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
	"context"
	"fmt"

	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
	apiv1 "github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api/v1"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
)

type ResultsCacheSettingsService struct {
	client      *api.Client
	projectUuid string
}

func NewResultsCacheSettingsService(client *api.Client, projectUuid string) *ResultsCacheSettingsService {
	return &ResultsCacheSettingsService{
		client:      client,
		projectUuid: projectUuid,
	}
}

func (s *ResultsCacheSettingsService) GetResultsCacheSettings(ctx context.Context) (*models.ResultsCacheSettings, error) {
	settings, err := apiv1.GetResultsCacheSettingsV1(s.client, s.projectUuid)
	if err != nil {
		return nil, fmt.Errorf("failed to get results cache settings for project %s: %w", s.projectUuid, err)
	}
	return settings, nil
}

func (s *ResultsCacheSettingsService) UpdateResultsCacheSettings(ctx context.Context, update models.ResultsCacheSettingsUpdate) (*models.ResultsCacheSettings, error) {
	settings, err := apiv1.UpdateResultsCacheSettingsV1(s.client, s.projectUuid, update)
	if err != nil {
		return nil, fmt.Errorf("failed to update results cache settings for project %s: %w", s.projectUuid, err)
	}
	return settings, nil
}
