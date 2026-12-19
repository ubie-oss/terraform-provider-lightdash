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
	"fmt"
	"net/http"
	"strings"

	"github.com/ubie-oss/terraform-provider-lightdash/internal/lightdash/api"
)

// DeleteServiceAccountV1 revokes the account's token. Lightdash keeps the account's user so that
// content it created still names it.
func DeleteServiceAccountV1(c *api.Client, serviceAccountUUID string) error {
	if strings.TrimSpace(serviceAccountUUID) == "" {
		return fmt.Errorf("service account UUID is empty")
	}

	path := fmt.Sprintf("%s/api/v1/service-accounts/%s", c.HostUrl, serviceAccountUUID)
	req, err := http.NewRequest(http.MethodDelete, path, nil)
	if err != nil {
		return fmt.Errorf("failed to create delete service account request: %w", err)
	}
	if _, err := c.DoRequest(req); err != nil {
		return fmt.Errorf("delete service account %s request failed: %w", serviceAccountUUID, err)
	}
	return nil
}
