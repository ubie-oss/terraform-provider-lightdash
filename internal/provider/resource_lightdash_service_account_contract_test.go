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

package provider

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	saContractResource  = "lightdash_service_account.test"
	contractOrgRoleUUID = "66666666-6666-4666-8666-666666666666"
)

type fakeServiceAccount struct {
	description string
	expiresAt   *time.Time
	scopes      []string
	roleUUID    string
	grants      []map[string]string
	token       string
}

// serviceAccountFake follows the rules of Lightdash's ServiceAccountService for create, update,
// list, project grants and delete.
type serviceAccountFake struct {
	mu       sync.Mutex
	url      string
	accounts map[string]*fakeServiceAccount
	creates  int
	updates  int
}

func newServiceAccountFake(t *testing.T) *serviceAccountFake {
	t.Helper()
	f := &serviceAccountFake{accounts: map[string]*fakeServiceAccount{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/org", fixedResult(map[string]any{"organizationUuid": contractOrgUUID, "name": "contract-org"}))
	mux.HandleFunc("GET /api/v1/service-accounts", f.list)
	mux.HandleFunc("POST /api/v1/service-accounts", f.create)
	mux.HandleFunc("PATCH /api/v1/service-accounts/{uuid}", f.update)
	mux.HandleFunc("DELETE /api/v1/service-accounts/{uuid}", f.delete)
	mux.HandleFunc("GET /api/v1/service-accounts/{uuid}/projects", f.projects)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	f.url = server.URL
	return f
}

type fakeServiceAccountBody struct {
	Description   string              `json:"description"`
	ExpiresAt     *time.Time          `json:"expiresAt"`
	Scopes        []string            `json:"scopes"`
	RoleUUID      string              `json:"roleUuid"`
	ProjectAccess []map[string]string `json:"projectAccess"`
}

func decodeServiceAccountBody(r *http.Request) (fakeServiceAccountBody, map[string]json.RawMessage, error) {
	var body fakeServiceAccountBody
	var keys map[string]json.RawMessage
	raw, err := io.ReadAll(r.Body)
	if err == nil {
		err = json.Unmarshal(raw, &keys)
	}
	if err == nil {
		err = json.Unmarshal(raw, &body)
	}
	return body, keys, err
}

func validFakeGrants(grants []map[string]string) bool {
	for _, grant := range grants {
		if (grant["role"] == "") == (grant["roleUuid"] == "") {
			return false
		}
	}
	return true
}

func (f *serviceAccountFake) create(w http.ResponseWriter, r *http.Request) {
	body, keys, err := decodeServiceAccountBody(r)
	if err != nil {
		writeContractError(w, http.StatusBadRequest, "malformed request body")
		return
	}
	if _, ok := keys["expiresAt"]; !ok {
		writeContractError(w, http.StatusBadRequest, "expiresAt is required")
		return
	}
	if (len(body.Scopes) > 0) == (body.RoleUUID != "") {
		writeContractError(w, http.StatusBadRequest, "Specify either scopes or roleUuid, not both")
		return
	}
	if len(body.ProjectAccess) > 0 && !slices.Equal(body.Scopes, []string{"system:member"}) {
		writeContractError(w, http.StatusBadRequest, "projectAccess can only be set when scopes = [system:member]")
		return
	}
	if !validFakeGrants(body.ProjectAccess) {
		writeContractError(w, http.StatusBadRequest, "Each projectAccess grant must specify exactly one of role or roleUuid")
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	f.creates++
	uuid := fmt.Sprintf("55555555-5555-4555-8555-%012d", f.creates)
	account := &fakeServiceAccount{
		description: body.Description,
		expiresAt:   body.ExpiresAt,
		scopes:      body.Scopes,
		roleUUID:    body.RoleUUID,
		grants:      body.ProjectAccess,
		token:       fmt.Sprintf("ldsvc_%032d", f.creates),
	}
	f.accounts[uuid] = account
	result := fakeServiceAccountJSON(uuid, account)
	result["token"] = account.token
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "results": result})
}

func (f *serviceAccountFake) update(w http.ResponseWriter, r *http.Request) {
	body, _, err := decodeServiceAccountBody(r)
	if err != nil || strings.TrimSpace(body.Description) == "" {
		writeContractError(w, http.StatusBadRequest, "Description is required")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	uuid := r.PathValue("uuid")
	account, ok := f.accounts[uuid]
	if !ok {
		writeContractError(w, http.StatusNotFound, "Token not found")
		return
	}
	member := slices.Equal(body.Scopes, []string{"system:member"})
	switch {
	case body.ProjectAccess != nil || member:
		if body.RoleUUID != "" || (len(body.Scopes) > 0 && !member) {
			writeContractError(w, http.StatusBadRequest, "Provide either project access or an organization role, not both")
			return
		}
		if len(body.ProjectAccess) == 0 || !validFakeGrants(body.ProjectAccess) {
			writeContractError(w, http.StatusBadRequest, "A project-scoped service account must have at least one project")
			return
		}
		account.scopes, account.roleUUID, account.grants = []string{"system:member"}, "", body.ProjectAccess
	case len(body.Scopes) > 0 || body.RoleUUID != "":
		if len(body.Scopes) > 0 && body.RoleUUID != "" {
			writeContractError(w, http.StatusBadRequest, "Specify either scopes or roleUuid, not both")
			return
		}
		account.scopes, account.roleUUID, account.grants = body.Scopes, body.RoleUUID, nil
		if body.RoleUUID != "" {
			account.scopes = []string{}
		}
	}
	account.description = body.Description
	f.updates++
	writeContractOK(w, fakeServiceAccountJSON(uuid, account))
}

func (f *serviceAccountFake) list(w http.ResponseWriter, _ *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	results := []map[string]any{}
	for uuid, account := range f.accounts {
		result := fakeServiceAccountJSON(uuid, account)
		result["projectAccessCount"] = len(account.grants)
		results = append(results, result)
	}
	writeContractOK(w, results)
}

func (f *serviceAccountFake) projects(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	account, ok := f.accounts[r.PathValue("uuid")]
	if !ok {
		writeContractError(w, http.StatusNotFound, "Service account not found")
		return
	}
	grants := []map[string]string{}
	for _, grant := range account.grants {
		result := map[string]string{"projectUuid": grant["projectUuid"], "projectName": "contract-project"}
		if grant["role"] != "" {
			result["role"] = grant["role"]
		} else {
			result["roleUuid"], result["roleName"] = grant["roleUuid"], "Custom"
		}
		grants = append(grants, result)
	}
	writeContractOK(w, grants)
}

func (f *serviceAccountFake) delete(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	uuid := r.PathValue("uuid")
	if _, ok := f.accounts[uuid]; !ok {
		writeContractError(w, http.StatusNotFound, "Token not found")
		return
	}
	delete(f.accounts, uuid)
	writeContractOK(w, nil)
}

// fakeServiceAccountJSON writes expiresAt the way JavaScript's Date does, with milliseconds.
func fakeServiceAccountJSON(uuid string, account *fakeServiceAccount) map[string]any {
	var expiresAt any
	if account.expiresAt != nil {
		expiresAt = account.expiresAt.UTC().Format("2006-01-02T15:04:05.000Z")
	}
	var roleUUID any
	if account.roleUUID != "" {
		roleUUID = account.roleUUID
	}
	return map[string]any{
		"uuid":              uuid,
		"organizationUuid":  contractOrgUUID,
		"userUuid":          "77777777-7777-4777-8777-" + uuid[len(uuid)-12:],
		"description":       account.description,
		"expiresAt":         expiresAt,
		"scopes":            account.scopes,
		"roleUuid":          roleUUID,
		"createdAt":         "2026-01-01T00:00:00.000Z",
		"createdByUserUuid": contractUserUUID,
	}
}

func (f *serviceAccountFake) revokeAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.accounts = map[string]*fakeServiceAccount{}
}

func (f *serviceAccountFake) checkRequests(creates int, updates int) resource.TestCheckFunc {
	return func(*terraform.State) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.creates != creates || f.updates != updates {
			return fmt.Errorf("got %d creates and %d updates, want %d and %d", f.creates, f.updates, creates, updates)
		}
		return nil
	}
}

