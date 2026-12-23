resource "lightdash_service_account" "test" {
  description         = "test (Acceptance Test - service account lifecycle updated)"
  expires_at          = "2099-01-01T00:00:00Z"
  scopes              = ["system:viewer"]
  deletion_protection = false
}
