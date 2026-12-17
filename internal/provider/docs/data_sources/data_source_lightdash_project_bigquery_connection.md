Reads the BigQuery warehouse connection of a Lightdash project. It returns only the managed, non-sensitive settings. The service account key is never returned, so the key and its ID are not attributes of this data source.

Use it to check the connection Lightdash holds, for example after an apply. Per-role and agent limits, and other unmanaged fields, are not returned.

If the project has no warehouse connection, the read fails. It also fails when the project is linked to organization warehouse credentials. Create the `lightdash_project_bigquery_connection` resource for the project, or import the existing connection.