// checkAccount checks the account that the state names, and that the state holds its token.
func (f *serviceAccountFake) checkAccount(check func(account fakeServiceAccount) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		attributes := s.RootModule().Resources[saContractResource].Primary.Attributes
		f.mu.Lock()
		defer f.mu.Unlock()
		account, ok := f.accounts[attributes["uuid"]]
		if !ok {
			return fmt.Errorf("Lightdash has no service account %q", attributes["uuid"])
		}
		if attributes["token"] != account.token {
			return fmt.Errorf("state token %q, want the token Lightdash issued, %q", attributes["token"], account.token)
		}
		return check(*account)
	}
}

func (f *serviceAccountFake) checkNoAccounts(*terraform.State) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.accounts) != 0 {
		return fmt.Errorf("Lightdash still has %d service accounts", len(f.accounts))
	}
	return nil
}

func serviceAccountContractConfig(f *serviceAccountFake, body string) string {
	return contractProviderBlock(f.url) + fmt.Sprintf(`
resource "lightdash_service_account" "test" {
%s
}
`, body)
}

func projectScopedServiceAccountBody(description string, expiresAt string, role string) string {
	return fmt.Sprintf(`
  description         = %q
  expires_at          = %q
  scopes              = ["system:member"]
  project_access      = [{ project_uuid = %q, role = %q }]
  deletion_protection = false
`, description, expiresAt, contractProjectUUID, role)
}

