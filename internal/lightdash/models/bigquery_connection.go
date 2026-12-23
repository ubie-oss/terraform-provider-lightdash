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
	"fmt"
	"io"
	"maps"
	"reflect"
	"strings"
)

const (
	WarehouseTypeBigquery     = "bigquery"
	BigqueryAuthPrivateKey    = "private_key"
	BigqueryServiceAccountKey = "service_account"
)

// BigqueryConnection holds the fields that the provider manages. JSON keys it does not name are kept in
// unmanaged and written back, so a full PUT does not clear them.
type BigqueryConnection struct {
	Type                   string                  `json:"type"`
	AuthenticationType     string                  `json:"authenticationType"`
	Project                string                  `json:"project"`
	Dataset                string                  `json:"dataset"`
	Location               *string                 `json:"location,omitempty"`
	KeyfileContents        ServiceAccountKeyFields `json:"keyfileContents,omitempty"`
	RequireUserCredentials bool                    `json:"requireUserCredentials"`
	AllowUserCredentials   bool                    `json:"allowUserCredentials"`
	TimeoutSeconds         *int64                  `json:"timeoutSeconds,omitempty"`
	Priority               *string                 `json:"priority,omitempty"`
	MaximumBytesBilled     *int64                  `json:"maximumBytesBilled,omitempty"`

	unmanaged map[string]json.RawMessage
}

// bigqueryConnectionFields has the same JSON shape without the marshal methods, so they can reuse encoding/json.
type bigqueryConnectionFields BigqueryConnection

var bigqueryKnownFieldNames = func() map[string]bool {
	names := map[string]bool{}
	t := reflect.TypeOf(bigqueryConnectionFields{})
	for i := range t.NumField() {
		if name := strings.Split(t.Field(i).Tag.Get("json"), ",")[0]; name != "" {
			names[name] = true
		}
	}
	return names
}()

func (c *BigqueryConnection) UnmarshalJSON(data []byte) error {
	var fields bigqueryConnectionFields
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	unmanaged := map[string]json.RawMessage{}
	for name, value := range all {
		if !bigqueryKnownFieldNames[name] {
			unmanaged[name] = value
		}
	}
	*c = BigqueryConnection(fields)
	c.unmanaged = unmanaged
	return nil
}

func (c BigqueryConnection) MarshalJSON() ([]byte, error) {
	known, err := json.Marshal(bigqueryConnectionFields(c))
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(known, &fields); err != nil {
		return nil, err
	}
	merged := make(map[string]json.RawMessage, len(c.unmanaged)+len(fields))
	for name, value := range c.unmanaged {
		merged[name] = value
	}
	for name, value := range fields {
		merged[name] = value
	}
	return json.Marshal(merged)
}

type BigqueryConnectionOverrides struct {
	Project                string
	Dataset                *string
	Location               *string
	RequireUserCredentials *bool
	AllowUserCredentials   *bool
	TimeoutSeconds         *int64
	Priority               *string
	MaximumBytesBilled     *int64
}

type ServiceAccountKeyFields map[string]json.RawMessage

func (ServiceAccountKeyFields) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, "[REDACTED]")
}

type ServiceAccountKey struct {
	Fields      ServiceAccountKeyFields
	ClientEmail string
	KeyID       string
}

func ParseServiceAccountKey(raw string) (*ServiceAccountKey, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		return nil, fmt.Errorf("service account key must be a JSON object")
	}

	keyType, err := requiredKeyString(fields, "type")
	if err != nil {
		return nil, err
	}
	if keyType != BigqueryServiceAccountKey {
		return nil, fmt.Errorf("service account key field \"type\" must be %q", BigqueryServiceAccountKey)
	}
	clientEmail, err := requiredKeyString(fields, "client_email")
	if err != nil {
		return nil, err
	}
	if _, err := requiredKeyString(fields, "private_key"); err != nil {
		return nil, err
	}
	keyID, err := requiredKeyString(fields, "private_key_id")
	if err != nil {
		return nil, err
	}

	return &ServiceAccountKey{
		Fields:      fields,
		ClientEmail: clientEmail,
		KeyID:       keyID,
	}, nil
}

