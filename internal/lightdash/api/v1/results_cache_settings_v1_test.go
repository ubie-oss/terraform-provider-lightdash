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

import "testing"

func TestUnmarshalResultsCacheSettings(t *testing.T) {
	raw := []byte(`{
		"status": "ok",
		"results": {
			"projectUuid": "11111111-1111-4111-8111-111111111111",
			"cacheEnabled": false,
			"cacheTtlSeconds": null,
			"cacheEnabledSetByInstance": false,
			"instanceDefaultTtlSeconds": 86400,
			"schedulerTimezone": "UTC",
			"clearSchedule": null,
			"lastInvalidatedAt": null
		}
	}`)
	got, err := unmarshalResultsCacheSettings(raw)
	if err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.ProjectUUID != "11111111-1111-4111-8111-111111111111" || got.CacheEnabled || got.CacheTtlSeconds != nil {
		t.Fatalf("unexpected settings: %+v", got)
	}
	if got.CacheEnabledSetByInstance || got.InstanceDefaultTtlSeconds != 86400 {
		t.Fatalf("unexpected defaults: %+v", got)
	}
}

func TestUnmarshalResultsCacheSettingsTTL(t *testing.T) {
	raw := []byte(`{
		"status": "ok",
		"results": {
			"projectUuid": "project-1",
			"cacheEnabled": true,
			"cacheTtlSeconds": 3600,
			"cacheEnabledSetByInstance": true,
			"instanceDefaultTtlSeconds": 86400
		}
	}`)
	got, err := unmarshalResultsCacheSettings(raw)
	if err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !got.CacheEnabled || !got.CacheEnabledSetByInstance || got.CacheTtlSeconds == nil || *got.CacheTtlSeconds != 3600 {
		t.Fatalf("unexpected settings: %+v", got)
	}
}

func TestUnmarshalResultsCacheSettingsRejectsFractionalTTL(t *testing.T) {
	raw := []byte(`{
		"status": "ok",
		"results": {
			"projectUuid": "project-1",
			"cacheEnabled": true,
			"cacheTtlSeconds": 3600.5,
			"cacheEnabledSetByInstance": false,
			"instanceDefaultTtlSeconds": 86400
		}
	}`)
	if _, err := unmarshalResultsCacheSettings(raw); err == nil {
		t.Fatal("expected a fractional TTL to fail unmarshal")
	}
}
