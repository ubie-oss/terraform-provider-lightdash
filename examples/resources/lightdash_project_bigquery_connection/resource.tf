# Requires Terraform 1.11 or later for write-only arguments.
# The service account key is read from Google Secret Manager as an ephemeral value,
# so it is never written to Terraform state or plans.
ephemeral "google_secret_manager_secret_version" "bigquery_key" {
  project = "my-gcp-project"
  secret  = "lightdash-bigquery-service-account-key"
}

resource "lightdash_project_bigquery_connection" "example" {
  project_uuid = "00000000-0000-0000-0000-000000000000"

  gcp_project = "my-gcp-project"
  dataset     = "analytics"
  location    = "US"

  require_user_credentials = false
  allow_user_credentials   = false

  service_account_key = ephemeral.google_secret_manager_secret_version.bigquery_key.secret_data

  timeout_seconds      = 300
  priority             = "interactive"
  maximum_bytes_billed = 1000000000

  deletion_protection = true

  # Terraform is the only source of truth: every setting above must be set,
  # and changes made in the Lightdash UI are overwritten on the next apply.
  authoritative = true
}
