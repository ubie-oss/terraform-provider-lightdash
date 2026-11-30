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

import (
	"encoding/json"
	"testing"
)

func TestResultsCacheSettingsUpdateJSONNullTTL(t *testing.T) {
	body, err := json.Marshal(ResultsCacheSettingsUpdate{})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if got := string(body); got != `{"cacheTtlSeconds":null}` {
		t.Fatalf("got %s", got)
	}
}

func TestResultsCacheSettingsUpdateJSONBothFields(t *testing.T) {
	enabled := false
	ttl := int64(3600)
	body, err := json.Marshal(ResultsCacheSettingsUpdate{
		CacheEnabled:    &enabled,
		CacheTtlSeconds: &ttl,
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if got := string(body); got != `{"cacheEnabled":false,"cacheTtlSeconds":3600}` {
		t.Fatalf("got %s", got)
	}
}

func TestWholeSeconds(t *testing.T) {
	if got, err := WholeSeconds(nil); err != nil || got != nil {
		t.Fatalf("nil: got %v err %v", got, err)
	}
	value := 3600.0
	got, err := WholeSeconds(&value)
	if err != nil || got == nil || *got != 3600 {
		t.Fatalf("3600: got %v err %v", got, err)
	}
	fraction := 3600.5
	if _, err := WholeSeconds(&fraction); err == nil {
		t.Fatal("expected a fractional TTL to be rejected")
	}
}
