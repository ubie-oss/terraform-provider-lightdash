Manages a Lightdash service account, a non-human principal whose `ldsvc_...` token authenticates to the Lightdash API. Service accounts need a licensed Lightdash instance, and the provider's API token must be able to manage the organization.

Set `scopes` or `role_uuid` for organization-wide access. For access to some projects only, set `scopes = ["system:member"]` and list the projects in `project_access`.

Changes to `description`, `scopes`, `role_uuid` and `project_access` update the account in place and keep its token. Lightdash sets `expires_at` only when it creates a token, so changing `expires_at` replaces the account and its token. To rotate the token, replace the resource, for example with `terraform apply -replace`. A replacement destroys the old account, so it needs `deletion_protection = false`. Add `create_before_destroy` to keep the old token working until the new one exists.

Terraform stores `token` in the state, like `client_secret` of `lightdash_oauth_application`. To hand it to a secret store, pass it to a write-only argument such as `secret_data_wo` of `google_secret_manager_secret_version`, and bump that resource's version when the token is replaced.

Import cannot recover the token, because Lightdash returns it only on creation. After an import, `token` stays empty until the resource is replaced. Imported resources default to `deletion_protection = true`.

Lightdash has no idempotency key for creating a service account, and the provider never retries the request. If a create times out, check the service accounts in Lightdash before you apply again, then import or revoke any account it created.
