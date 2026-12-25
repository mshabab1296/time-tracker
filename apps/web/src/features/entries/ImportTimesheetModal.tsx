import { useEffect, useState } from 'react'
import { api } from '../../api/client'
import { Modal } from '../../components/ui/Modal'
import { ModalHeader } from '../../components/ui/ModalHeader'
import { ModalFooter } from '../../components/ui/ModalFooter'
import { SingleSelect } from '../../components/ui/SingleSelect'
import type { Member, Project } from '../../types/domain'
import { calendarDate, entryCount, hoursMinutes } from '../../utils/time'

type Preview = {
  rowCount: number
  totalDurationSeconds: number
  people: string[]
  projects: string[]
  sampleRows: {
    sourceRow: number
    date: string
    person: string
    project: string
    description: string
    durationSeconds: number
  }[]
  duplicate: boolean
  hasSourceTags: boolean
}

type ImportBatch = { id: string; source: string; rowCount: number; createdAt: string }

export function ImportTimesheetModal({
  organizationID,
  members,
  projects,
  onClose,
  onImported,
  onChanged,
}: {
  organizationID: string
  members: Member[]
  projects: Project[]
  onClose: () => void
  onImported: (count: number) => void
  onChanged: (message: string) => void
}) {
  const [file, setFile] = useState<File | null>(null)
  const [preview, setPreview] = useState<Preview | null>(null)
  const [people, setPeople] = useState<Record<string, string>>({})
  const [projectMap, setProjectMap] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const [previewError, setPreviewError] = useState('')
  const [error, setError] = useState('')
  const [duplicateMessage, setDuplicateMessage] = useState('')
  const [batches, setBatches] = useState<ImportBatch[]>([])
  const [deletingID, setDeletingID] = useState('')

  useEffect(() => {
    let active = true
    void api<{ items: ImportBatch[] }>(`/organizations/${organizationID}/timesheet-imports`)
      .then((response) => {
        if (active && !response.error) setBatches(response.data.items)
      })
      .catch(() => {})
    return () => {
      active = false
    }
  }, [organizationID])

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
        onChanged('Timesheet import removed.')
      }
    } catch {
      setError('Unable to remove the import.')
    } finally {
      setDeletingID('')
      setBusy(false)
    }
  }

  async function inspect() {
    if (!file) return
    setBusy(true)
    setPreviewError('')
    setError('')
    setDuplicateMessage('')
    setPreview(null)
    const body = new FormData()
    body.append('file', file)
    try {
      const response = await api<Preview>(
        `/organizations/${organizationID}/timesheet-imports/preview`,
        { method: 'POST', body },
      )
      if (response.error) setPreviewError(response.error.message)
      else {
        setPreview(response.data)
        setPeople(
          Object.fromEntries(
            response.data.people.map((name) => [
              name,
              members.find((member) => member.name.toLowerCase() === name.toLowerCase())?.id ?? '',
            ]),
          ),
        )
        setProjectMap(
          Object.fromEntries(
            response.data.projects.map((name) => [
              name,
              projects.find((project) => project.name.toLowerCase() === name.toLowerCase())?.id ??
                '',
            ]),
          ),
        )
      }
    } catch {
      setPreviewError('Unable to preview the workbook.')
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
    body.append('mapping', JSON.stringify({ people, projects: projectMap }))
    if (skipDuplicates) body.append('duplicates', 'skip')
    try {
      const response = await api<{ rowCount: number }>(
        `/organizations/${organizationID}/timesheet-imports`,
        { method: 'POST', body },
      )
      if (response.error?.code === 'DUPLICATE_ENTRIES') setDuplicateMessage(response.error.message)
      else if (response.error) setError(response.error.message)
      else onImported(response.data.rowCount)
    } catch {
      setError('Unable to import the workbook.')
    } finally {
      setBusy(false)
    }
  }

  const ready =
    !!preview &&
    !preview.duplicate &&
    !preview.hasSourceTags &&
    preview.people.every((name) => people[name]) &&
    preview.projects.every((name) => projectMap[name])

  return (
    <Modal titleId="timesheet-import-title" onClose={onClose}>
      <ModalHeader
        id="timesheet-import-title"
        title="Import timesheet"
        subtitle="Bring dated work from Quidlo into this workspace."
        onClose={onClose}
      />
      <div className="import-timesheet-body">
        <label>
          Quidlo Excel export (.xlsx)
          <input
            type="file"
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
          Quidlo provides dates and durations, so imported work has no start or end time. Durations
          are rounded to the nearest minute.
        </p>
        <button
          type="button"
          className="secondary"
          onClick={() => void inspect()}
          disabled={!file || busy}
        >
          Preview workbook
        </button>
        {previewError && (
          <p role="alert" className="import-timesheet-error">
            {previewError}
          </p>
        )}
        {preview && (
          <>
            <p>
              <strong>
                {entryCount(preview.rowCount)} · {hoursMinutes(preview.totalDurationSeconds)}
              </strong>
            </p>
            {preview.duplicate && (
              <p role="alert" className="import-timesheet-error">
                This workbook was already imported.
              </p>
            )}
            {preview.hasSourceTags && (
              <p role="alert" className="import-timesheet-error">
                This workbook contains tags. Tag mapping is not supported yet, so it cannot be
                imported.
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
            <div className="import-timesheet-mapping">
              {preview.projects.map((name) => (
                <label key={name}>
                  {name}
                  <SingleSelect
                    label={`Project for ${name}`}
                    value={projectMap[name] ?? ''}
                    onValueChange={(value) => {
                      setProjectMap((previous) => ({ ...previous, [name]: value }))
                      setDuplicateMessage('')
                    }}
                    options={[
                      { value: '', label: 'Select project' },
                      ...projects.map((project) => ({ value: project.id, label: project.name })),
                    ]}
                  />
                </label>
              ))}
            </div>
            <h3>Sample rows</h3>
            <div className="import-timesheet-sample">
              <table>
                <thead>
                  <tr>
                    <th>Date</th>
                    <th>Person</th>
                    <th>Project</th>
                    <th>Task</th>
                    <th>Duration</th>
                  </tr>
                </thead>
                <tbody>
                  {preview.sampleRows.slice(0, 8).map((row) => (
                    <tr key={row.sourceRow}>
                      <td>{calendarDate(row.date)}</td>
                      <td>{row.person}</td>
                      <td>{row.project}</td>
                      <td>{row.description}</td>
                      <td>{hoursMinutes(row.durationSeconds)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            {preview.rowCount > 8 && (
              <p className="muted">Showing 8 of {preview.rowCount} entries.</p>
            )}
          </>
        )}
        {batches.length > 0 && (
          <section>
            <h3>Recent imports</h3>
            {batches.map((batch) => (
              <div key={batch.id} className="import-timesheet-batch">
                <span>
                  {batch.source} · {entryCount(batch.rowCount)} ·{' '}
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
      </div>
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
      <ModalFooter>
        <button type="button" className="secondary" onClick={onClose}>
          Cancel
        </button>
        <button
          type="button"
          onClick={() => void importRows()}
          disabled={!ready || busy}
          aria-busy={busy}
        >
          {busy ? 'Working…' : duplicateMessage ? 'Import new entries only' : 'Import entries'}
        </button>
      </ModalFooter>
    </Modal>
  )
}