func requiredKeyString(fields map[string]json.RawMessage, name string) (string, error) {
	var value string
	if err := json.Unmarshal(fields[name], &value); err != nil || value == "" {
		return "", fmt.Errorf("service account key field %q must be a non-empty string", name)
	}
	return value, nil
}

func (c BigqueryConnection) UsesKeyAuthentication() bool {
	return c.AuthenticationType == BigqueryAuthPrivateKey
}

// WithKeyAuthentication drops the workload identity federation fields only when it switches the authentication type,
// so a key-based connection keeps them as Lightdash stored them.
func (c BigqueryConnection) WithKeyAuthentication() BigqueryConnection {
	c.Type = WarehouseTypeBigquery
	if c.UsesKeyAuthentication() {
		return c
	}
	c.AuthenticationType = BigqueryAuthPrivateKey
	// A copied struct still shares the map with the original.
	c.unmanaged = maps.Clone(c.unmanaged)
	delete(c.unmanaged, "workloadIdentityProvider")
	delete(c.unmanaged, "workloadIdentityAudience")
	return c
}

func (c BigqueryConnection) WithOverrides(s BigqueryConnectionOverrides) BigqueryConnection {
	c = c.WithKeyAuthentication()
	c.KeyfileContents = nil
	c.Project = s.Project
	if s.Dataset != nil {
		c.Dataset = *s.Dataset
	}
	if s.Location != nil {
		c.Location = s.Location
	}
	if s.RequireUserCredentials != nil {
		c.RequireUserCredentials = *s.RequireUserCredentials
	}
	if s.AllowUserCredentials != nil {
		c.AllowUserCredentials = *s.AllowUserCredentials
	}
	if s.TimeoutSeconds != nil {
		c.TimeoutSeconds = s.TimeoutSeconds
	}
	if s.Priority != nil {
		c.Priority = s.Priority
	}
	if s.MaximumBytesBilled != nil {
		c.MaximumBytesBilled = s.MaximumBytesBilled
	}
	return c
}

func (c BigqueryConnection) MatchesOverrides(s BigqueryConnectionOverrides) bool {
	return c.UsesKeyAuthentication() &&
		c.Project == s.Project &&
		optionalMatches(&c.Dataset, s.Dataset) &&
		optionalMatches(&c.RequireUserCredentials, s.RequireUserCredentials) &&
		optionalMatches(&c.AllowUserCredentials, s.AllowUserCredentials) &&
		optionalMatches(c.Location, s.Location) &&
		optionalMatches(c.TimeoutSeconds, s.TimeoutSeconds) &&
		optionalMatches(c.Priority, s.Priority) &&
		optionalMatches(c.MaximumBytesBilled, s.MaximumBytesBilled)
}

func optionalMatches[T comparable](got *T, want *T) bool {
	return want == nil || (got != nil && *got == *want)
}

func (c BigqueryConnection) Baseline() BigqueryConnection {
	c = c.WithKeyAuthentication()
	c.KeyfileContents = PlaceholderServiceAccountKeyFields()
	c.RequireUserCredentials = false
	c.AllowUserCredentials = false
	return c
}

// PlaceholderServiceAccountKeyFields is non-empty, so Lightdash accepts it, but it cannot authenticate.
func PlaceholderServiceAccountKeyFields() ServiceAccountKeyFields {
	return ServiceAccountKeyFields{
		"type":           json.RawMessage(`"service_account"`),
		"project_id":     json.RawMessage(`"placeholder"`),
		"private_key_id": json.RawMessage(`"placeholder"`),
		"private_key":    json.RawMessage(`"placeholder"`),
		"client_email":   json.RawMessage(`"placeholder@placeholder.iam.gserviceaccount.com"`),
		"client_id":      json.RawMessage(`"0"`),
	}
}
