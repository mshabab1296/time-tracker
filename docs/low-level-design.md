# TimeTracker V1 — Low-Level Design

## 1. Data-Model Conventions

### LLD-1 Primary keys

All persistent entities shall use UUID primary keys rather than sequential numeric IDs. UUIDs may be safely exposed in API paths and responses without revealing record counts or relying on database-local sequences.

UUIDv7 shall be used because its roughly time-ordered values are friendlier to PostgreSQL indexes than fully random UUIDv4 values.




### LLD-2 Timestamp storage

All timestamps shall be stored in PostgreSQL as UTC `timestamptz` values. Conversion to a user's or organization's configured timezone shall occur only when interpreting input, displaying data, or generating reports.



### LLD-3 Standard audit timestamps

Every core persistent table shall include UTC `created_at` and `updated_at` timestamps for traceability and debugging.



### LLD-4 Email identity

User email addresses shall be normalized to lowercase and enforced as case-insensitively unique at the database level.



## 2. Membership Model

### LLD-5 Unique membership

The database shall enforce a unique `(organization_id, user_id)` constraint. A user may belong to many organizations, but may have only one membership—and therefore one role—within any one organization.



### LLD-6 Membership roles

The membership `role` column shall be constrained to the three V1 values: `ADMIN`, `MANAGER` and `MEMBER`.

An Admin may change a current Member to Manager or a Manager to Member via `PATCH /api/v1/organizations/{organizationID}/members/{userID}/role` with `{"role":"MANAGER"}` or `{"role":"MEMBER"}`. The API rejects granting or changing the Admin role. The membership update and `MEMBER_PROMOTED` or `MEMBER_DEMOTED` audit record (before/after role) commit atomically. Repeated requests for the current role are successful no-ops; project assignments and entries are preserved. Demotion locks the membership and uses the same user advisory lock as timer writes; it returns `409 ROLE_CHANGE_HAS_ACTIVE_TIMER` if a running or paused timer in the organization references an unassigned project. Operational writes hold a shared membership lock until commit so a demotion either waits for an authorized write to finish or causes it to fail authorization. The frontend refreshes membership roles on focus and while visible, resets privileged views when the role changes, and ignores stale resource responses.

Operational authorization allows Admin and Manager; team membership mutations and organization invitation administration, Jira connection management and organization settings remain strictly Admin-only. Read-only roster access is permitted for operational selectors. Migration 000013 adds the role; its down migration converts Managers to Members to avoid granting additional privileges.



## 3. Project Assignment Model

### LLD-7 Project assignments

Project assignments shall be stored in a separate `project_assignments` table. The database shall enforce a unique `(project_id, user_id)` constraint so a Member cannot be assigned to the same project more than once.



## 4. Time-entry Tags

### LLD-8 Tag links

A many-to-many `time_entry_tags` table shall link tags to time entries. The database shall enforce a unique `(time_entry_id, tag_id)` constraint so the same tag cannot be attached to an entry more than once.



## 5. Timer Model

### LLD-9 Time-entry statuses

The `time_entries.status` column shall be constrained to the V1 values: `RUNNING`, `PAUSED`, and `STOPPED`.



### LLD-10 Timer-event types

The `timer_events.event_type` column shall be constrained to the V1 values: `START`, `PAUSE`, `RESUME`, and `STOP`.



### LLD-11 Single active timer

PostgreSQL shall enforce the one-active-timer rule with a partial unique index on `time_entries(user_id)` for rows whose status is `RUNNING` or `PAUSED`. This database-level constraint prevents concurrent requests from creating multiple active timers for a user.



### LLD-12 Non-overlapping time

For completed manual and timer entries, PostgreSQL shall enforce non-overlap per user with an exclusion constraint over the entry's time range. Imported entries use synthetic timestamps and are excluded from that constraint and application overlap checks. Operations involving an active timer shall use transactional validation so they cannot create an overlapping manual entry or inconsistent live timer state.



## 6. Referential Integrity

### LLD-13 Foreign-key deletion behavior

Foreign keys shall prevent deletion of a project, ticket, or tag while an existing time entry references it. Cascading deletion is permitted for dependent join records such as `project_assignments`, `time_entry_tags`, and `time_entry_tickets` when their parent entry is deleted. Hard-deleting a time entry shall cascade-delete its timer events, tag links, and ticket links; its audit record remains as a non-foreign-key historical record.



## 7. Audit Model

