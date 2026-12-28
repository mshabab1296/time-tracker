# TimeTracker V1 — Functional Requirements

## 1. Purpose and Scope

TimeTracker is an organization-based application for recording working time and producing timesheets. V1 focuses on time tracking, organization membership, projects, ticket references, tags, and reports. It is not a task-management, payroll, attendance, or productivity-monitoring product.

## 2. Accounts and Authentication

### FR-1 Account access

1. The system shall let a user register, log in, and log out using an email address and password.
2. An email address shall uniquely identify a user account.
3. The system shall support a forgot-password/password-reset flow.
4. A newly registered user shall verify their email address before using the application.
5. A user shall be able to update their name and profile picture.
6. A user shall not be able to change their email address in V1.
7. A user shall not be able to delete their account in V1.
8. New passwords at registration and reset shall contain at least 8 characters, one uppercase letter, and one number. Login shall continue to accept existing passwords.
9. The registration form shall require matching Password and Confirm password fields. Password fields on registration, login, and reset screens shall offer an accessible show/hide button.
10. The web app shall offer System, Light, and Dark appearance choices in Settings. System shall be the default and follow the device theme; an explicit choice shall override it and persist on the current device.

## 3. Organizations and Membership

### FR-2 Organizations

1. A user shall be able to create an organization.
2. The creator of an organization shall become an Admin of that organization.
3. A user may belong to multiple organizations and shall be able to select an organization context for time tracking and reporting.
4. A user's role is scoped to an organization, not global: the same user may be an Admin in one organization and a Member in another.
5. An Admin shall be able to edit their organization's name and timezone.
6. Organization deletion is out of scope for V1.

### FR-3 Roles and permissions

1. V1 has three organization roles: `ADMIN`, `MANAGER` and `MEMBER`.
2. An Admin can manage members, projects, tags, all organization tickets, and organization reports in their own organization.
3. A Member can record and manage their own time, view their assigned projects, and use organization tags and tickets.
4. An Admin can view a current member's Tracker and completed entries, but cannot edit or delete that member's entries or operate their timer. Admins manage only their own entries.
5. Members cannot manage projects, tags, tickets, or other members.
6. An Admin may change a current Member to Manager or a Manager to Member. Existing Admin roles are protected and additional Admins cannot be created through team management. Multiple Managers are supported. Role changes preserve existing time entries, timers and project assignments, and do not affect memberships in other organizations. Demotion is blocked if a Manager has a running or paused timer on an unassigned project in that organization. Repeated requests for the current role are successful no-ops.
7. A Manager has all Admin operational permissions (project and assignment management, tags, tickets, organization-wide reporting, read-only access to other members’ trackers and entries, and timesheet imports), except team management, Jira integration, and settings of their current organization. The Manager may read the member roster for operational selectors but cannot invite, remove, change roles or view sent invitations. Managers retain their personal settings, personal invitations and ability to create their own organization.

### FR-4 Invitations and removal

1. An Admin shall be able to invite a person to their organization by email.
2. The system shall email an invitation link to the invitee. If the email belongs to an existing account, the invitation shall also appear in-app.
3. An invited person shall be able to accept or decline an invitation.
4. An invitation shall expire seven days after it is issued.
5. An Admin shall be able to resend a pending or expired invitation.
6. An Admin shall be able to cancel a pending invitation.
7. Resending shall refresh the existing invitation; it shall not create a second active invitation for the same organization and email.
8. The system shall reject an invitation when that email is already a member of the organization.
9. An existing account that opens a valid invitation link and signs in shall join the inviting organization automatically; pending invitations shall also be visible in-app for acceptance or decline.
10. A new account created with a valid invitation link for the same email shall be considered email-verified without a second verification email. On sign-in through that link, the user shall join the inviting organization.
9. Only an Admin can remove a Member or Manager. Members, Managers and Admins cannot leave an organization in V1, and Admin-transfer is out of scope.
10. Removing a Member or Manager removes only their membership; it does not delete the user account or their memberships in other organizations.
11. A removed Member's historical time entries shall remain unchanged and available in the organization's historical reports, but the removed Member shall no longer have organization access.
12. An Admin shall not remove a Member while that Member has a `RUNNING` or `PAUSED` timer. The timer must be stopped first.

## 4. Projects, Tickets, and Tags

### FR-5 Projects