func TestContractServiceAccountLifecycle(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newServiceAccountFake(t)
	var firstUUID string
	sameUUID := resource.TestCheckResourceAttrWith(saContractResource, "uuid", func(uuid string) error {
		if uuid != firstUUID {
			return fmt.Errorf("uuid %q, want %q kept by an in-place update", uuid, firstUUID)
		}
		return nil
	})

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             f.checkNoAccounts,
		Steps: []resource.TestStep{
			{
				Config: serviceAccountContractConfig(f, projectScopedServiceAccountBody("reporting-bot", "2099-01-01T09:00:00+09:00", "viewer")),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrWith(saContractResource, "uuid", func(uuid string) error {
						firstUUID = uuid
						return nil
					}),
					resource.TestCheckResourceAttr(saContractResource, "id", "organizations/"+contractOrgUUID+"/service_accounts/55555555-5555-4555-8555-000000000001"),
					resource.TestCheckResourceAttr(saContractResource, "expires_at", "2099-01-01T09:00:00+09:00"),
					resource.TestCheckResourceAttrSet(saContractResource, "user_uuid"),
					resource.TestMatchResourceAttr(saContractResource, "token", regexp.MustCompile(`^ldsvc_`)),
					f.checkAccount(func(account fakeServiceAccount) error {
						if len(account.grants) != 1 || account.grants[0]["role"] != "viewer" {
							return fmt.Errorf("grants %v, want one viewer grant", account.grants)
						}
						return nil
					}),
					f.checkRequests(1, 0),
				),
			},
			{
				Config: serviceAccountContractConfig(f, projectScopedServiceAccountBody("reporting-bot", "2099-01-01T00:00:00Z", "viewer")),
				Check: resource.ComposeTestCheckFunc(
					sameUUID,
					resource.TestCheckResourceAttr(saContractResource, "expires_at", "2099-01-01T00:00:00Z"),
					f.checkAccount(func(fakeServiceAccount) error { return nil }),
					f.checkRequests(1, 1),
				),
			},
			{
				Config: serviceAccountContractConfig(f, projectScopedServiceAccountBody("reporting-bot-v2", "2099-01-01T00:00:00Z", "interactive_viewer")),
				Check: resource.ComposeTestCheckFunc(
					sameUUID,
					f.checkAccount(func(account fakeServiceAccount) error {
						if account.description != "reporting-bot-v2" || len(account.grants) != 1 || account.grants[0]["role"] != "interactive_viewer" {
							return fmt.Errorf("account %+v, want the new description and an interactive_viewer grant", account)
						}
						return nil
					}),
					f.checkRequests(1, 2),
				),
			},
			{
				Config: serviceAccountContractConfig(f, `
  description         = "reporting-bot-v2"
  expires_at          = "2099-01-01T00:00:00Z"
  scopes              = ["system:viewer"]
  deletion_protection = false
`),
				Check: resource.ComposeTestCheckFunc(
					sameUUID,
					resource.TestCheckNoResourceAttr(saContractResource, "project_access.#"),
					f.checkAccount(func(account fakeServiceAccount) error {
						if len(account.grants) != 0 || !slices.Equal(account.scopes, []string{"system:viewer"}) {
							return fmt.Errorf("account %+v, want system:viewer and no grants", account)
						}
						return nil
					}),
					f.checkRequests(1, 3),
				),
			},
			{
				Config: serviceAccountContractConfig(f, fmt.Sprintf(`
  description         = "reporting-bot-v2"
  expires_at          = "2099-01-01T00:00:00Z"
  role_uuid           = %q
  deletion_protection = false
`, contractOrgRoleUUID)),
				Check: resource.ComposeTestCheckFunc(
					sameUUID,
					resource.TestCheckNoResourceAttr(saContractResource, "scopes.#"),
					f.checkAccount(func(account fakeServiceAccount) error {
						if account.roleUUID != contractOrgRoleUUID {
							return fmt.Errorf("account %+v, want role %s", account, contractOrgRoleUUID)
						}
						return nil
					}),
					f.checkRequests(1, 4),
				),
			},
			{
				Config: serviceAccountContractConfig(f, fmt.Sprintf(`
  description         = "reporting-bot-v2"
  expires_at          = "2099-06-01T00:00:00Z"
  role_uuid           = %q
  deletion_protection = false
`, contractOrgRoleUUID)),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(saContractResource, "uuid", "55555555-5555-4555-8555-000000000002"),
					f.checkAccount(func(account fakeServiceAccount) error {
						if !account.expiresAt.Equal(time.Date(2099, 6, 1, 0, 0, 0, 0, time.UTC)) {
							return fmt.Errorf("expiresAt %v, want 2099-06-01", account.expiresAt)
						}
						return nil
					}),
					func(*terraform.State) error {
						f.mu.Lock()
						defer f.mu.Unlock()
						if _, ok := f.accounts[firstUUID]; ok || len(f.accounts) != 1 {
							return fmt.Errorf("replacement must revoke %s, accounts: %v", firstUUID, f.accounts)
						}
						return nil
					},
					f.checkRequests(2, 4),
				),
			},
		},
	})
}

