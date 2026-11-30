resource "lightdash_results_cache_settings" "test" {
  project_uuid = data.lightdash_project.test.project_uuid

  cache_enabled     = true
  cache_ttl_seconds = 3600
}
