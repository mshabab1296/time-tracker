CREATE TABLE jira_connections (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL UNIQUE REFERENCES organizations(id) ON DELETE RESTRICT,
    created_by_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    site_url TEXT NOT NULL,
    webhook_secret TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT jira_connections_site_url_not_blank CHECK (btrim(site_url) <> ''),
    CONSTRAINT jira_connections_secret_length CHECK (length(webhook_secret) >= 32),
    CONSTRAINT jira_connections_org_id_unique UNIQUE (organization_id, id)
);

CREATE TABLE jira_ticket_links (
    connection_id UUID NOT NULL,
    organization_id UUID NOT NULL,
    external_issue_id TEXT NOT NULL,
    ticket_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (connection_id, external_issue_id),
    CONSTRAINT jira_ticket_links_issue_id_not_blank CHECK (length(external_issue_id) BETWEEN 1 AND 100),
    CONSTRAINT jira_ticket_links_connection_fk FOREIGN KEY (organization_id, connection_id)
        REFERENCES jira_connections (organization_id, id) ON DELETE CASCADE,
    CONSTRAINT jira_ticket_links_ticket_fk FOREIGN KEY (organization_id, ticket_id)
        REFERENCES tickets (organization_id, id) ON DELETE RESTRICT,
    CONSTRAINT jira_ticket_links_connection_ticket_unique UNIQUE (connection_id, ticket_id)
);
