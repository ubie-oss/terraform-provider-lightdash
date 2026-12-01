resource "lightdash_results_cache_settings" "test" {
  project_uuid = data.lightdash_project.test.project_uuid

  cache_enabled     = true
  cache_ttl_seconds = 7200
}

data "lightdash_results_cache_settings" "test" {
  project_uuid = lightdash_results_cache_settings.test.project_uuid

  depends_on = [lightdash_results_cache_settings.test]
}
