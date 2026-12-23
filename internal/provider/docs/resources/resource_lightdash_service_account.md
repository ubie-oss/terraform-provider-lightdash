Manages a Lightdash service account, a non-human principal whose `ldsvc_...` token authenticates to the Lightdash API. Service accounts require a licensed Lightdash instance and a provider API token with permission to manage the organization. Lightdash must also accept API key authentication on the endpoints that create and delete service accounts. Lightdash 0.3167.0 accepts only a browser session on them, so create and destroy fail there with status 401.

Set exactly one of `scopes` or `role_uuid`. Use organization scopes or a custom organization role (`role_uuid`) for organization-wide access. For access to specific projects only, set `scopes = ["system:member"]` (cannot be combined with other scopes) and specify at least one entry in `project_access`.

Changes to `description`, `scopes`, `role_uuid`, and `project_access` update the account in place and keep its token. Lightdash sets `expires_at` only on creation, so adding, removing, or changing `expires_at` to a different instant replaces the account and its token. To rotate the token, replace the resource (for example, with `terraform apply -replace`). Because replacement destroys the old account, `deletion_protection` must be `false` in state beforehand (apply `deletion_protection = false` first if it is currently `true`). Use `lifecycle { create_before_destroy = true }` to keep the old token working until the new one is created.

Terraform stores `token` in state as a sensitive attribute, similar to `client_secret` on `lightdash_oauth_application`. To write it to a secret store, pass it to a write-only argument such as `secret_data_wo` on `google_secret_manager_secret_version` and increment its version argument when the token is replaced.

Import cannot recover `token`, because Lightdash returns it only on creation. After import, `token` remains `null` until the resource is replaced. Imported resources default to `deletion_protection = true`.

Lightdash does not support an idempotency key for service account creation, and the provider does not retry create requests. If a create times out, check the service accounts in Lightdash before re-applying, and import or revoke any account that was created.