func TestContractServiceAccountNeverExpires(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newServiceAccountFake(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             f.checkNoAccounts,
		Steps: []resource.TestStep{
			{
				Config: serviceAccountContractConfig(f, `
  description         = "mcp"
  scopes              = ["system:viewer"]
  deletion_protection = false
`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckNoResourceAttr(saContractResource, "expires_at"),
					f.checkAccount(func(account fakeServiceAccount) error {
						if account.expiresAt != nil {
							return fmt.Errorf("expiresAt %v, want null", account.expiresAt)
						}
						return nil
					}),
				),
			},
		},
	})
}

func TestContractServiceAccountImportCannotRecoverToken(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newServiceAccountFake(t)
	config := serviceAccountContractConfig(f, projectScopedServiceAccountBody("reporting-bot", "2099-01-01T00:00:00Z", "viewer"))
	importID := func(s *terraform.State) (string, error) {
		return s.RootModule().Resources[saContractResource].Primary.Attributes["id"], nil
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config},
			{
				Config:                  config,
				ResourceName:            saContractResource,
				ImportState:             true,
				ImportStateIdFunc:       importID,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"token", "deletion_protection"},
			},
			{
				Config:            config,
				ResourceName:      saContractResource,
				ImportState:       true,
				ImportStateIdFunc: importID,
				ImportStateCheck: func(states []*terraform.InstanceState) error {
					attributes := states[0].Attributes
					if attributes["token"] != "" || attributes["deletion_protection"] != "true" {
						return fmt.Errorf("import must leave token empty and protect the account, got token %q and deletion_protection %q", attributes["token"], attributes["deletion_protection"])
					}
					return nil
				},
			},
			{
				Config:        config,
				ResourceName:  saContractResource,
				ImportState:   true,
				ImportStateId: "organizations/88888888-8888-4888-8888-888888888888/service_accounts/55555555-5555-4555-8555-000000000001",
				ExpectError:   regexp.MustCompile(`is\s+in\s+another\s+organization`),
			},
		},
	})
}

func TestContractServiceAccountDeletionProtection(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newServiceAccountFake(t)
	config := func(protected bool) string {
		return serviceAccountContractConfig(f, fmt.Sprintf(`
  description         = "mcp"
  scopes              = ["system:viewer"]
  deletion_protection = %t
`, protected))
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             f.checkNoAccounts,
		Steps: []resource.TestStep{
			{Config: config(true)},
			{
				Config:      config(true),
				Destroy:     true,
				ExpectError: regexp.MustCompile(`Deletion\s+Protection\s+Enabled`),
			},
			{
				Config: config(false),
				Check:  f.checkRequests(1, 1),
			},
		},
	})
}