### LLD-14 Lean audit records

An append-only `audit_logs` table shall record the actor, action, target entity, target identifier, and timestamp for audited operations. For relevant edits, a `JSONB` metadata field shall store only changed fields and their before/after values. V1 shall not store complete snapshots for every action.



## 8. Session Model

### LLD-15 Session credential storage

The database shall store only a cryptographic hash of each session identifier. The raw session identifier shall exist only in the browser's Secure, HttpOnly cookie and shall not be persisted in application-readable browser storage.



## 9. Email-action Tokens

### LLD-16 Token storage and single use

Email-verification, password-reset, and invitation tokens shall be stored only as cryptographic hashes. Each token shall become invalid after successful use or expiry.



### LLD-17 Email-action expiry

Password-reset tokens shall expire after one hour. Email-verification tokens shall expire after 24 hours. Invitation expiry remains seven days as defined in the functional requirements.

### LLD-18 Timer-event sequence validation

The Go service shall transactionally validate the event sequence `START → (PAUSE → RESUME)* → STOP`. This behavior shall not rely on database triggers.

### LLD-19 Duration representation

Tracked duration shall be stored internally as integer seconds. The UI shall display duration using minute-level precision.

### LLD-20 Timezone identifiers

User and organization timezones shall use IANA timezone identifiers, such as `Asia/Kolkata`, rather than fixed UTC offsets.

### LLD-21 Name length

Organization, project, and tag names shall be limited to 100 characters.

### LLD-22 Password hashing

Passwords shall use Argon2id hashing. Its parameters shall be configuration-driven so they can be upgraded later.

### LLD-23 Session activity

Each session shall store `last_seen_at` and `expires_at` to enforce 24-hour inactivity expiry and support revocation.

### LLD-24 Organization consistency

Each time entry shall store a direct `organization_id` foreign key in addition to `user_id` and `project_id`. Before saving an entry, the Go service shall transactionally verify that its user membership, project, optional tickets, tags, and organization all belong to the same organization.

## 10. Invitation Model

### LLD-25 Invitation lifecycle records

Invitation records shall be retained and use the statuses `PENDING`, `ACCEPTED`, `DECLINED`, `EXPIRED`, and `CANCELLED`.

### LLD-26 Pending-invitation uniqueness and expiry

PostgreSQL shall enforce at most one pending invitation for a normalized email and organization using a partial unique index. Invitation expiry shall be evaluated lazily when an invitation is viewed, resent, or accepted; V1 requires no expiration scheduler.

## 11. Timer-entry Representation

### LLD-27 Entry source type

The `time_entries.source_type` column shall be constrained to `MANUAL` or `TIMER`.

### LLD-28 Manual and timer data

All entries shall use universal `started_at` and `ended_at` columns. A timer Stop action sets `ended_at`.

Manual entries have start/end timestamps and no timer-event rows. Timer entries also retain timer-event history. A completed timer entry must have one `START` and one `STOP` event.

### LLD-29 Event ordering

Each timer event shall include a `sequence_number` unique within its time entry, in addition to its timestamp, so ordering is unambiguous.

### LLD-30 Timer actions and retries

Timer actions shall use explicit endpoints: `POST /api/v1/timer/start`, `/pause`, `/resume`, and `/stop`.

V1 shall not use an `Idempotency-Key` header or persisted request-result table. Instead, transactional row locking and state-aware behavior shall make retries safe: a repeated action returns the existing valid outcome without creating a duplicate event.

## 12. Query and Storage Optimizations

### LLD-31 Query indexes

The `time_entries` table shall have indexes for `(organization_id, started_at)` and `(user_id, started_at)`. The `time_entry_tags` table shall have a tag-first index to support tag-filtered reports. A ticket-first index on `time_entry_tickets(ticket_id, time_entry_id)` shall support ticket-filtered reports and deletion-reference checks.

### LLD-32 API pagination

API lists shall use `limit`/ `offset` pagination.

## 13. Profile-picture Storage

### LLD-33 Object key and upload validation

The user record shall store only the profile-picture object-storage key, not a provider-specific URL. Uploads shall pass through the Go API for validation before they are stored.

V1 accepts only JPEG, PNG, or WebP images with a maximum size of 5 MB. Replacing a profile picture shall delete the prior stored object after the new upload succeeds.

## 14. CSRF Protection

### LLD-34 Cookie settings and CSRF tokens

