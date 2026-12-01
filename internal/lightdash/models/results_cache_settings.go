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

package models

// Bounds reported by the Lightdash API for a project results-cache TTL.
const (
	MinResultsCacheTTLSeconds int64 = 60
	MaxResultsCacheTTLSeconds int64 = 2592000
)

// ResultsCacheSettings is the project results-cache configuration returned by the API.
type ResultsCacheSettings struct {
	ProjectUUID               string `json:"projectUuid"`
	CacheEnabled              bool   `json:"cacheEnabled"`
	CacheTtlSeconds           *int64 `json:"cacheTtlSeconds"`
	CacheEnabledSetByInstance bool   `json:"cacheEnabledSetByInstance"`
	InstanceDefaultTtlSeconds int64  `json:"instanceDefaultTtlSeconds"`
}

// ResultsCacheSettingsUpdate is the PATCH body for results-cache settings.
// A nil CacheTtlSeconds is written as JSON null, which selects the instance default.
// A nil CacheEnabled is omitted, which leaves the current value unchanged.
type ResultsCacheSettingsUpdate struct {
	CacheEnabled    *bool  `json:"cacheEnabled,omitempty"`
	CacheTtlSeconds *int64 `json:"cacheTtlSeconds"`
}
