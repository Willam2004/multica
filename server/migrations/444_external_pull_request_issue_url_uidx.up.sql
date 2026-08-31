CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS external_pull_request_workspace_id_issue_id_provider_html_url_key ON external_pull_request (workspace_id, issue_id, provider, html_url);
