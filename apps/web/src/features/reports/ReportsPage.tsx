import { useReports } from './useReports'
import { calendarDate, entryDateTime, hoursMinutes } from '../../utils/time'
import { EmptyState } from '../../components/ui/EmptyState'
import type { SummaryValue } from '../../types/domain'
import { TicketPicker } from '../tickets/TicketPicker'
import { TagMultiSelect } from '../../components/ui/TagMultiSelect'
import { SingleSelect } from '../../components/ui/SingleSelect'
import { ReportEntityFilter } from './ReportEntityFilter'
import { ReportDownloadMenu } from './ReportDownloadMenu'
import { ReportGroupByFilter, ReportGroupOrder } from './ReportGroupByFilter'
import { ReportAnalyticsPanel } from './ReportAnalyticsPanel'

function reportDateLabel(date: string) {
  const [year, month, day] = date.split('-')
  return `${day}/${month}/${year}`
}

export function ReportsPage() {
  const {
    reportView,
    selectReportView,
    report,
    summary,
    analytics,
    analyticsLoading,
    groupingDirty,
    timezoneSource,
    reportStartDate,
    setReportStartDate,
    reportEndDate,
    setReportEndDate,
    canManageOperations,
    changeTimezoneSource,
    setReportUserIDs,
    reportUserIDs,
    members,
    user,
    reportProjectIDs,
    organizationID,
    reportTicketIDs,
    setReportTicketIDs,
    setReportProjectIDs,
    projects,
    tags,
    reportTagIDs,
    setReportTagIDs,
    toggleReportTag,
    reportGroupBy,
    changeReportGroups,
    reportDateGrouping,
    changeDateGrouping,
    applySummaryGrouping,
    reportLoading,
    reportExporting,
    reportQueries,
    loadReport,
    downloadReport,
  } = useReports()
  const activeReport = reportView === 'detailed' ? report : summary
  const groupOptions: SummaryValue['dimension'][] = ['member', 'project', 'ticket', 'tag', 'date']
  return (
    <div className="report-layout">
      <section className="card report-filters">
        <div className="section-heading">
          <div>
            <h2>Report filters</h2>
            <p>Dates are interpreted in the report timezone.</p>
          </div>
        </div>
        <div className="report-filter-grid">
          <label>
            Start date
            <input
              type="date"
              value={reportStartDate}
              onChange={(event) => setReportStartDate(event.target.value)}
            />
          </label>
          <label>
            End date
            <input
              type="date"
              value={reportEndDate}
              onChange={(event) => setReportEndDate(event.target.value)}
            />
          </label>
          <label>
            Project
            <ReportEntityFilter
              label="Project"
              items={projects}
              selectedIds={reportProjectIDs}
              onChange={setReportProjectIDs}
            />
          </label>
          <label className="report-member-filter">
            Members
            <ReportEntityFilter
              label="Member"
              items={canManageOperations ? members : [{ id: user.id, name: user.name }]}
              selectedIds={canManageOperations ? reportUserIDs : [user.id]}
              onChange={setReportUserIDs}
              disabled={!canManageOperations}
            />
          </label>
          <label>
            Tickets
            <TicketPicker
              organizationID={organizationID}
              value={reportTicketIDs}
              onChange={setReportTicketIDs}
            />
          </label>
          <fieldset className="report-tag-filter">
            <legend>Tags</legend>
            <TagMultiSelect
              tags={tags}
              selectedIds={reportTagIDs}
              onToggle={toggleReportTag}
              onBulkChange={setReportTagIDs}
              showRecentByDefault
            />
          </fieldset>
          <label className="report-timezone-filter">
            Time zone
            <SingleSelect
              label="Time zone"
              value={timezoneSource}
              onValueChange={(value) => changeTimezoneSource(value as 'user' | 'organization')}
              options={[
                { value: 'user', label: 'My timezone' },
                { value: 'organization', label: 'Organization timezone' },
              ]}
            />
          </label>
          <div className="report-actions">
            <button
              aria-busy={reportLoading}
              disabled={
                reportLoading ||
                !reportStartDate ||
                !reportEndDate ||
                reportExporting ||
                (reportView === 'summary' && (groupingDirty || !reportGroupBy.length))
              }
              onClick={() => void loadReport()}
            >
              {reportLoading ? 'Loading…' : 'Run report'}
            </button>
          </div>
        </div>
      </section>
      <ReportAnalyticsPanel analytics={analytics} loading={analyticsLoading} canManageOperations={canManageOperations} />
      <section className="card report-results">
        <div className="section-heading">
          <div>
            <div
              className="report-tabs"
              role="tablist"
              aria-label="Report results"
              onKeyDown={(event) => {
                if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
                event.preventDefault()
                const next = reportView === 'summary' ? 'detailed' : 'summary'
                selectReportView(next)
                document.getElementById(`${next}-report-tab`)?.focus()
              }}
            >
              <button
                id="summary-report-tab"
                type="button"
                role="tab"
                aria-selected={reportView === 'summary'}
                aria-controls="report-results-panel"
                tabIndex={reportView === 'summary' ? 0 : -1}
                onClick={() => selectReportView('summary')}
              >
                Summary
              </button>
              <button
                id="detailed-report-tab"
                type="button"
                role="tab"
                aria-selected={reportView === 'detailed'}
                aria-controls="report-results-panel"
                tabIndex={reportView === 'detailed' ? 0 : -1}
                onClick={() => selectReportView('detailed')}
              >
                Detailed
              </button>
            </div>
          </div>
          <div className="report-results-tools">
            {activeReport && (
              <div className="report-total">
                <small>Total time</small>
                <strong>{hoursMinutes(activeReport.totalDurationSeconds)}</strong>
                <span className="report-period">
                  {reportDateLabel(activeReport.startDate)} –{' '}
                  {reportDateLabel(activeReport.endDate)}
                  {' · '}
                  {activeReport.timezone}
                </span>
              </div>
            )}
            <ReportDownloadMenu
              key={reportView}
              loading={reportExporting}
              disabled={
                !activeReport || !reportQueries[reportView] || reportLoading || reportExporting
              }
              onDownload={(format) => void downloadReport(format)}
            />
          </div>
        </div>
        <div
          id="report-results-panel"
          role="tabpanel"
          aria-labelledby={reportView === 'summary' ? 'summary-report-tab' : 'detailed-report-tab'}
        >
          {reportView === 'summary' && (
            <div className="report-summary-settings">
              <div className="report-summary-settings-fields">
                <ReportGroupByFilter
                  options={groupOptions}
                  value={reportGroupBy}
                  onChange={changeReportGroups}
                />
                {reportGroupBy.includes('date') && (
                  <label className="date-grouping">
                    Date grouping
                    <SingleSelect
                      label="Date grouping"
                      value={reportDateGrouping}
                      onValueChange={(value) =>
                        changeDateGrouping(value as 'day' | 'week' | 'month')
                      }
                      options={[
                        { value: 'day', label: 'Day' },
                        { value: 'week', label: 'Week (Mon–Sun)' },
                        { value: 'month', label: 'Month' },
                      ]}
                    />
                  </label>
                )}
                <button
                  type="button"
                  className="report-apply-button"
                  aria-busy={reportLoading}
                  disabled={
                    !reportGroupBy.length ||
                    reportLoading ||
                    reportExporting ||
                    (!groupingDirty && !!summary)
                  }
                  onClick={() => void applySummaryGrouping()}
                >
                  Apply
                </button>
              </div>
              {reportGroupBy.length > 0 && (
                <ReportGroupOrder value={reportGroupBy} onChange={changeReportGroups} />
              )}
              {!reportGroupBy.length && (
                <small className="report-group-hint">Select at least one field to group by.</small>
              )}
            </div>
          )}
          {reportView === 'detailed' ? (
            report?.items.length ? (
              <div className="entries-table-scroll">
                <table className="entries-table report-detail-table">
                  <caption>Detailed report entries</caption>
                  <thead>
                    <tr>
                      <th scope="col">Description</th>
                      <th scope="col">Member</th>
                      <th scope="col">Project</th>
                      <th scope="col">Tickets / tags</th>
                      <th scope="col">Date / start</th>
                      <th scope="col">End</th>
                      <th scope="col">Duration</th>
                    </tr>
                  </thead>
                  <tbody>
                    {report.items.map((entry) => (
                      <tr key={entry.id}>
                        <th scope="row" className="entries-description">
                          <strong>{entry.description}</strong>
                          <small>
                            {entry.sourceType === 'TIMER'
                              ? 'Timer'
                              : entry.sourceType === 'IMPORTED'
                                ? 'Imported'
                                : 'Manual'}
                          </small>
                        </th>
                        <td data-label="Member">
                          {entry.userName}
                          <small>{report.timezone}</small>
                        </td>
                        <td data-label="Project">{entry.projectName}</td>
                        <td data-label="Tickets / tags">
                          <span>
                            {entry.tickets.length
                              ? entry.tickets.map((ticket) => ticket.reference).join(', ')
                              : '—'}
                          </span>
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
                              {entryDateTime(entry.startedAt!, report.timezone)}
                            </time>
                          )}
                        </td>
                        <td data-label="End" className="entries-timestamp">
                          {entry.sourceType === 'IMPORTED' ? (
                            '—'
                          ) : (
                            <time dateTime={entry.endedAt ?? undefined}>
                              {entryDateTime(entry.endedAt!, report.timezone)}
                            </time>
                          )}
                        </td>
                        <td data-label="Duration" className="entries-duration">
                          {hoursMinutes(entry.reportDurationSeconds)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <EmptyState
                title={report ? 'No matching entries' : 'Report not run yet'}
                text={
                  report
                    ? 'Adjust the filters to broaden the result.'
                    : 'Your filtered completed entries will appear here.'
                }
                compact
              />
            )
          ) : summary?.items.length ? (
            <div className="summary-table-scroll">
              <table className="summary-results-table">
                <caption>Summary report grouped by {summary.groupBy.join(', ')}</caption>
                <thead>
                  <tr>
                    {summary.groupBy.map((dimension) => (
                      <th key={dimension} scope="col">
                        {dimension}
                      </th>
                    ))}
                    <th scope="col">Duration</th>
                  </tr>
                </thead>
                <tbody>
                  {summary.items.map((row, index) => (
                    <tr key={`${row.values.map((value) => value.key).join('-')}-${index}`}>
                      {summary.groupBy.map((dimension, columnIndex) => {
                        const label =
                          row.values.find((value) => value.dimension === dimension)?.label ?? '—'
                        return columnIndex === 0 ? (
                          <th key={dimension} scope="row">
                            {label}
                          </th>
                        ) : (
                          <td key={dimension}>{label}</td>
                        )
                      })}
                      <td className="summary-duration">{hoursMinutes(row.durationSeconds)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <EmptyState
              title={summary ? 'No matching groups' : 'Summary not run yet'}
              text={
                summary
                  ? 'Adjust the filters or grouping.'
                  : 'Select the grouping order and run the report.'
              }
              compact
            />
          )}
          {activeReport && activeReport.total > activeReport.limit && (
            <div className="pagination">
              <button
                className="secondary"
                disabled={reportLoading || activeReport.offset === 0}
                onClick={() =>
                  void loadReport(reportView, Math.max(0, activeReport.offset - activeReport.limit))
                }
              >
                Previous
              </button>
              <span>
                {activeReport.offset + 1}–
                {Math.min(activeReport.offset + activeReport.limit, activeReport.total)} of{' '}
                {activeReport.total}
              </span>
              <button
                className="secondary"
                disabled={
                  reportLoading || activeReport.offset + activeReport.limit >= activeReport.total
                }
                onClick={() =>
                  void loadReport(reportView, activeReport.offset + activeReport.limit)
                }
              >
                Next
              </button>
            </div>
          )}
        </div>
      </section>
    </div>
  )
}