Session cookies shall use `Secure`, `HttpOnly`, and `SameSite=Lax` attributes.

The backend shall issue a CSRF token with authenticated user context and require that token in an `X-CSRF-Token` header for state-changing cookie-authenticated requests.



## 15. API Representation

### LLD-35 JSON naming

Public API request and response bodies shall use camelCase JSON field names, such as `startedAt` and `organizationId`. PostgreSQL columns shall remain snake_case.



### LLD-36 Universal response envelope

Every API response shall use the same top-level JSON shape:

```json
{
  "data": {},
  "error": null,
  "meta": {}
}
```

For a successful single-resource response, `data` contains that resource. For a successful list response, `data` contains an array of resources. For a failure, `data` is `null` and `error` contains a stable machine-readable `code`, safe human-readable `message`, and optional structured `details`. Raw Go, SQL, or internal implementation errors shall never be returned to clients.



### LLD-37 Origin and CORS policy

In production, Kubernetes Ingress shall serve the frontend and `/api/v1` from the same HTTPS origin. CORS shall be enabled only for explicitly configured local-development origins.



### LLD-38 Pagination metadata

For paginated list responses, `data` shall contain the resource array and `meta` shall contain `limit`, `offset`, and `total`. For non-paginated responses, `meta` shall be an empty object.

## 16. Ticket References

### LLD-39 Ticket identity and scope

The `tickets` table shall have an internal UUIDv7 primary key, `organization_id` and `created_by_user_id` foreign keys, required `reference` and `title`, and standard audit timestamps. The creator ID remains attached when their organization membership is removed. The ticket is organization-scoped, not a child of a TimeTracker project: a work item may be recorded under different TimeTracker projects without duplicating its ticket. V1 shall enforce case-insensitive reference uniqueness within an organization. Ticket references and titles shall be limited to 100 and 200 characters respectively.

The internal ID is the stable foreign-key target. V1 shall not use a Jira key, URL, or provider ID as its primary key. Jira Cloud uses a separate organization-scoped connection and external-identity mapping keyed by `(connection, external_issue_id)`; no Jira-specific columns are stored in `tickets`.
If two external sources later use the same display reference, uniqueness may be expanded to provider/connection scope without changing internal ticket IDs or existing entry links.

### LLD-40 Entry-ticket relationship

`time_entry_tickets` shall link entries and tickets many-to-many with a unique `(time_entry_id, ticket_id)` pair. The database shall enforce that a linked ticket and entry have the same `organization_id` through composite foreign keys. The Go service shall validate this rule, reject duplicate selections, and cap selected tickets per entry for new and edited active/completed entries. `ON DELETE RESTRICT` shall protect linked tickets; deleting an entry shall cascade-delete its links, not its tickets. A forward migration shall copy existing nullable `time_entries.ticket_id` values into the join table before dropping that column.

### LLD-41 Ticket API and search

The versioned organization-scoped API shall expose a paginated ticket list/search and create, update, and delete operations. Search shall be case-insensitive, parameterized, organization-filtered, and limited to the maximum API page size. The picker shall request five recent tickets for an empty query and a bounded result set for a typed query; it shall not preload every ticket. Entry detail and list responses shall include enough selected-ticket data to show its reference and title without a catalog-wide fetch.

The database shall index tickets by organization and recent creation order, and enforce the reference uniqueness rule. Further search indexing shall be chosen from observed query patterns rather than added speculatively. Ticket filtering shall use an `EXISTS` check on `time_entry_tickets` so detailed rows and overall totals are not duplicated. Ticket grouping shall place a multi-ticket entry in every matching ticket group; detailed exports shall include all ticket references and titles, and entries without tickets shall remain reportable.

### LLD-43 Jira Cloud issue creation import

An Admin configures one Jira Cloud connection for their organization. The connection stores the Jira site URL and a randomly generated webhook HMAC secret. The secret is returned only to an authenticated Admin for configuring Jira; it is never logged or included in ticket responses. Jira sends `jira:issue_created` to a connection-specific HTTPS endpoint with the `X-Hub-Signature` header. The receiver reads a bounded body, verifies the SHA-256 HMAC before processing the payload, and accepts only an issue ID, key, and summary within ticket limits. The site is selected by the connection ID and secret, not a client-supplied organization ID.

