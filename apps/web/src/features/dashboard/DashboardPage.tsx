import { useEffect, useState } from 'react'
import { api } from '../../api/client'
import { SingleSelect } from '../../components/ui/SingleSelect'
import type { ReportAnalytics } from '../../types/domain'
import { calendarDate, dateInTimezone } from '../../utils/time'
import { ReportEntityFilter } from '../reports/ReportEntityFilter'
import { DashboardAnalytics } from './DashboardAnalytics'
import { dashboardDateRange, dashboardPeriods, type DashboardPeriod } from './dashboardDates'
import { useWorkspace } from './WorkspaceContext'

export function DashboardPage() {
  const {
    organizationID,
    organization,
    user,
    canManageOperations,
    projects,
    members,
    entriesRevision,
  } = useWorkspace()
  const timezoneSource = canManageOperations ? 'organization' : 'user'
  const timezone = canManageOperations ? (organization?.timezone ?? user.timezone) : user.timezone
  const today = dateInTimezone(timezone)
  const [period, setPeriod] = useState<DashboardPeriod>('this-week')
  const [customRange, setCustomRange] = useState(() => dashboardDateRange('this-week', today))
  const [projectIDs, setProjectIDs] = useState<string[]>([])
  const [memberIDs, setMemberIDs] = useState<string[]>([])
  const [retry, setRetry] = useState(0)
  const [result, setResult] = useState<{
    key: string
    analytics: ReportAnalytics | null
    error: string
  }>({ key: '', analytics: null, error: '' })
  const { startDate, endDate } =
    period === 'custom' ? customRange : dashboardDateRange(period, today)
  const validRange = Boolean(startDate && endDate && startDate <= endDate)
  const parameters = new URLSearchParams({
    organizationId: organizationID,
    timezone: timezoneSource,
    startDate,
    endDate,
  })
  projectIDs.forEach((id) => parameters.append('projectId', id))
  if (canManageOperations) memberIDs.forEach((id) => parameters.append('userId', id))
  const query = parameters.toString()
  const requestKey = JSON.stringify([query, timezone, entriesRevision, retry])
  const currentResult = result.key === requestKey ? result : null

  useEffect(() => {
    if (!organizationID || !validRange) return
    const controller = new AbortController()
    async function load() {
      try {
        const response = await api<ReportAnalytics>(`/reports/analytics?${query}`, {
          signal: controller.signal,
        })
        if (controller.signal.aborted) return
        setResult({
          key: requestKey,
          analytics: response.error ? null : response.data,
          error: response.error?.message ?? '',
        })
      } catch {
        if (!controller.signal.aborted)
          setResult({ key: requestKey, analytics: null, error: 'Unable to load analytics.' })
      }
    }
    // Allow quick successive filter changes to settle before requesting analytics.
    const timer = window.setTimeout(() => void load(), 150)
    return () => {
      window.clearTimeout(timer)
      controller.abort()
    }
  }, [organizationID, validRange, query, requestKey])

  function changePeriod(value: DashboardPeriod) {
    if (value === 'custom' && period !== 'custom') setCustomRange({ startDate, endDate })
    setPeriod(value)
  }

  return (
    <div className="dashboard-overview">
      <section className="card dashboard-filters" aria-label="Dashboard filters">
        <div className="dashboard-filter-grid">
          <label>
            Date range
            <SingleSelect
              label="Date range"
              value={period}
              options={dashboardPeriods}
              onValueChange={(value) => changePeriod(value as DashboardPeriod)}
            />
          </label>
          {period === 'custom' && (
            <>
              <label>
                Start date
                <input
                  type="date"
                  value={startDate}
                  onChange={(event) =>
                    setCustomRange((range) => ({ ...range, startDate: event.target.value }))
                  }
                />
              </label>
              <label>
                End date
                <input
                  type="date"
                  value={endDate}
                  onChange={(event) =>
                    setCustomRange((range) => ({ ...range, endDate: event.target.value }))
                  }
                />
              </label>
            </>
          )}
          <label>
            Projects
            <ReportEntityFilter
              label="Project"
              items={projects}
              selectedIds={projectIDs}
              onChange={setProjectIDs}
            />
          </label>
          {canManageOperations && (
            <label>
              Members
              <ReportEntityFilter
                label="Member"
                items={members}
                selectedIds={memberIDs}
                onChange={setMemberIDs}
              />
            </label>
          )}
        </div>
        {validRange && (
          <p className="dashboard-range muted">
            {calendarDate(startDate)} – {calendarDate(endDate)} · {timezone}
          </p>
        )}
      </section>
      {!validRange ? (
        <section className="card">
          <p className="muted" role="status">
            Select a valid date range. The end date must not precede the start date.
          </p>
        </section>
      ) : currentResult?.error ? (
        <section className="card dashboard-feedback" role="alert">
          <p>{currentResult.error}</p>
          <button
            type="button"
            className="secondary"
            onClick={() => setRetry((value) => value + 1)}
          >
            Retry
          </button>
        </section>
      ) : (
        <DashboardAnalytics
          analytics={currentResult?.analytics ?? null}
          loading={!currentResult}
          canManageOperations={canManageOperations}
        />
      )}
    </div>
  )
}
