resource "lightdash_results_cache_settings" "example" {
  project_uuid = "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"

  cache_enabled     = true
  cache_ttl_seconds = 3600
}
