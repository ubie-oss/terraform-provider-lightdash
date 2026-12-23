resource "lightdash_service_account" "reporting_bot" {
  description = "reporting-bot"
  scopes      = ["system:member"]

  project_access = [
    {
      project_uuid = "xxxxxxxx-xxxxxxxxxx-xxxxxxxxx"
      role         = "viewer"
    },
  ]

  deletion_protection = true
}

resource "lightdash_service_account" "ci_deployer" {
  description         = "ci-deployer"
  role_uuid           = "xxxxxxxx-xxxxxxxxxx-xxxxxxxxx"
  expires_at          = "2027-01-01T00:00:00Z"
  deletion_protection = false

  lifecycle {
    create_before_destroy = true
  }
}

resource "google_secret_manager_secret_version" "reporting_bot_token" {
  secret                 = "projects/my-project/secrets/LIGHTDASH_SERVICE_ACCOUNT_TOKEN"
  secret_data_wo         = lightdash_service_account.reporting_bot.token
  secret_data_wo_version = 1
}
