import { useState } from 'react'
import { useEntries } from './useEntries'
import { ImportTimesheetModal } from './ImportTimesheetModal'
import { calendarDate, entryCount, entryDateTime, hoursMinutes } from '../../utils/time'
import { EmptyState } from '../../components/ui/EmptyState'
import { EntryActionsMenu } from '../../components/ui/EntryActionsMenu'
import { EntryDetailDialog } from './EntryDetailDialog'
import { SingleSelect } from '../../components/ui/SingleSelect'
import { useEntryDetail } from './useEntryDetail'

export function EntriesPage() {
  const {
    completedEntries,
    loading,
    isAdmin,
    entryUserID,
    setEntryOffset,
    setEntryUserID,
    entryDate,
    setEntryDate,
    entryProjectID,
    setEntryProjectID,
    entrySearch,
    setEntrySearch,
    members,
    projects,
    user,
    selectedTimezone,
    entryOffset,
    organizationID,
    notifyEntriesChanged,
    setMessage,
  } = useEntries()
  const detail = useEntryDetail()
  const [importOpen, setImportOpen] = useState(false)

  return (
    <>
      <section className="card page-card">
        <div className="section-heading">
          <div>
            <h2>Completed entries</h2>
            <p>
              {entryUserID === 'all'
                ? "Browse everyone's completed work. Dates use each member's timezone."
                : entryUserID
                  ? "Review this member's completed work. Dates use their timezone."
                  : 'Find and update your completed work. Dates use your timezone.'}
            </p>
          </div>
          <div className="row-actions">
            {isAdmin && (
              <button type="button" className="secondary" onClick={() => setImportOpen(true)}>
                Import timesheet
              </button>
            )}
            <span className="count-chip">{loading ? '…' : (completedEntries?.total ?? 0)}</span>
          </div>
        </div>
        <div className="entry-filter-grid">
          {isAdmin && (
            <label>
              Member
              <SingleSelect
                label="Member"
                value={entryUserID}
                onValueChange={(value) => {
                  setEntryOffset(0)
                  setEntryUserID(value)
                }}
                options={[
                  { value: 'all', label: 'All members' },
                  { value: '', label: 'My entries' },
                  ...members
                    .filter((member) => member.id !== user.id)
                    .map((member) => ({ value: member.id, label: member.name })),
                ]}
              />
            </label>
          )}
          <label>
            Date
            <input
              type="date"
              value={entryDate}
              onChange={(event) => {
                setEntryOffset(0)
                setEntryDate(event.target.value)
              }}
            />
          </label>
          <label>
            Project
            <SingleSelect
              label="Project"
              value={entryProjectID}
              onValueChange={(value) => {
                setEntryOffset(0)
                setEntryProjectID(value)
              }}
              options={[
                { value: '', label: 'All projects' },
                ...projects.map((project) => ({ value: project.id, label: project.name })),
              ]}
            />
          </label>
          <label>
            Search
            <input
              type="search"
              value={entrySearch}
              onChange={(event) => {
                setEntryOffset(0)
                setEntrySearch(event.target.value)
              }}
              maxLength={200}
              placeholder="Task, project, ticket, or tag"
            />
          </label>
        </div>
        {loading ? (
          <p className="muted" role="status">
            Loading entries…
          </p>
        ) : completedEntries?.items.length ? (
          <div className="entries-table-scroll">
            <table className="entries-table">
              <caption>Completed time entries</caption>
              <thead>
                <tr>
                  <th scope="col">Description</th>
                  <th scope="col">Member</th>
                  <th scope="col">Project</th>
                  <th scope="col">Tickets / tags</th>
                  <th scope="col">Date / start</th>
                  <th scope="col">End</th>
                  <th scope="col">Duration</th>
                  <th scope="col">Actions</th>
                </tr>
              </thead>
              <tbody>
                {completedEntries.items.map((entry) => (
                  <tr key={entry.id}>
                    <th scope="row" className="entries-description">
                      <strong>{entry.description}</strong>
                      <small>
                        {entry.sourceType === 'TIMER'
                          ? 'Timer'
                          : entry.sourceType === 'IMPORTED'
                            ? 'Imported · Quidlo'
                            : 'Manual'}
                      </small>
                    </th>
                    <td data-label="Member">
                      {entry.userName}
                      <small>{entry.timezone || selectedTimezone}</small>
                    </td>
                    <td data-label="Project">{entry.projectName}</td>
                    <td data-label="Tickets / tags">
                      {entry.tickets.length > 0 ? (
                        <span>{entry.tickets.map((ticket) => ticket.reference).join(', ')}</span>
                      ) : (
                        <span>—</span>
                      )}
                      {entry.tags.length > 0 && (
                        <span className="entry-tags">
                          {entry.tags.map((tag) => (
                            <em key={tag.id}>{tag.name}</em>
                          ))}
                        </span>
                      )}
                    </td>
                    <td data-label="Date / start" className="entries-timestamp">
                      {entry.sourceType === 'IMPORTED' ? (
                        calendarDate(entry.entryDate ?? '')
                      ) : (
                        <time dateTime={entry.startedAt ?? undefined}>
                          {entryDateTime(entry.startedAt!, entry.timezone || selectedTimezone)}
                        </time>
                      )}
                    </td>
                    <td data-label="End" className="entries-timestamp">
                      {entry.sourceType === 'IMPORTED' ? (
                        '—'
                      ) : (
                        <time dateTime={entry.endedAt ?? undefined}>
                          {entryDateTime(entry.endedAt!, entry.timezone || selectedTimezone)}
                        </time>
                      )}
                    </td>
                    <td data-label="Duration" className="entries-duration">
                      {hoursMinutes(entry.durationSeconds)}
                    </td>
                    <td data-label="Actions">
                      <span className="row-actions">
                        <EntryActionsMenu
                          description={entry.description}
                          onView={() => void detail.openEntryDetail(entry.id, 'view')}
                          onEdit={
                            entry.userId === user.id && entry.sourceType !== 'IMPORTED'
                              ? () => void detail.openEntryDetail(entry.id, 'edit')
                              : undefined
                          }
                        />
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <EmptyState
            title={
              entryDate || entryProjectID || entrySearch
                ? 'No matching entries'
                : 'No completed entries'
            }
            text={
              entryDate || entryProjectID || entrySearch
                ? 'Try changing the filters or search.'
                : 'Completed timers and manual entries will appear here.'
            }
            compact
          />
        )}
        {importOpen && (
          <ImportTimesheetModal
            organizationID={organizationID}
            members={members}
            projects={projects}
            onClose={() => setImportOpen(false)}
            onImported={(count) => {
              setImportOpen(false)
              notifyEntriesChanged()
              setMessage(`Imported ${entryCount(count)} from Quidlo.`, 'success')
            }}
            onChanged={(message) => {
              notifyEntriesChanged()
              setMessage(message, 'success')
            }}
          />
        )}
        {completedEntries && completedEntries.total > completedEntries.limit && (
          <div className="pagination">
            <button
              className="secondary"
              disabled={entryOffset === 0}
              onClick={() => setEntryOffset((value) => Math.max(0, value - completedEntries.limit))}
            >
              Previous
            </button>
            <span>
              {entryOffset + 1}–
              {Math.min(entryOffset + completedEntries.limit, completedEntries.total)} of{' '}
              {completedEntries.total}
            </span>
            <button
              className="secondary"
              disabled={entryOffset + completedEntries.limit >= completedEntries.total}
              onClick={() => setEntryOffset((value) => value + completedEntries.limit)}
            >
              Next
            </button>
          </div>
        )}
      </section>
      <EntryDetailDialog detail={detail} />
    </>
  )
}
