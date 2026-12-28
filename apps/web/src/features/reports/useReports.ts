import { useEffect, useRef, useState } from 'react'
import { api, type APIResponse } from '../../api/client'
import type { ReportAnalytics, ReportPage, SummaryPage, SummaryValue } from '../../types/domain'
import { firstDayOfMonth, localDate } from '../../utils/time'
import { useWorkspace } from '../dashboard/WorkspaceContext'

export function useReports() {
  const { organizationID, canManageOperations, user, members, projects, tags, setMessage } = useWorkspace()
  const [report, setReport] = useState<ReportPage | null>(null)
  const [summary, setSummary] = useState<SummaryPage | null>(null)
  const [analytics, setAnalytics] = useState<ReportAnalytics | null>(null)
  const [analyticsLoading, setAnalyticsLoading] = useState(false)
  const [reportView, setReportView] = useState<'summary' | 'detailed'>('summary')

  const [timezoneSource, setTimezoneSource] = useState<'user' | 'organization'>('user')

  useEffect(() => {
    setTimezoneSource(canManageOperations ? 'organization' : 'user')
  }, [canManageOperations])

  const [reportStartDate, setReportStartDate] = useState(firstDayOfMonth)

  const [reportEndDate, setReportEndDate] = useState(() => localDate())

  const [reportUserIDs, setReportUserIDs] = useState<string[]>([])

  const [reportProjectIDs, setReportProjectIDs] = useState<string[]>([])
  const [reportTicketIDs, setReportTicketIDs] = useState<string[]>([])

  const [reportTagIDs, setReportTagIDs] = useState<string[]>([])

  const [reportGroupBy, setReportGroupBy] = useState<SummaryValue['dimension'][]>(['ticket'])
  const [appliedGroupBy, setAppliedGroupBy] = useState<SummaryValue['dimension'][]>(['ticket'])
  const [reportDateGrouping, setReportDateGrouping] = useState<'day' | 'week' | 'month'>('day')
  const [appliedDateGrouping, setAppliedDateGrouping] = useState<'day' | 'week' | 'month'>('day')
  const [reportQueries, setReportQueries] = useState({ summary: '', detailed: '' })
  const groupingDirty =
    reportGroupBy.join(',') !== appliedGroupBy.join(',') ||
    (reportGroupBy.includes('date') && reportDateGrouping !== appliedDateGrouping)

  const [reportLoading, setReportLoading] = useState(false)
  const [reportExporting, setReportExporting] = useState(false)
  const pendingRequests = useRef(0)
  const requestSequence = useRef({ summary: 0, detailed: 0 })
  const inFlight = useRef({ summary: '', detailed: '' })
  const analyticsQuery = useRef('')
  const analyticsInFlight = useRef('')
  const analyticsSequence = useRef(0)

  function reportParameters(
    view: 'summary' | 'detailed',
    offset = 0,
    groups = appliedGroupBy,
    dateGrouping = appliedDateGrouping,
  ) {
    const parameters = new URLSearchParams({
      organizationId: organizationID,
      timezone: timezoneSource,
      startDate: reportStartDate,
      endDate: reportEndDate,
      limit: '25',
      offset: String(offset),
    })
    if (canManageOperations) reportUserIDs.forEach((id) => parameters.append('userId', id))
    reportProjectIDs.forEach((id) => parameters.append('projectId', id))
    reportTicketIDs.forEach((id) => parameters.append('ticketId', id))
    reportTagIDs.forEach((id) => parameters.append('tagId', id))
    if (view === 'summary') {
      parameters.set('dateGrouping', dateGrouping)
      groups.forEach((dimension) => parameters.append('groupBy', dimension))
    }
    return parameters
  }

  async function loadReport(
    view: 'summary' | 'detailed' = reportView,
    offset = 0,
    groups = appliedGroupBy,
    dateGrouping = appliedDateGrouping,
  ) {
    if (!organizationID) return
    if (offset === 0) void loadAnalytics()
    const parameters = reportParameters(view, offset, groups, dateGrouping)
    const requestQuery = parameters.toString()
    if (inFlight.current[view] === requestQuery) return
    const query = reportParameters(view, 0, groups, dateGrouping).toString()
    inFlight.current[view] = requestQuery
    const sequence = ++requestSequence.current[view]
    pendingRequests.current++
    setReportLoading(true)
    try {
      if (view === 'detailed') {
        const result = await api<ReportPage>(`/reports/entries?${parameters}`)
        if (sequence !== requestSequence.current[view]) return
        if (result.error) setMessage(result.error.message, 'error')
        else {
          setReport(result.data)
          setReportQueries((current) => ({ ...current, detailed: query }))
        }
      } else {
        const result = await api<SummaryPage>(`/reports/summary?${parameters}`)
        if (sequence !== requestSequence.current[view]) return
        if (result.error) setMessage(result.error.message, 'error')
        else {
          setSummary(result.data)
          setReportQueries((current) => ({ ...current, summary: query }))
        }
      }
    } catch {
      if (sequence === requestSequence.current[view])
        setMessage('Unable to load the report.', 'error')
    } finally {
      if (inFlight.current[view] === requestQuery) inFlight.current[view] = ''
      pendingRequests.current--
      setReportLoading(pendingRequests.current > 0)
    }
  }

  async function loadAnalytics() {
    const query = reportParameters('detailed').toString()
    if (analyticsQuery.current === query || analyticsInFlight.current === query) return
    analyticsInFlight.current = query
    const sequence = ++analyticsSequence.current
    setAnalytics(null)
    setAnalyticsLoading(true)
    try {
      const result = await api<ReportAnalytics>(`/reports/analytics?${query}`)
      if (sequence !== analyticsSequence.current) return
      if (result.error) setMessage(result.error.message, 'error')
      else {
        setAnalytics(result.data)
        analyticsQuery.current = query
      }
    } catch {
      if (sequence === analyticsSequence.current) setMessage('Unable to load analytics.', 'error')
    } finally {
      if (analyticsInFlight.current === query) analyticsInFlight.current = ''
      if (sequence === analyticsSequence.current) setAnalyticsLoading(false)
    }
  }

  function selectReportView(view: 'summary' | 'detailed') {
    setReportView(view)
    const query = reportParameters(view).toString()
    if (reportQueries[view] !== query) void loadReport(view, 0)
  }

  async function applySummaryGrouping() {
    if (!reportGroupBy.length) return
    setAppliedGroupBy(reportGroupBy)
    setAppliedDateGrouping(reportDateGrouping)
    setSummary(null)
    setReportQueries((current) => ({ ...current, summary: '' }))
    await loadReport('summary', 0, reportGroupBy, reportDateGrouping)
  }

  async function downloadReport(format: 'excel' | 'csv' | 'pdf' | 'json') {
    const query = reportQueries[reportView]
    if (!query) return
    setReportExporting(true)
    try {
      const response = await fetch(`/api/v1/reports/export?format=${format}&${query}`, {
        credentials: 'include',
      })
      if (!response.ok) {
        const result = (await response.json()) as APIResponse<never>
        setMessage(result.error?.message ?? 'Unable to download the report.', 'error')
        return
      }
      const blob = await response.blob()
      const url = URL.createObjectURL(blob)
      const link = document.createElement('a')
      link.href = url
      link.download =
        response.headers.get('Content-Disposition')?.match(/filename="([^"]+)"/)?.[1] ??
        `time-report.${format === 'excel' ? 'xlsx' : format}`
      document.body.appendChild(link)
      link.click()
      link.remove()
      window.setTimeout(() => URL.revokeObjectURL(url), 1000)
    } catch {
      setMessage('Unable to download the report.', 'error')
    } finally {
      setReportExporting(false)
    }
  }

  function toggleReportTag(id: string) {
    setReportTagIDs((values) =>
      values.includes(id) ? values.filter((value) => value !== id) : [...values, id],
    )
  }

  function changeReportGroups(next: SummaryValue['dimension'][]) {
    setReportGroupBy(next)
  }

  function changeTimezoneSource(source: 'user' | 'organization') {
    setTimezoneSource(source)
    setReport(null)
    setSummary(null)
    setAnalytics(null)
    analyticsQuery.current = ''
    analyticsSequence.current++
    setAnalyticsLoading(false)
    setReportQueries({ summary: '', detailed: '' })
  }

  function changeDateGrouping(value: 'day' | 'week' | 'month') {
    setReportDateGrouping(value)
  }

  return {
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
  }
}
