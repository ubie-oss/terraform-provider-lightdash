resource "lightdash_service_account" "test" {
  description = "test (Acceptance Test - service account lifecycle updated)"
  expires_at  = "2099-01-01T00:00:00Z"
  scopes      = ["system:member"]
  project_access = [
    {
      project_uuid = data.lightdash_project.test.project_uuid
      role         = "interactive_viewer"
    },
  ]
  deletion_protection = false
}
