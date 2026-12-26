-- Imported entries have a date and a duration but no clock time. They are stored
-- from 00:00 in the member's timezone, so several can share the same start. They
-- therefore stay out of the overlap constraint, and the API never shows the times.
--
-- Existing imports are deleted, not converted: import the workbooks again. The
-- batches go too, or the same files would be rejected as already imported.
DELETE FROM timesheet_imports;
DROP TABLE imported_time_entries;

ALTER TABLE time_entries
    DROP CONSTRAINT time_entries_source_type_valid,
    DROP CONSTRAINT time_entries_completed_entries_do_not_overlap,
    ADD COLUMN import_id UUID REFERENCES timesheet_imports(id) ON DELETE CASCADE;

ALTER TABLE time_entries
    ADD CONSTRAINT time_entries_source_type_valid
        CHECK (source_type IN ('MANUAL', 'TIMER', 'IMPORTED')),
    ADD CONSTRAINT time_entries_import_valid
        CHECK ((source_type = 'IMPORTED') = (import_id IS NOT NULL)),
    ADD CONSTRAINT time_entries_completed_entries_do_not_overlap
        EXCLUDE USING gist (
            user_id WITH =,
            tstzrange(started_at, ended_at, '[)') WITH &&
        )
        WHERE (status = 'STOPPED' AND source_type <> 'IMPORTED');

CREATE INDEX time_entries_import_idx ON time_entries (import_id) WHERE import_id IS NOT NULL;