func TestContractServiceAccountRecreatesRevokedAccount(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newServiceAccountFake(t)
	config := serviceAccountContractConfig(f, `
  description         = "mcp"
  scopes              = ["system:viewer"]
  deletion_protection = false
`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             f.checkNoAccounts,
		Steps: []resource.TestStep{
			{Config: config},
			{
				PreConfig: f.revokeAll,
				Config:    config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(saContractResource, "uuid", "55555555-5555-4555-8555-000000000002"),
					f.checkAccount(func(fakeServiceAccount) error { return nil }),
					f.checkRequests(2, 0),
				),
			},
		},
	})
}

func TestContractServiceAccountRejectsInvalidConfigAtPlan(t *testing.T) {
	skipInAcceptanceMode(t)
	f := newServiceAccountFake(t)
	cases := map[string]struct {
		body string
		want string
	}{
		"scopes and role_uuid": {
			body: `scopes = ["system:viewer"]
  role_uuid = "role"`,
			want: `Set\s+exactly\s+one\s+of\s+scopes\s+or\s+role_uuid`,
		},
		"no permissions": {
			body: ``,
			want: `Set\s+exactly\s+one\s+of\s+scopes\s+or\s+role_uuid`,
		},
		"project_access without system:member": {
			body: `scopes = ["system:viewer"]
  project_access = [{ project_uuid = "p", role = "viewer" }]`,
			want: `project_access\s+requires\s+scopes`,
		},
		"project_access with role_uuid": {
			body: `role_uuid = "role"
  project_access = [{ project_uuid = "p", role = "viewer" }]`,
			want: `project_access\s+requires\s+scopes`,
		},
		"system:member without project_access": {
			body: `scopes = ["system:member"]`,
			want: `needs\s+at\s+least\s+one\s+project_access`,
		},
		"empty project_access": {
			body: `scopes = ["system:member"]
  project_access = []`,
			want: `must\s+hold\s+at\s+least\s+one\s+project`,
		},
		"grant with role and role_uuid": {
			body: `scopes = ["system:member"]
  project_access = [{ project_uuid = "p", role = "viewer", role_uuid = "role" }]`,
			want: `exactly\s+one\s+of\s+role\s+or\s+role_uuid`,
		},
		"grant without a role": {
			body: `scopes = ["system:member"]
  project_access = [{ project_uuid = "p" }]`,
			want: `exactly\s+one\s+of\s+role\s+or\s+role_uuid`,
		},
		"duplicate project": {
			body: `scopes = ["system:member"]
  project_access = [{ project_uuid = "p", role = "viewer" }, { project_uuid = "p", role = "editor" }]`,
			want: `appears\s+more\s+than\s+once`,
		},
		"unknown project role": {
			body: `scopes = ["system:member"]
  project_access = [{ project_uuid = "p", role = "Viewer" }]`,
			want: `Invalid\s+Project\s+Role`,
		},
		"scim scope": {
			body: `scopes = ["scim:manage"]`,
			want: `"scim:manage"\s+is\s+not\s+one\s+of`,
		},
		"system:member with another scope": {
			body: `scopes = ["system:member", "system:viewer"]
  project_access = [{ project_uuid = "p", role = "viewer" }]`,
			want: `cannot\s+be\s+combined`,
		},
		"empty scopes": {
			body: `scopes = []`,
			want: `must\s+hold\s+at\s+least\s+one\s+scope`,
		},
		"expires_at without a zone": {
			body: `scopes = ["system:viewer"]
  expires_at = "2027-01-01 00:00:00"`,
			want: `must\s+be\s+an\s+RFC\s+3339\s+timestamp`,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config: serviceAccountContractConfig(f, `
  description         = "invalid"
  deletion_protection = false
  `+tc.body),
						PlanOnly:    true,
						ExpectError: regexp.MustCompile(tc.want),
					},
				},
			})
		})
	}
	if err := f.checkRequests(0, 0)(nil); err != nil {
		t.Fatal(err)
	}
}
