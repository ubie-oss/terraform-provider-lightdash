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
	ProjectUUID               string `json:"projectUuid"`
	CacheEnabled              bool   `json:"cacheEnabled"`
	CacheTtlSeconds           *int64 `json:"cacheTtlSeconds"`
	CacheEnabledSetByInstance bool   `json:"cacheEnabledSetByInstance"`
	InstanceDefaultTtlSeconds int64  `json:"instanceDefaultTtlSeconds"`
}

type resultsCacheSettingsV1Response struct {
	Results resultsCacheSettingsJSON `json:"results"`
	Status  string                   `json:"status"`
}

func GetResultsCacheSettingsV1(c *api.Client, projectUuid string) (*models.ResultsCacheSettings, error) {
	path, err := resultsCacheSettingsPath(c.HostUrl, projectUuid)
	if err != nil {
		return nil, err
	}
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
	path, err := resultsCacheSettingsPath(c.HostUrl, projectUuid)
	if err != nil {
		return nil, err
	}
	marshalled, err := json.Marshal(update)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal results cache settings: %w", err)
	}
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

func resultsCacheSettingsPath(hostURL, projectUuid string) (string, error) {
	if strings.TrimSpace(projectUuid) == "" {
		return "", fmt.Errorf("project UUID is empty")
	}
	return fmt.Sprintf("%s/api/v1/projects/%s/results-cache-config", hostURL, projectUuid), nil
}

func unmarshalResultsCacheSettings(body []byte) (*models.ResultsCacheSettings, error) {
	var response resultsCacheSettingsV1Response
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to unmarshal results cache settings: %w", err)
	}
	if response.Status != "ok" {
		return nil, fmt.Errorf("unexpected response status: %s", response.Status)
	}
	settings := &models.ResultsCacheSettings{
		ProjectUUID:               response.Results.ProjectUUID,
		CacheEnabled:              response.Results.CacheEnabled,
		CacheTtlSeconds:           response.Results.CacheTtlSeconds,
		CacheEnabledSetByInstance: response.Results.CacheEnabledSetByInstance,
		InstanceDefaultTtlSeconds: response.Results.InstanceDefaultTtlSeconds,
	}
	if settings.ProjectUUID == "" {
		return nil, fmt.Errorf("project UUID is empty in results cache settings")
	}
	return settings, nil
}
