-- Imports are deleted, as in the up migration. Deleting a batch cascades to its entries.
DELETE FROM timesheet_imports;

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

ALTER TABLE time_entries
    DROP CONSTRAINT time_entries_import_valid,
    DROP CONSTRAINT time_entries_source_type_valid,
    DROP CONSTRAINT time_entries_completed_entries_do_not_overlap,
    DROP COLUMN import_id;

ALTER TABLE time_entries
    ADD CONSTRAINT time_entries_source_type_valid
        CHECK (source_type IN ('MANUAL', 'TIMER')),
    ADD CONSTRAINT time_entries_completed_entries_do_not_overlap
        EXCLUDE USING gist (
            user_id WITH =,
            tstzrange(started_at, ended_at, '[)') WITH &&
        )
        WHERE (status = 'STOPPED');
