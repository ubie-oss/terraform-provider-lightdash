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
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
)

type resultsCacheSettingsJSON struct {
	ProjectUUID               string   `json:"projectUuid"`
	CacheEnabled              bool     `json:"cacheEnabled"`
	CacheTtlSeconds           *float64 `json:"cacheTtlSeconds"`
	CacheEnabledSetByInstance bool     `json:"cacheEnabledSetByInstance"`
	InstanceDefaultTtlSeconds float64  `json:"instanceDefaultTtlSeconds"`
}

type resultsCacheSettingsV1Response struct {
	Results resultsCacheSettingsJSON `json:"results"`
	Status  string                   `json:"status"`
}

func (body resultsCacheSettingsJSON) toModel() (*models.ResultsCacheSettings, error) {
	ttl, err := models.WholeSeconds(body.CacheTtlSeconds)
	if err != nil {
		return nil, fmt.Errorf("cacheTtlSeconds: %w", err)
	}
	instanceDefault, err := models.WholeSeconds(&body.InstanceDefaultTtlSeconds)
	if err != nil || instanceDefault == nil {
		return nil, fmt.Errorf("instanceDefaultTtlSeconds: %w", err)
	}
	return &models.ResultsCacheSettings{
		ProjectUUID:               body.ProjectUUID,
		CacheEnabled:              body.CacheEnabled,
		CacheTtlSeconds:           ttl,
		CacheEnabledSetByInstance: body.CacheEnabledSetByInstance,
		InstanceDefaultTtlSeconds: *instanceDefault,
	}, nil
}

func GetResultsCacheSettingsV1(c *api.Client, projectUuid string) (*models.ResultsCacheSettings, error) {
	if strings.TrimSpace(projectUuid) == "" {
		return nil, fmt.Errorf("project UUID is empty")
	}
	path := fmt.Sprintf("%s/api/v1/projects/%s/results-cache-config", c.HostUrl, projectUuid)
	req, err := http.NewRequest(http.MethodGet, path, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request for results cache settings: %w", err)
	}
	body, err := c.DoRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to get results cache settings for project %s: %w", projectUuid, err)
	}
	return unmarshalResultsCacheSettings(body)
}

func UpdateResultsCacheSettingsV1(c *api.Client, projectUuid string, update models.ResultsCacheSettingsUpdate) (*models.ResultsCacheSettings, error) {
	if strings.TrimSpace(projectUuid) == "" {
		return nil, fmt.Errorf("project UUID is empty")
	}
	marshalled, err := json.Marshal(update)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal results cache settings: %w", err)
	}
	path := fmt.Sprintf("%s/api/v1/projects/%s/results-cache-config", c.HostUrl, projectUuid)
	req, err := http.NewRequest(http.MethodPatch, path, bytes.NewReader(marshalled))
	if err != nil {
		return nil, fmt.Errorf("failed to create request for updating results cache settings: %w", err)
	}
	body, err := c.DoRequest(req)
	if err != nil {
		return nil, fmt.Errorf("failed to update results cache settings for project %s: %w", projectUuid, err)
	}
	return unmarshalResultsCacheSettings(body)
}

func unmarshalResultsCacheSettings(body []byte) (*models.ResultsCacheSettings, error) {
	var response resultsCacheSettingsV1Response
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to unmarshal results cache settings: %w", err)
	}
	if response.Status != "ok" {
		return nil, fmt.Errorf("unexpected response status: %s", response.Status)
	}
	settings, err := response.Results.toModel()
	if err != nil {
		return nil, err
	}
	if settings.ProjectUUID == "" {
		return nil, fmt.Errorf("project UUID is empty in results cache settings")
	}
	return settings, nil
}