1. Projects are organization-owned categories for recording time; they are not a project-management or task-management feature in V1.
2. An Admin or Manager shall be able to create, rename, and delete projects, and assign or remove project assignments for Members.
3. A Member shall only see and select projects assigned to them. An Admin or Manager shall be able to view all projects in their organization.
4. Assigning a project gives the Member immediate access; no acceptance flow is required.
5. Every time entry shall have exactly one project, and the user must be assigned to that project when creating the entry.
6. A project shall not be deletable while an existing time entry references it.
7. Deleting an unused project shall also remove all of its assignments.
8. An Admin or Manager shall not remove a project assignment while the Member has a `RUNNING` or `PAUSED` timer for that project.
9. Renaming a project shall be reflected everywhere, including historical time entries and reports that reference it.
10. A project name shall be required and unique within its organization, case-insensitively.

### FR-6 Tags

1. Tags belong to an organization and are available to every Member in that organization; tags are not assigned per Member or per Project.
2. An Admin or Manager shall be able to create, rename, and delete tags.
3. Members shall be able to select zero or more tags when starting a timer or creating a manual time entry.
4. Tags are optional; a time entry may have multiple tags.
5. A tag shall not be deletable while an existing time entry references it.
6. Renaming a tag shall be reflected everywhere, including historical time entries and reports that reference it.
7. A tag name shall be required and unique within its organization, case-insensitively.

### FR-6A Tickets

1. A ticket shall be an organization-owned reference to a specific piece of work, separate from reusable tags and from the TimeTracker project used to record time. V1 shall not manage ticket workflow, assignments, status, or comments.
2. A ticket shall have a required reference (for example, `FLOW-123`) and title. Its reference shall be unique within its organization, case-insensitively.
3. A time entry may reference zero or more tickets, and a ticket may be linked to many entries. Ticket selection shall be available when starting a timer, creating a manual entry, and editing an active or completed entry. Duplicate ticket selections on one entry are not allowed.
4. Renaming a ticket reference or title shall be reflected in entries and reports that reference it. A ticket with linked entries shall not be deletable, so historical reports retain their reference.
5. Ticket search and management lists shall be server-filtered and paginated; the time-entry picker shall not require downloading every ticket in the organization.
6. V1 tickets may be created in TimeTracker or imported when a connected Jira Cloud site sends a signed Issue Created webhook. Jira edits, deletions, historical backfill, other ticket boards, and bidirectional updates are deferred. The internal ticket ID shall remain provider-neutral.
7. Only an Admin or Manager may create, edit, or delete tickets in their organization. All current organization members may view and select its tickets, regardless of creator. Existing member-created tickets remain manageable by an Admin.
8. Deletion is blocked while any time entry references the ticket, regardless of who requests it. Removing the creator from the organization shall not delete the ticket or change historical entries; the former Member loses ticket-management access there.
9. An Admin or Manager may configure one Jira Cloud webhook connection per organization. The connection shall use a distinct secret, accept only authenticated Issue Created events, and create at most one ticket for each Jira issue ID even when Jira retries a delivery. A matching existing ticket reference may be linked without replacing its title. Disconnecting shall stop imports without deleting tickets or historical time entries.

## 5. Time Tracking

### FR-7 Timers

1. A user shall be able to start, pause, resume, and stop a timer.
2. Starting a timer shall create a time entry in the selected organization with a required short task description, one required assigned project, and optional tickets and tags.
3. A user shall have at most one active timer globally across all organizations. Both `RUNNING` and `PAUSED` timers are active.
4. A timer shall continue to run when the user's browser, application, or device is closed or disconnected.
5. Starting a timer always uses the current server time; a user cannot begin a timer at a past timestamp. Backdated work shall be recorded as a manual entry. The one exception is splitting an active timer (FR-9A), where the new task takes over time the timer has already recorded.
6. Timer statuses in V1 are `RUNNING`, `PAUSED`, and `STOPPED`.
7. A stopped timer becomes a completed time entry. Time spent while paused shall not contribute to its tracked duration.
8. The system shall retain the timer's start, pause, resume, and stop event history for a timer-generated entry.
9. A timer may be paused only while `RUNNING`, resumed only while `PAUSED`, and stopped while either `RUNNING` or `PAUSED`.
10. An active (`RUNNING` or `PAUSED`) timer shall not be deletable.
11. A user may change the task description, project, tickets, and tags of an active timer in V1, provided the user is assigned to the newly selected project.

### FR-8 Manual entries and entry validation

