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

	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
	apiv1 "github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api/v1"
	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/models"
)

var ErrServiceAccountNotFound = errors.New("service account not found")

type ServiceAccountsService struct {
	client *api.Client
}

func NewServiceAccountsService(client *api.Client) *ServiceAccountsService {
	return &ServiceAccountsService{client: client}
}

// Create returns the account with its token.
func (s *ServiceAccountsService) Create(account models.ServiceAccount) (*models.ServiceAccount, error) {
	created, err := apiv1.CreateServiceAccountV1(s.client, apiv1.CreateServiceAccountV1Request{
		Description:   account.Description,
		ExpiresAt:     account.ExpiresAt,
		Scopes:        account.Scopes,
		RoleUUID:      account.RoleUUID,
		ProjectAccess: toServiceAccountProjectAccessV1(account.ProjectAccess),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create service account %q: %w", account.Description, err)
	}
	result := toServiceAccountModel(*created, account.ProjectAccess)
	result.Token = created.Token
	return &result, nil
}

func (s *ServiceAccountsService) Get(serviceAccountUUID string) (*models.ServiceAccount, error) {
	accounts, err := apiv1.ListServiceAccountsV1(s.client)
	if err != nil {
		return nil, fmt.Errorf("failed to list service accounts: %w", err)
	}
	for _, account := range accounts {
		if account.UUID != serviceAccountUUID {
			continue
		}
		grants, err := apiv1.GetServiceAccountProjectGrantsV1(s.client, serviceAccountUUID)
		if err != nil {
			return nil, fmt.Errorf("failed to read project grants of service account %s: %w", serviceAccountUUID, err)
		}
		result := toServiceAccountModel(account, fromServiceAccountProjectAccessV1(grants))
		return &result, nil
	}
	return nil, fmt.Errorf("service account %s: %w", serviceAccountUUID, ErrServiceAccountNotFound)
}

func (s *ServiceAccountsService) Update(account models.ServiceAccount) (*models.ServiceAccount, error) {
	updated, err := apiv1.UpdateServiceAccountV1(s.client, account.UUID, apiv1.UpdateServiceAccountV1Request{
		Description:   account.Description,
		Scopes:        account.Scopes,
		RoleUUID:      account.RoleUUID,
		ProjectAccess: toServiceAccountProjectAccessV1(account.ProjectAccess),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to update service account %s: %w", account.UUID, err)
	}
	result := toServiceAccountModel(*updated, account.ProjectAccess)
	return &result, nil
}

// Delete revokes the account. An account that is already gone counts as revoked.
func (s *ServiceAccountsService) Delete(serviceAccountUUID string) error {
	err := apiv1.DeleteServiceAccountV1(s.client, serviceAccountUUID)
	if err != nil && !errors.Is(err, api.ErrNotFound) {
		return fmt.Errorf("failed to delete service account %s: %w", serviceAccountUUID, err)
	}
	return nil
}

func toServiceAccountModel(account apiv1.ServiceAccountV1, projectAccess []models.ServiceAccountProjectAccess) models.ServiceAccount {
	result := models.ServiceAccount{
		UUID:             account.UUID,
		OrganizationUUID: account.OrganizationUUID,
		UserUUID:         account.UserUUID,
		Description:      account.Description,
		ExpiresAt:        account.ExpiresAt,
		ProjectAccess:    projectAccess,
	}
	if account.RoleUUID != nil && *account.RoleUUID != "" {
		result.RoleUUID = *account.RoleUUID
	} else {
		result.Scopes = account.Scopes
	}
	return result
}

func toServiceAccountProjectAccessV1(grants []models.ServiceAccountProjectAccess) []apiv1.ServiceAccountProjectAccessV1 {
	result := make([]apiv1.ServiceAccountProjectAccessV1, 0, len(grants))
	for _, grant := range grants {
		result = append(result, apiv1.ServiceAccountProjectAccessV1{
			ProjectUUID: grant.ProjectUUID,
			Role:        grant.Role,
			RoleUUID:    grant.RoleUUID,
		})
	}
	return result
}

func fromServiceAccountProjectAccessV1(grants []apiv1.ServiceAccountProjectAccessV1) []models.ServiceAccountProjectAccess {
	result := make([]models.ServiceAccountProjectAccess, 0, len(grants))
	for _, grant := range grants {
		result = append(result, models.ServiceAccountProjectAccess{
			ProjectUUID: grant.ProjectUUID,
			Role:        grant.Role,
			RoleUUID:    grant.RoleUUID,
		})
	}
	return result
}
