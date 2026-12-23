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

import "time"

// ServiceAccountMemberScope gives no organization-wide access. An account with it gets its access
// from project grants, and Lightdash requires it to be the account's only scope.
const ServiceAccountMemberScope = "system:member"

// ServiceAccountScopes lists the organization scopes a managed service account may hold. It leaves
// out scim:manage because Lightdash does not list accounts that hold it, so they cannot be read back.
var ServiceAccountScopes = []string{
	"system:admin",
	"system:developer",
	"system:editor",
	"system:interactive_viewer",
	"system:viewer",
	ServiceAccountMemberScope,
	"org:admin",
	"org:edit",
	"org:read",
}

// ServiceAccount holds exactly one of Scopes or RoleUUID. ProjectAccess is set only when Scopes is
// [ServiceAccountMemberScope].
type ServiceAccount struct {
	UUID             string
	OrganizationUUID string
	UserUUID         string
	Description      string
	// ExpiresAt is nil for a token that never expires.
	ExpiresAt     *time.Time
	Scopes        []string
	RoleUUID      string
	ProjectAccess []ServiceAccountProjectAccess
	// Token is set only on the account that creating it returns.
	Token string
}

// ServiceAccountProjectAccess holds exactly one of Role (a system project role) or RoleUUID (a
// custom project role).
type ServiceAccountProjectAccess struct {
	ProjectUUID string
	Role        string
	RoleUUID    string
}