1. A user shall be able to create a manual time entry for any past date or the current date.
2. A manual entry may be entered as Start + End or Start + Duration; the system shall normalize both forms to one time-entry representation.
3. Manual-entry time values shall use minute-level precision in the user interface.
4. A time entry's start must be before its end, and its duration must be positive.
5. A time entry's start and end times may not be in the future.
6. A user's time entries shall not overlap. Adjacent entries are allowed.
7. This no-overlap rule applies to manual entries and timer-generated entries, including after edits.
8. A time entry may span midnight. When a report is grouped or filtered by day, its duration shall be allocated across the applicable report-day boundaries.
9. Every new time entry, including a manual entry, shall require a non-blank task description of at most 200 characters. Existing entries without a recorded description shall be marked as unspecified during migration.
10. A manual entry may optionally reference multiple tickets from its organization.

### FR-9 Entry management

1. A Member shall be able to view, edit, and delete their own completed entries.
2. An Admin or Manager shall be able to view a current Member's completed entries but not edit or delete them.
3. For a completed timer-generated entry, only the owner shall be able to edit timer event timestamps.
4. They shall be able to add or remove `PAUSE` + `RESUME` event pairs. The `START` and `STOP` events are mandatory.
5. Edited timer events shall remain chronologically ordered and form a valid event sequence. The system shall recalculate duration and revalidate the no-overlap and no-future-time rules.
6. A Member cannot view or manage another Member's entries. An Admin or Manager may use a read-only member selector on Tracker to see a current member's active timer, daily completed entries, and weekly totals. The default "Me" selection retains the viewer's own timer and entry controls.
7. The entry owner may reassign a completed entry to a different project and add or remove its tickets and tags. The entry owner must be assigned to the selected project; every ticket must belong to the entry's organization; and the normal no-overlap and no-future-time rules apply.
8. Deleting a completed time entry shall permanently remove the entry and its dependent timer events and tag links. Its audit record shall remain.
9. Only the entry owner may edit a completed entry's task description, whether it originated from a manual entry or a timer.
10. The Manage entries page shall support server-side filtering by a day overlapping the entry in the selected member's timezone, project, and text search across descriptions, project names, ticket references/titles, and tags. Filters shall apply to pagination totals and results.

### FR-9A Splitting an entry

1. An entry owner shall be able to split a running or paused timer, a completed timer entry, or a completed manual entry into two entries. No one else, including an Admin, may split it. Imported entries have no clock times and cannot be split.
2. The split point shall be given in exactly one of three ways: the first task's duration; the first task's end time, the new task's start time, or both; or the new task's duration. Giving both times may leave a gap, which is not recorded.
3. The original entry shall become the first task and keep its details. The new task shall have its own required description and project, and optional tickets and tags, under the same rules as any other entry.
4. Splitting an active timer shall complete the first task and make the new task the active timer, with the same `RUNNING` or `PAUSED` status. The new task's duration counts back from the current time.
5. Typed durations count tracked time only, so pauses are skipped. Each pause stays with the part it falls in. If the split falls inside a pause, the first task ends when that pause began and the new task starts when work resumed.
6. Both parts must have a positive duration and stay within the original entry. Manual entries shall be split on a whole minute.
7. The user shall see both resulting entries, with times and durations, before confirming. If the entry changed after the split was opened, the split shall be refused and the user asked to open it again.
8. Both parts shall be saved together or not at all, and the split shall be audited.

## 6. Reports and Exports

### FR-10 Personal reports

1. A user shall be able to view their own completed time entries and total tracked duration.
2. The user shall be able to filter their personal report by date range, projects, tickets, and tags. Selecting multiple projects or tickets shall match entries linked to any selected item in that filter.
3. The user shall be able to group a personal summary by any combination and order of Member, Project, Ticket, Tag, and Date.
4. Reports shall have separate Summary and Detailed tabs, with Summary selected by default and Ticket selected as its initial grouping. The user shall apply changes to the Summary grouping or order before the summary reloads. Each tab shall offer a download of its displayed filtered report in Excel, CSV, PDF, or JSON format.
5. When filtering by multiple tags, an entry shall match if it has any selected tag.
6. When grouped by tag, an entry with multiple tags shall appear in each applicable tag group; therefore, tag-group totals are not additive.
7. Detailed report rows and exports shall include all linked ticket references and titles when present; entries without tickets shall remain visible and group under an explicit no-ticket value when grouped by Ticket. An entry linked to multiple tickets shall appear in each matching Ticket group; overall report totals and detailed rows shall count the entry only once.
8. The Reports page shall show filtered analytics for the full result, independent of table pagination, including time trends and breakdowns by project, ticket, and tag. Ticket and tag charts shall explain that linked entries may appear in multiple groups.