A transaction locks the connection, then inserts or finds the organization ticket by reference and records `(connection_id, external_issue_id, ticket_id)` under a unique constraint. Duplicate delivery for the same external issue ID succeeds without creating another ticket. Existing reference matches are linked without overwriting user-edited titles. Imported tickets use the connecting Admin as `created_by_user_id`, satisfying the existing required FK. Disconnecting removes the connection and its identity links but preserves tickets and time entries. V1 imports new issues only; it does not call Jira APIs, backfill, or synchronize changes or deletion.

### LLD-42 Authorization and audit

Ticket reads and selection require current organization membership. Only Admins and Managers may create, edit, or delete tickets in their organization; Members can read and select tickets. The linked-entry deletion restriction applies to all roles. Ticket creation, edits, and deletion shall be audited with the existing audit mechanism. Authorization shall be checked by the Go service against current membership, role, and creator ID; ownership alone shall not grant access after membership removal.

### LLD-45 Splitting an entry

`GET /api/v1/time-entries/{entryID}/split` returns the current entry or active timer with its `updatedAt`. `POST .../split/preview` returns both parts without saving. `POST .../split` saves them. All three require the entry owner; imported entries return `403 IMPORTED_ENTRY_READ_ONLY`. Preview and save share one planning function, which works on the timer-event history (or the single start/end range of a manual entry), so they cannot disagree. An unusable split point returns `400 INVALID_SPLIT`.

Both POST requests send `expectedUpdatedAt`; a different stored value returns `409 TIME_ENTRY_CHANGED`. This also makes a repeated save safe, because the first save changes the value. For a running timer the preview returns `asOf`, and the save sends it back so a new-task duration counts back from the moment the user confirmed.

The save runs in one transaction under the per-user advisory lock and a row lock. It first stops and shortens the original, which keeps its ID, then inserts the new entry, so the overlap constraint and the single-active-timer index hold throughout. Timer events are divided between the parts and renumbered, adding a `STOP` to the first part and a `START` to the second. The original is audited as `TIME_ENTRY_SPLIT`, with the new entry's ID and the changed status and end time, and the new entry as `TIME_ENTRY_CREATED`.

## 17. Historical timesheet imports

### LLD-44 Timesheet import and date-only entries

`timesheet_imports` stores the organization, source, SHA-256 workbook hash, importing Admin, row count, and creation time. `(organization_id, source, file_sha256)` prevents duplicate workbook imports. Source rows are stored in `time_entries` with `source_type = 'IMPORTED'` and a required `import_id`, which cascades on batch deletion. The source has no clock time, so `started_at` is a placeholder: midnight of the source date in the member's timezone, with `ended_at` the duration later. Several entries may share a start, so imported rows are outside the overlap exclusion constraint and never block timer or manual work. A row longer than 24 hours is rejected so it stays inside one day.

The current parser accepts a bounded XLSX upload with the `month,date,person,duration,tasks,project,tags` layout used by Quidlo exports. It skips rows without a date (including whole-period and month headings), validates dated work rows, interprets duration as decimal hours, and rounds each row to the nearest whole minute. Preview returns distinct source people, projects and tags across all pages, counts, duration, duplicate status, and the requested page of 20 rows. The upload must be resent for each preview page because workbooks are not retained on the server. Commit re-parses the same workbook, verifies every mapped ID belongs to the organization, and saves the batch, rows, newly created projects and tags, member assignments for new projects, audit records and unique time_entry_tags links in one PostgreSQL transaction. Skipped rows never create tags. Under a per-organization advisory lock, commit also matches rows by count against stored entries on member, project, date, description, and duration. Matches return `409 DUPLICATE_ENTRIES` unless the form field `duplicates=skip` is sent, which stores only the unmatched rows; a workbook with no new rows returns `409 IMPORT_ALREADY_EXISTS`. Only current organization Admins and Managers can preview, commit, list, or remove import batches.

Imported rows are exposed with `sourceType=IMPORTED`, `entryDate=YYYY-MM-DD`, and null `startedAt`/`endedAt`. The placeholder times are never returned or exported. They are read only: update and delete return `403 IMPORTED_ENTRY_READ_ONLY`. Entries on the same day are listed newest import first, in source file order, using `import_id` and then `id` as tie-breakers. Lists, totals, and reports use the same queries as other entries, so the date is derived from the stored start; it can move if the member's timezone changes or a report uses a different timezone. Ticket/tag filters exclude unlinked imported entries, and grouping places them under No ticket/Untagged. Detailed exports leave clock-time cells blank and show the source date.
