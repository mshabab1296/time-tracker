CREATE TABLE timesheet_imports (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    source TEXT NOT NULL CHECK (source = 'QUIDLO'),
    file_sha256 TEXT NOT NULL,
    imported_by UUID NOT NULL REFERENCES users(id),
    row_count INTEGER NOT NULL CHECK (row_count > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (organization_id, source, file_sha256)
);

CREATE TABLE imported_time_entries (
    id UUID PRIMARY KEY,
    import_id UUID NOT NULL REFERENCES timesheet_imports(id) ON DELETE CASCADE,
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id),
    project_id UUID NOT NULL REFERENCES projects(id),
    entry_date DATE NOT NULL,
    description VARCHAR(200) NOT NULL CHECK (length(trim(description)) > 0),
    duration_seconds BIGINT NOT NULL CHECK (duration_seconds > 0),
    source_row INTEGER NOT NULL CHECK (source_row > 0),
    source_tags TEXT NOT NULL DEFAULT '',
    UNIQUE (import_id, source_row)
);

CREATE INDEX imported_time_entries_member_date_idx
    ON imported_time_entries (organization_id, user_id, entry_date DESC);
CREATE INDEX imported_time_entries_date_idx
    ON imported_time_entries (organization_id, entry_date DESC);
