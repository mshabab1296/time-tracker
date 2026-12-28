import { useEffect, useState } from 'react'
import { Link, Navigate, useNavigate } from 'react-router'
import { api } from '../../api/client'
import { SingleSelect } from '../../components/ui/SingleSelect'
import { calendarDate, entryCount, hoursMinutes } from '../../utils/time'
import { useWorkspace } from '../dashboard/WorkspaceContext'

type Preview = {
  rowCount: number
  totalDurationSeconds: number
  people: string[]
  projects: string[]
  tags: string[]
  rows: {
    sourceRow: number
    date: string
    person: string
    project: string
    description: string
    tags: string
    durationSeconds: number
  }[]
  page: number
  pageSize: number
  duplicate: boolean
}

type ImportBatch = { id: string; rowCount: number; createdAt: string }

export function ImportTimesheetPage() {
  const navigate = useNavigate()
  const {
    organizationID,
    canManageOperations,
    members,
    projects,
    tags,
    loadResources,
    notifyEntriesChanged,
    setMessage,
  } = useWorkspace()
  const [file, setFile] = useState<File | null>(null)
  const [preview, setPreview] = useState<Preview | null>(null)
  const [pageInput, setPageInput] = useState('1')
  const [people, setPeople] = useState<Record<string, string>>({})
  const [projectMap, setProjectMap] = useState<Record<string, string>>({})
  const [tagMap, setTagMap] = useState<Record<string, string>>({})
  const tagByName = new Map(tags.map((tag) => [tag.name.toLowerCase(), tag.id]))
  const projectByName = new Map(projects.map((project) => [project.name.toLowerCase(), project.id]))
  function defaultMapping(name: string, byName: Map<string, string>) {
    return (
      byName.get(name.toLowerCase()) ??
      (new TextEncoder().encode(name).length <= 100 ? 'create' : '')
    )
  }
  const [busy, setBusy] = useState(false)
  const [previewError, setPreviewError] = useState('')
  const [error, setError] = useState('')
  const [duplicateMessage, setDuplicateMessage] = useState('')
  const [batches, setBatches] = useState<ImportBatch[]>([])
  const [deletingID, setDeletingID] = useState('')

  useEffect(() => {
    if (!canManageOperations) return
    let active = true
    void api<{ items: ImportBatch[] }>(`/organizations/${organizationID}/timesheet-imports`)
      .then((response) => {
        if (active && !response.error) setBatches(response.data.items)
      })
      .catch(() => {})
    return () => {
      active = false
    }
  }, [organizationID, canManageOperations])

  async function removeImport(id: string) {
    setBusy(true)
    setError('')
    try {
      const response = await api<{ deleted: boolean }>(
        `/organizations/${organizationID}/timesheet-imports/${id}`,
        { method: 'DELETE' },
      )
      if (response.error) setError(response.error.message)
      else {
        setBatches((previous) => previous.filter((batch) => batch.id !== id))
        setPreview(null)
        setDuplicateMessage('')
        notifyEntriesChanged()
        setMessage('Timesheet import removed.')
      }
    } catch {
      setError('Unable to remove the import.')
    } finally {
      setDeletingID('')
      setBusy(false)
    }
  }

  // Changing page keeps the mappings; only a new preview resets them.
  async function inspect(page?: number) {
    if (!file) return
    setBusy(true)
    setPreviewError('')
    setError('')
    if (page === undefined) {
      setDuplicateMessage('')
      setPreview(null)
    }
    const body = new FormData()
    body.append('file', file)
    body.append('page', String(page ?? 1))
    try {
      const response = await api<Preview>(
        `/organizations/${organizationID}/timesheet-imports/preview`,
        { method: 'POST', body },
      )
      if (response.error) setPreviewError(response.error.message)
      else {
        setPreview(response.data)
        setPageInput(String(response.data.page))
        if (page === undefined) {
          setTagMap(
            Object.fromEntries(
              response.data.tags.map((name) => [name, defaultMapping(name, tagByName)]),
            ),
          )
          setPeople(
            Object.fromEntries(
              response.data.people.map((name) => [
                name,
                members.find((member) => member.name.toLowerCase() === name.toLowerCase())?.id ??
                  '',
              ]),
            ),
          )
          setProjectMap(
            Object.fromEntries(
              response.data.projects.map((name) => [name, defaultMapping(name, projectByName)]),
            ),
          )
        }
      }
    } catch {
      setPreviewError(
        page === undefined ? 'Unable to preview the workbook.' : 'Unable to load that page.',
      )
    } finally {
      setBusy(false)
    }
  }

  async function importRows() {
    if (!file || !preview) return
    const skipDuplicates = duplicateMessage !== ''
    setBusy(true)
    setError('')
    setDuplicateMessage('')
    const body = new FormData()
    body.append('file', file)
    body.append('mapping', JSON.stringify({ people, projects: projectMap, tags: tagMap }))
    if (skipDuplicates) body.append('duplicates', 'skip')
    try {
      const response = await api<{ rowCount: number }>(
        `/organizations/${organizationID}/timesheet-imports`,
        { method: 'POST', body },
      )
      if (response.error?.code === 'DUPLICATE_ENTRIES') setDuplicateMessage(response.error.message)
      else if (response.error) setError(response.error.message)
      else {
        if (
          Object.values(tagMap).includes('create') ||
          Object.values(projectMap).includes('create')
        ) {
          void loadResources().catch(() =>
            setMessage('Refresh the page to see newly created projects and tags.'),
          )
        }
        notifyEntriesChanged()
        setMessage(`Imported ${entryCount(response.data.rowCount)}.`, 'success')
        navigate('/entries')
      }
    } catch {
      setError('Unable to import the workbook.')
    } finally {
      setBusy(false)
    }
  }

  const pageCount = preview ? Math.ceil(preview.rowCount / preview.pageSize) : 0
  const ready =
    !!preview &&
    !preview.duplicate &&
    preview.tags.every((name) => tagMap[name]) &&
    preview.people.every((name) => people[name]) &&
    preview.projects.every((name) => projectMap[name])

  if (!canManageOperations) return <Navigate to="/entries" replace />

  return (
    <div className="import-timesheet-page">
      <Link to="/entries" className="import-timesheet-back">
        ← Back to entries
      </Link>
      <section className="card import-timesheet-body">
        <h2>Upload workbook</h2>
        <label>
          Timesheet workbook (.xlsx)
          <input
            type="file"
            disabled={busy}
            accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
            onChange={(event) => {
              setFile(event.target.files?.[0] ?? null)
              setPreview(null)
              setPreviewError('')
              setError('')
              setDuplicateMessage('')
            }}
          />
        </label>
        <p className="muted">
          Supported columns: month, date, person, duration, tasks, project, tags. This format
          contains dates and durations without clock times. Durations are rounded to the nearest
          minute.
        </p>
        <button
          type="button"
          className="secondary"
          onClick={() => void inspect()}
          disabled={!file || busy}
        >
          Preview workbook
        </button>
        {!preview && previewError && (
          <p role="alert" className="import-timesheet-error">
            {previewError}
          </p>
        )}
      </section>
      {preview && (
        <section className="card import-timesheet-body" aria-label="Workbook preview and mapping">
          <div className="section-heading">
            <div>
              <h2>Preview and map entries</h2>
              <p>Review every page, then match people, projects and tags to this workspace.</p>
            </div>
            <strong>
              {entryCount(preview.rowCount)} · {hoursMinutes(preview.totalDurationSeconds)}
            </strong>
          </div>
          {preview.duplicate && (
            <p role="alert" className="import-timesheet-error">
              This workbook was already imported.
            </p>
          )}
          <h3>Map people</h3>
          <div className="import-timesheet-mapping">
            {preview.people.map((name) => (
              <label key={name}>
                {name}
                <SingleSelect
                  label={`Member for ${name}`}
                  value={people[name] ?? ''}
                  onValueChange={(value) => {
                    setPeople((previous) => ({ ...previous, [name]: value }))
                    setDuplicateMessage('')
                  }}
                  options={[
                    { value: '', label: 'Select member' },
                    ...members.map((member) => ({ value: member.id, label: member.name })),
                  ]}
                />
              </label>
            ))}
          </div>
          <h3>Map projects</h3>
          <p className="muted">
            Importing creates unmatched projects by default and assigns each new project to the
            members who logged time on it. You can also select an existing project.
          </p>
          <div className="import-timesheet-mapping">
            {preview.projects.map((name) => (
              <label key={name}>
                {name}
                <SingleSelect
                  label={`Project for ${name}`}
                  disabled={busy}
                  value={projectMap[name] ?? ''}
                  onValueChange={(value) => {
                    setProjectMap((previous) => ({ ...previous, [name]: value }))
                    setError('')
                    setDuplicateMessage('')
                  }}
                  options={[
                    { value: '', label: 'Select project' },
                    ...projects.map((project) => ({ value: project.id, label: project.name })),
                    ...(defaultMapping(name, projectByName) === 'create'
                      ? [{ value: 'create', label: `Create “${name}”` }]
                      : []),
                  ]}
                />
              </label>
            ))}
          </div>
          {preview.tags.length > 0 && (
            <>
              <h3>Map tags</h3>
              <p className="muted">
                Importing creates unmatched tags by default. You can map them to existing tags or
                ignore them. Choices apply to every page.
              </p>
              <div className="import-timesheet-mapping">
                {preview.tags.map((name) => (
                  <label key={name}>
                    {name}
                    <SingleSelect
                      label={`Tag for ${name}`}
                      value={tagMap[name] ?? ''}
                      disabled={busy}
                      onValueChange={(value) => {
                        setTagMap((previous) => ({ ...previous, [name]: value }))
                        setDuplicateMessage('')
                        setError('')
                      }}
                      options={[
                        { value: '', label: 'Select tag' },
                        ...tags.map((tag) => ({ value: tag.id, label: tag.name })),
                        ...(defaultMapping(name, tagByName) === 'create'
                          ? [{ value: 'create', label: `Create “${name}”` }]
                          : []),
                        { value: 'ignore', label: 'Ignore this tag' },
                      ]}
                    />
                  </label>
                ))}
              </div>
            </>
          )}
          <h3>Workbook entries</h3>
          <div className="import-timesheet-sample">
            <table>
              <caption>Entries on page {preview.page}</caption>
              <thead>
                <tr>
                  <th scope="col">Row</th>
                  <th scope="col">Date</th>
                  <th scope="col">Person</th>
                  <th scope="col">Project</th>
                  <th scope="col">Task</th>
                  {preview.tags.length > 0 && <th scope="col">Source tags</th>}
                  <th scope="col">Duration</th>
                </tr>
              </thead>
              <tbody>
                {preview.rows.map((row) => (
                  <tr key={row.sourceRow}>
                    <td>{row.sourceRow}</td>
                    <td>{calendarDate(row.date)}</td>
                    <td>{row.person}</td>
                    <td>{row.project}</td>
                    <td className="import-timesheet-task">{row.description}</td>
                    {preview.tags.length > 0 && <td>{row.tags || '—'}</td>}
                    <td>{hoursMinutes(row.durationSeconds)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="pagination import-timesheet-pagination">
            <button
              type="button"
              className="secondary"
              disabled={busy || preview.page === 1}
              onClick={() => void inspect(1)}
            >
              First
            </button>
            <button
              type="button"
              className="secondary"
              disabled={busy || preview.page === 1}
              onClick={() => void inspect(preview.page - 1)}
            >
              Previous
            </button>
            <span>
              {(preview.page - 1) * preview.pageSize + 1}–
              {Math.min(preview.page * preview.pageSize, preview.rowCount)} of {preview.rowCount}
            </span>
            <button
              type="button"
              className="secondary"
              disabled={busy || preview.page * preview.pageSize >= preview.rowCount}
              onClick={() => void inspect(preview.page + 1)}
            >
              Next
            </button>
            <button
              type="button"
              className="secondary"
              disabled={busy || preview.page >= pageCount}
              onClick={() => void inspect(pageCount)}
            >
              Last
            </button>
            {pageCount > 1 && (
              <form
                className="import-timesheet-page-jump"
                onSubmit={(event) => {
                  event.preventDefault()
                  const page = Number(pageInput)
                  if (!busy && page !== preview.page) void inspect(page)
                }}
              >
                <label>
                  Page
                  <input
                    type="number"
                    inputMode="numeric"
                    min={1}
                    max={pageCount}
                    required
                    readOnly={busy}
                    value={pageInput}
                    onChange={(event) => setPageInput(event.target.value)}
                  />
                </label>
                <span>of {pageCount}</span>
                <button className="secondary" disabled={busy}>
                  Go
                </button>
              </form>
            )}
          </div>
          {previewError && (
            <p role="alert" className="import-timesheet-error">
              {previewError}
            </p>
          )}
          {error && (
            <p role="alert" className="import-timesheet-error">
              {error}
            </p>
          )}
          {duplicateMessage && (
            <p role="alert" className="import-timesheet-error">
              {duplicateMessage} You can import only the new entries.
            </p>
          )}
          <div className="import-timesheet-actions">
            <Link to="/entries" className="import-timesheet-back">
              Cancel
            </Link>
            <button
              type="button"
              onClick={() => void importRows()}
              disabled={!ready || busy}
              aria-busy={busy}
            >
              {busy ? 'Working…' : duplicateMessage ? 'Import new entries only' : 'Import entries'}
            </button>
          </div>
        </section>
      )}
      {batches.length > 0 && (
        <section className="card import-timesheet-body">
          <h3>Recent imports</h3>
          {batches.map((batch) => (
            <div key={batch.id} className="import-timesheet-batch">
              <span>
                Excel workbook · {entryCount(batch.rowCount)} ·{' '}
                {new Date(batch.createdAt).toLocaleDateString('en-GB')}
              </span>
              {deletingID === batch.id ? (
                <span className="row-actions">
                  <button
                    type="button"
                    className="danger-button"
                    disabled={busy}
                    onClick={() => void removeImport(batch.id)}
                  >
                    Remove all entries
                  </button>
                  <button type="button" className="secondary" onClick={() => setDeletingID('')}>
                    Cancel
                  </button>
                </span>
              ) : (
                <button
                  type="button"
                  className="secondary"
                  disabled={busy}
                  onClick={() => setDeletingID(batch.id)}
                >
                  Remove
                </button>
              )}
            </div>
          ))}
        </section>
      )}
      {!preview && error && (
        <p role="alert" className="import-timesheet-error">
          {error}
        </p>
      )}
    </div>
  )
}
