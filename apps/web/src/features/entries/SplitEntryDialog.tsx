import { useEffect, useMemo, useState, type FormEvent } from 'react'
import { api } from '../../api/client'
import { Modal } from '../../components/ui/Modal'
import { ModalFooter } from '../../components/ui/ModalFooter'
import { ModalHeader } from '../../components/ui/ModalHeader'
import { SingleSelect } from '../../components/ui/SingleSelect'
import { TagMultiSelect } from '../../components/ui/TagMultiSelect'
import type { SplitPart, SplitPreview, SplitSource } from '../../types/domain'
import {
  clockTimeAfter,
  entryDateTime,
  hoursMinutes,
  parseDurationMinutes,
  zonedDateTime,
} from '../../utils/time'
import { useWorkspace } from '../dashboard/WorkspaceContext'
import { TicketPicker } from '../tickets/TicketPicker'

type Mode = 'first' | 'times' | 'second'

const modes: { value: Mode; label: string }[] = [
  { value: 'first', label: 'Old task duration' },
  { value: 'times', label: 'End / start time' },
  { value: 'second', label: 'New task duration' },
]
const dayMilliseconds = 24 * 60 * 60 * 1000
const refreshMilliseconds = 15_000

export function SplitEntryDialog({ entryID, onClose }: { entryID: string; onClose: () => void }) {
  const { organizationID, projects, tags, setMessage, notifyEntriesChanged } = useWorkspace()
  const [source, setSource] = useState<SplitSource | null>(null)
  const [openedAt] = useState(() => Date.now())
  const [mode, setMode] = useState<Mode>('first')
  const [firstDuration, setFirstDuration] = useState('')
  const [secondDuration, setSecondDuration] = useState('')
  const [firstEnd, setFirstEnd] = useState('')
  const [secondStart, setSecondStart] = useState('')
  const [projectID, setProjectID] = useState('')
  const [description, setDescription] = useState('')
  const [ticketIDs, setTicketIDs] = useState<string[]>([])
  const [tagIDs, setTagIDs] = useState<string[]>([])
  const [answer, setAnswer] = useState<{
    point: string
    preview: SplitPreview | null
    error: string
  } | null>(null)
  const [loadError, setLoadError] = useState('')
  const [saveError, setSaveError] = useState('')
  const [busy, setBusy] = useState(false)
  const path = `/time-entries/${entryID}/split`
  const query = `?organizationId=${encodeURIComponent(organizationID)}`

  useEffect(() => {
    let cancelled = false
    api<SplitSource>(`${path}${query}`)
      .then((result) => {
        if (cancelled) return
        if (result.error) setLoadError(result.error.message)
        else {
          setSource(result.data)
          setProjectID(result.data.projectId)
        }
      })
      .catch(() => {
        if (!cancelled) setLoadError('Unable to load this entry. Check your connection.')
      })
    return () => {
      cancelled = true
    }
  }, [path, query])

  // A clock time is enough when it can only fall once inside the entry.
  const needsDate = source
    ? (source.endedAt ? Date.parse(source.endedAt) : openedAt) - Date.parse(source.startedAt) >=
      dayMilliseconds
    : false

  // The request text for the chosen split point, or '' until the input is usable.
  const point = useMemo(() => {
    if (!source) return ''
    const instant = (value: string) =>
      needsDate
        ? zonedDateTime(value, source.timezone)
        : clockTimeAfter(value, new Date(source.startedAt), source.timezone)
    if (mode === 'times') {
      const end = firstEnd ? instant(firstEnd) : null
      const start = secondStart ? instant(secondStart) : null
      if (!end && !start) return ''
      return JSON.stringify({
        firstEndedAt: end?.toISOString(),
        secondStartedAt: start?.toISOString(),
      })
    }
    const minutes = parseDurationMinutes(mode === 'first' ? firstDuration : secondDuration)
    if (minutes === null) return ''
    return JSON.stringify(
      mode === 'first' ? { firstDurationMinutes: minutes } : { secondDurationMinutes: minutes },
    )
  }, [source, needsDate, mode, firstDuration, secondDuration, firstEnd, secondStart])

  useEffect(() => {
    if (!source || !point) return
    let cancelled = false
    async function load() {
      try {
        const result = await api<SplitPreview>(`${path}/preview${query}`, {
          method: 'POST',
          body: JSON.stringify({ ...JSON.parse(point), expectedUpdatedAt: source!.updatedAt }),
        })
        if (cancelled) return
        setAnswer({
          point,
          preview: result.error ? null : result.data,
          error: result.error?.message ?? '',
        })
      } catch {
        if (!cancelled)
          setAnswer({
            point,
            preview: null,
            error: 'Unable to preview the split. Check your connection.',
          })
      }
    }
    const timeout = window.setTimeout(() => void load(), 300)
    const interval =
      source.status === 'RUNNING'
        ? window.setInterval(() => void load(), refreshMilliseconds)
        : undefined
    return () => {
      cancelled = true
      window.clearTimeout(timeout)
      window.clearInterval(interval)
    }
  }, [source, point, path, query])

  const current = point && answer?.point === point ? answer : null
  const preview = current?.preview ?? null
  const durationText = mode === 'first' ? firstDuration : mode === 'second' ? secondDuration : ''
  const problem =
    saveError ||
    current?.error ||
    (durationText.trim() && !point ? 'Enter a duration such as 1h 10m, 2h or 45m.' : '')

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!source || !preview || busy) return
    setBusy(true)
    setSaveError('')
    try {
      const result = await api<SplitPreview>(`${path}${query}`, {
        method: 'POST',
        body: JSON.stringify({
          ...JSON.parse(point),
          asOf: preview.asOf,
          expectedUpdatedAt: source.updatedAt,
          projectId: projectID,
          description: description.trim(),
          ticketIds: ticketIDs,
          tagIds: tagIDs,
        }),
      })
      if (result.error) setSaveError(result.error.message)
      else {
        notifyEntriesChanged()
        setMessage(
          source.status === 'STOPPED'
            ? 'Time entry split.'
            : source.status === 'RUNNING'
              ? 'Timer split. The new task is running.'
              : 'Timer split. The new task is paused.',
        )
        onClose()
      }
    } catch {
      setSaveError('Unable to confirm the split. Close this window and check your entries.')
    }
    setBusy(false)
  }

  function change<T>(setter: (value: T) => void) {
    return (value: T) => {
      setSaveError('')
      setter(value)
    }
  }

  const timeInput = needsDate ? 'datetime-local' : 'time'

  return (
    <Modal className="split-entry-modal" titleId="split-entry-title" onClose={onClose}>
      <ModalHeader
        id="split-entry-title"
        title={source && source.status !== 'STOPPED' ? 'Split timer' : 'Split time entry'}
        subtitle="Move part of this time to a new task."
        onClose={onClose}
      />
      {!source ? (
        <p className={loadError ? 'notice notice-error' : 'muted'} role="status">
          {loadError || 'Loading entry…'}
        </p>
      ) : (
        <form className="stack" onSubmit={(event) => void submit(event)}>
          <p className="split-entry-original">
            <strong>{source.description}</strong> · {source.projectName}
            <br />
            {entryDateTime(source.startedAt, source.timezone)} –{' '}
            {source.endedAt
              ? entryDateTime(source.endedAt, source.timezone)
              : source.status === 'RUNNING'
                ? 'still running'
                : 'paused'}
          </p>
          <div className="split-entry-modes" role="group" aria-label="Split by">
            {modes.map((item) => (
              <button
                key={item.value}
                type="button"
                className={mode === item.value ? '' : 'secondary'}
                aria-pressed={mode === item.value}
                onClick={() => change(setMode)(item.value)}
              >
                {item.label}
              </button>
            ))}
          </div>
          {mode === 'times' ? (
            <div className="split-entry-fields">
              <label>
                Old task ended
                <input
                  type={timeInput}
                  value={firstEnd}
                  onChange={(event) => change(setFirstEnd)(event.target.value)}
                />
              </label>
              <label>
                New task started
                <input
                  type={timeInput}
                  value={secondStart}
                  onChange={(event) => change(setSecondStart)(event.target.value)}
                />
              </label>
              <p className="split-entry-note">
                Fill in one, or both to leave out a break. Times use {source.timezone}.
              </p>
            </div>
          ) : (
            <label>
              {mode === 'first'
                ? 'Time spent on the old task'
                : source.status === 'STOPPED'
                  ? 'Time spent on the new task'
                  : 'Time spent on the new task so far'}
              <input
                type="text"
                placeholder="1h 10m"
                autoFocus
                value={mode === 'first' ? firstDuration : secondDuration}
                onChange={(event) =>
                  change(mode === 'first' ? setFirstDuration : setSecondDuration)(
                    event.target.value,
                  )
                }
              />
            </label>
          )}
          <label>
            New task description
            <input
              value={description}
              onChange={(event) => change(setDescription)(event.target.value)}
              maxLength={200}
              placeholder="What did you switch to?"
              required
            />
          </label>
          <div className="split-entry-fields">
            <label>
              Project
              <SingleSelect
                label="Project"
                value={projectID}
                onValueChange={change(setProjectID)}
                required
                options={projects.map((project) => ({ value: project.id, label: project.name }))}
              />
            </label>
            <label>
              Ticket
              <TicketPicker
                organizationID={organizationID}
                value={ticketIDs}
                onChange={change(setTicketIDs)}
              />
            </label>
          </div>
          <fieldset>
            <legend>Tags</legend>
            <TagMultiSelect
              tags={tags}
              selectedIds={tagIDs}
              onToggle={(id) =>
                setTagIDs((values) =>
                  values.includes(id) ? values.filter((value) => value !== id) : [...values, id],
                )
              }
              onBulkChange={setTagIDs}
              showRecentByDefault
            />
          </fieldset>
          {problem && (
            <p className="notice notice-error" role="alert">
              {problem}
            </p>
          )}
          {preview && (
            <div className="split-entry-preview" aria-label="Entries after the split">
              <PreviewPart
                heading="Old task"
                description={source.description}
                part={preview.first}
                timezone={source.timezone}
              />
              <PreviewPart
                heading="New task"
                description={description.trim() || 'No description yet'}
                part={preview.second}
                timezone={source.timezone}
              />
              <GapNote preview={preview} />
            </div>
          )}
          <ModalFooter>
            <button type="button" className="secondary" onClick={onClose}>
              Cancel
            </button>
            <button
              type="submit"
              aria-busy={busy}
              disabled={busy || !preview || !projectID || !description.trim()}
            >
              Split
            </button>
          </ModalFooter>
        </form>
      )}
    </Modal>
  )
}

function PreviewPart({
  heading,
  description,
  part,
  timezone,
}: {
  heading: string
  description: string
  part: SplitPart
  timezone: string
}) {
  return (
    <div className="split-entry-part">
      <small>{heading}</small>
      <strong>{description}</strong>
      <p>
        {entryDateTime(part.startedAt, timezone)} –{' '}
        {part.endedAt
          ? entryDateTime(part.endedAt, timezone)
          : part.status === 'RUNNING'
            ? 'still running'
            : 'paused'}
      </p>
      <strong>{hoursMinutes(part.durationSeconds)}</strong>
    </div>
  )
}

function GapNote({ preview }: { preview: SplitPreview }) {
  const seconds = Math.round(
    (Date.parse(preview.second.startedAt) - Date.parse(preview.first.endedAt!)) / 1000,
  )
  if (seconds <= 0) return null
  return (
    <p className="split-entry-note">
      {seconds < 60 ? `${seconds}s` : hoursMinutes(seconds)} between the two tasks is not recorded.
    </p>
  )
}
