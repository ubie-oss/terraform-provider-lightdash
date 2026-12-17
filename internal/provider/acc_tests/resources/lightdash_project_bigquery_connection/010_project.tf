resource "lightdash_project" "test" {
  name                = "tf-acc-bigquery-connection"
  type                = "DEFAULT"
  dbt_version         = "latest"
  deletion_protection = false
}
