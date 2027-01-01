import type { AnalyticsGroup, ReportAnalytics } from '../../types/domain'
import { hoursMinutes } from '../../utils/time'
import { calendarDayCount } from './dashboardDates'

const colors = [
  'var(--chart-1)',
  'var(--chart-2)',
  'var(--chart-3)',
  'var(--chart-4)',
  'var(--chart-5)',
  'var(--chart-6)',
]

function dateBuckets(analytics: ReportAnalytics): AnalyticsGroup[] {
  const values = new Map(analytics.dates.map((item) => [item.key, item]))
  const start = new Date(`${analytics.startDate}T12:00:00Z`)
  const end = new Date(`${analytics.endDate}T12:00:00Z`)
  const cursor = new Date(start)
  if (analytics.dateGrouping === 'week')
    cursor.setUTCDate(cursor.getUTCDate() - ((cursor.getUTCDay() + 6) % 7))
  if (analytics.dateGrouping === 'month') cursor.setUTCDate(1)
  const buckets: AnalyticsGroup[] = []
  while (cursor <= end) {
    const key = cursor.toISOString().slice(0, analytics.dateGrouping === 'month' ? 7 : 10)
    const label = cursor.toLocaleDateString('en-GB', {
      timeZone: 'UTC',
      day: analytics.dateGrouping === 'month' ? undefined : 'numeric',
      month: 'short',
      year: analytics.dateGrouping === 'month' ? 'numeric' : undefined,
    })
    buckets.push(values.get(key) ?? { key, label, durationSeconds: 0 })
    if (analytics.dateGrouping === 'month') cursor.setUTCMonth(cursor.getUTCMonth() + 1)
    else cursor.setUTCDate(cursor.getUTCDate() + (analytics.dateGrouping === 'week' ? 7 : 1))
  }
  return buckets
}

function TrendChart({ analytics }: { analytics: ReportAnalytics }) {
  const buckets = dateBuckets(analytics)
  const maximum = Math.max(1, ...buckets.map((item) => item.durationSeconds))
  return (
    <figure className="analytics-chart analytics-trend">
      <figcaption>Time by {analytics.dateGrouping}</figcaption>
      <div className="analytics-trend-scroll">
        <div className="analytics-trend-bars">
          {buckets.map((item) => (
            <div
              className="analytics-trend-item"
              key={item.key}
              title={`${item.label}: ${hoursMinutes(item.durationSeconds)}`}
              role="img"
              aria-label={`${item.label}: ${hoursMinutes(item.durationSeconds)}`}
            >
              <div className="analytics-trend-track">
                <span style={{ height: `${(item.durationSeconds / maximum) * 100}%` }} />
              </div>
              <small>{item.label}</small>
            </div>
          ))}
        </div>
      </div>
    </figure>
  )
}

function ProjectChart({ items, total }: { items: AnalyticsGroup[]; total: number }) {
  const shown = items.slice(0, 5)
  const other = items.slice(5).reduce((sum, item) => sum + item.durationSeconds, 0)
  const slices = other
    ? [...shown, { key: 'other', label: 'Other projects', durationSeconds: other }]
    : shown
  let start = 0
  const gradient = slices
    .map((item, index) => {
      const end = start + (item.durationSeconds / total) * 100
      const stop = `${colors[index]} ${start}% ${end}%`
      start = end
      return stop
    })
    .join(', ')
  return (
    <figure className="analytics-chart">
      <figcaption>Time by project</figcaption>
      <div className="analytics-donut-layout">
        <div
          className="analytics-donut"
          style={{ background: `conic-gradient(${gradient})` }}
          role="img"
          aria-label="Project time distribution"
        >
          <span>{hoursMinutes(total)}</span>
        </div>
        <ul className="analytics-legend">
          {slices.map((item, index) => (
            <li key={item.key}>
              <i style={{ background: colors[index] }} aria-hidden="true" />
              <span title={item.label}>{item.label}</span>
              <strong>{hoursMinutes(item.durationSeconds)}</strong>
            </li>
          ))}
        </ul>
      </div>
    </figure>
  )
}

function RankedChart({
  title,
  items,
  note,
}: {
  title: string
  items: AnalyticsGroup[]
  note?: string
}) {
  const top = items.slice(0, 6)
  const maximum = Math.max(1, ...top.map((item) => item.durationSeconds))
  if (!top.length) return null
  return (
    <figure className="analytics-chart">
      <figcaption>{title}</figcaption>
      {note && <p className="analytics-note">{note}</p>}
      <ol className="analytics-ranking">
        {top.map((item) => (
          <li key={item.key}>
            <div>
              <span title={item.label}>{item.label}</span>
              <strong>{hoursMinutes(item.durationSeconds)}</strong>
            </div>
            <span className="analytics-rank-track">
              <span style={{ width: `${(item.durationSeconds / maximum) * 100}%` }} />
            </span>
          </li>
        ))}
      </ol>
    </figure>
  )
}

export function DashboardAnalytics({
  analytics,
  loading,
  canManageOperations,
}: {
  analytics: ReportAnalytics | null
  loading: boolean
  canManageOperations: boolean
}) {
  const metrics = [
    { label: 'Total tracked', value: analytics && hoursMinutes(analytics.totalDurationSeconds) },
    {
      label: 'Daily average',
      value:
        analytics &&
        hoursMinutes(
          Math.floor(
            analytics.totalDurationSeconds /
              calendarDayCount(analytics.startDate, analytics.endDate),
          ),
        ),
      note: 'Per calendar day',
    },
    ...(canManageOperations
      ? [
          {
            label: 'Active members',
            value:
              analytics && analytics.members.filter((member) => member.durationSeconds > 0).length,
            note: 'Members with tracked time',
          },
        ]
      : []),
    {
      label: 'Projects worked on',
      value:
        analytics && analytics.projects.filter((project) => project.durationSeconds > 0).length,
    },
  ]
  return (
    <section className="dashboard-analytics" aria-label="Time analytics" aria-busy={loading}>
      <div className="dashboard-metrics">
        {metrics.map((metric) => (
          <div className="card dashboard-metric" key={metric.label}>
            <span className="muted">{metric.label}</span>
            <strong>{metric.value ?? '—'}</strong>
            {'note' in metric && <small className="muted">{metric.note}</small>}
          </div>
        ))}
      </div>
      {!analytics ? (
        <div className="card">
          <p className="muted" role="status">
            Loading analytics…
          </p>
        </div>
      ) : analytics.totalDurationSeconds === 0 ? (
        <div className="card">
          <p className="muted" role="status">
            No tracked time matches these filters.
          </p>
        </div>
      ) : (
        <div className="analytics-grid">
          <TrendChart analytics={analytics} />
          <ProjectChart items={analytics.projects} total={analytics.totalDurationSeconds} />
          {canManageOperations && <RankedChart title="Time by member" items={analytics.members} />}
          <RankedChart
            title="Top tickets"
            items={analytics.tickets}
            note="Entries linked to multiple tickets count in each ticket."
          />
          <RankedChart
            title="Top tags"
            items={analytics.tags}
            note="Entries with multiple tags count in each tag."
          />
        </div>
      )}
    </section>
  )
}
