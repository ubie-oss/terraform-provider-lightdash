# Service accounts can be imported by specifying the resource identifier. The token cannot be imported.
terraform import lightdash_service_account.example "organizations/${organization_uuid}/service_accounts/${service_account_uuid}"