### FR-11 Organization reports

1. An Admin or Manager shall be able to view timesheets and total tracked duration for all members of their organization.
2. An Admin or Manager shall be able to filter the report by date range, Members, Projects, Tickets, and Tags. Multiple selections within each filter shall match any selected item. With no Members selected, all organization members are included. A regular Member sees a Members field fixed to their own account and cannot report another member's entries.
3. An Admin or Manager shall be able to group a summary by any combination and order of Member, Project, Ticket, Tag, and Date.
4. Date grouping shall support Day, Week, and Month.
5. Reports shall allow arbitrary start and end dates; the end date is inclusive.
6. Reports shall include completed entries only. `RUNNING` and `PAUSED` timers shall not be included in report totals.
7. Reports shall have separate Summary and Detailed tabs, with Summary selected by default and Ticket selected as its initial grouping. The Admin or Manager shall apply changes to the Summary grouping or order before the summary reloads. Each tab shall offer a download of its displayed filtered report in Excel, CSV, PDF, or JSON format.
8. When filtering by multiple tags, an entry shall match if it has any selected tag.
9. When grouped by tag, an entry with multiple tags shall appear in each applicable tag group; therefore, tag-group totals are not additive.
10. Detailed report rows and exports shall include all linked ticket references and titles when present; entries without tickets shall remain visible and group under an explicit no-ticket value when grouped by Ticket. An entry linked to multiple tickets shall appear in each matching Ticket group; overall report totals and detailed rows shall count the entry only once.
11. Organization report analytics shall also show a member breakdown for Admins and Managers and use the same date range, filters, and selected report timezone as the report results.

## 7. Timezones

### FR-12 Timezone behavior

1. Each user shall have a configurable timezone.
2. Manual-entry input and timer/entry display shall use the user's timezone. Reports shall let the viewer choose their own timezone or the organization's timezone independently of the selected Members.
3. An organization shall have a configurable timezone selected by its Admin at creation and editable later.
4. The selected report timezone shall determine date boundaries, grouping, and day/week/month calculations for every included member.
5. Changing an organization timezone shall not alter stored timestamps. Reports generated afterwards using the organization timezone, including for historical data, shall use its current value; V1 does not retain timezone history.

## 8. Historical timesheet import

1. An organization Admin or Manager can open a dedicated import page, preview a supported XLSX timesheet in pages, map each person to an existing member and each project to an existing or new project, then import all work rows in one transaction. Project names match regardless of case. Unmatched names default to Create up to 100 UTF-8 bytes. Only newly created projects receive assignments, one for each regular member with imported work on that project. The first supported layout is the Quidlo XLSX export format.
2. Whole-period totals and month headings are excluded. Decimal-hour durations are rounded per row to the nearest minute. A row of more than 24 hours is rejected.
3. Imported work is dated historical time. It has no start or end clock time and is read only in the entry detail view. It contributes to Tracker day/week totals, Entries, Reports, analytics, and downloads.
4. The same workbook cannot be imported twice into one organization. Entries already imported (same member, project, date, description, and duration) are detected even when they arrive in a different workbook; the importing Admin or Manager is warned and may import only the new entries. An Admin or Manager can remove an entire import batch to correct a mapping mistake.
5. The importing Admin or Manager maps each source tag to a workspace tag, creates it using its source name, or explicitly ignores it. Case-insensitive matches are preselected. Unmatched tags default to Create unless the name exceeds 100 UTF-8 bytes, in which case the importer must map or ignore the tag. Choices apply to all pages. Product-facing labels are provider-neutral.

## 9. Out of Scope for V1


- Time-entry approval workflow (planned for the next version; Admins may approve Members' entries then)

- Organization deletion
- Account deletion and email-address changes
- Admin transfer and self-service organization departure
- Project archival
- Tasks, task assignment, and broader project management
- Jira issue edits, deletion, historical backfill, bidirectional synchronization, other ticket boards, provider API credentials, and ticket workflow management
- Payroll, billing, invoices, attendance, screenshots, and general productivity monitoring
- General notifications beyond invitation delivery and in-app invitations
- Timezone-history preservation
