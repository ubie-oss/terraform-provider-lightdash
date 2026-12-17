# The key is a dummy. BigQuery rejects it in the connection test, so Lightdash must save nothing.
resource "lightdash_project_bigquery_connection" "test" {
  project_uuid             = lightdash_project.test.project_uuid
  gcp_project              = "tf-acc-dummy-project"
  dataset                  = "tf_acc_dummy"
  require_user_credentials = false
  allow_user_credentials   = false
  service_account_key_wo = jsonencode({
    type           = "service_account"
    client_email   = "tf-acc-dummy@tf-acc-dummy-project.iam.gserviceaccount.com"
    private_key_id = "tf-acc-dummy-key-id"
    private_key    = "placeholder-not-a-real-key"
  })
  deletion_protection = false
}
