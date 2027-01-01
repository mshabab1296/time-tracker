export type User = {
  id: string
  email: string
  name: string
  timezone: string
  emailVerified: boolean
}
export type OrganizationRole = 'ADMIN' | 'MANAGER' | 'MEMBER'
export type Organization = { id: string; name: string; timezone: string; role: OrganizationRole }
export type Project = { id: string; name: string; assignedMemberIds?: string[] }
export type Tag = { id: string; name: string; createdAt?: string }
export type Ticket = {
  id: string
  organizationId: string
  createdByUserId: string
  reference: string
  title: string
  createdAt: string
}
export type TicketPage = { items: Ticket[]; total: number; limit: number; offset: number }
export type Member = {
  id: string
  email: string
  name: string
  timezone: string
  role: OrganizationRole
}
export type Invitation = { id: string; organizationName: string; expiresAt: string }
export type SentInvitation = {
  id: string
  email: string
  status: 'PENDING' | 'ACCEPTED' | 'DECLINED' | 'EXPIRED' | 'CANCELLED'
  expiresAt: string
}
export type ActiveTimer = {
  id: string
  organizationId: string
  projectId: string
  ticketIds: string[]
  ticketReferences: string[]
  description: string
  tagIds: string[]
  status: 'RUNNING' | 'PAUSED'
  durationSeconds: number
}
export type CompletedEntry = {
  id: string
  projectName: string
  ticketReferences: string[]
  description: string
  startedAt: string | null
  endedAt: string | null
  entryDate?: string
  durationSeconds: number
  sourceType: 'TIMER' | 'MANUAL' | 'IMPORTED'
  tags: string[]
}
export type TodayEntry = CompletedEntry & {
  dayStartedAt: string | null
  dayEndedAt: string | null
}
export type EntryTag = { id: string; name: string }
export type EntryTicket = { id: string; reference: string; title: string }
export type CompletedEntryItem = {
  id: string
  organizationId: string
  userId: string
  userName: string
  timezone: string
  projectId: string
  projectName: string
  tickets: EntryTicket[]
  description: string
  sourceType: 'TIMER' | 'MANUAL' | 'IMPORTED'
  entryDate?: string
  startedAt: string | null
  endedAt: string | null
  durationSeconds: number
  tags: EntryTag[]
}
export type CompletedEntryPage = {
  items: CompletedEntryItem[]
  total: number
  limit: number
  offset: number
  timezone: string
}
export type CompletedEntryDetail = CompletedEntryItem & {
  events: { type: 'START' | 'PAUSE' | 'RESUME' | 'STOP'; occurredAt: string }[]
}
export type SplitSource = {
  id: string
  sourceType: 'TIMER' | 'MANUAL'
  status: 'RUNNING' | 'PAUSED' | 'STOPPED'
  timezone: string
  projectId: string
  projectName: string
  description: string
  startedAt: string
  endedAt: string | null
  durationSeconds: number
  updatedAt: string
}
export type SplitPart = {
  id?: string
  status: 'RUNNING' | 'PAUSED' | 'STOPPED'
  startedAt: string
  endedAt: string | null
  durationSeconds: number
}
export type SplitPreview = { first: SplitPart; second: SplitPart; asOf: string }
export type ReportEntryItem = CompletedEntryItem & { reportDurationSeconds: number }
export type ReportPage = {
  items: ReportEntryItem[]
  total: number
  totalDurationSeconds: number
  limit: number
  offset: number
  timezone: string
  startDate: string
  endDate: string
}
export type SummaryValue = {
  dimension: 'member' | 'project' | 'tag' | 'ticket' | 'date'
  key: string
  label: string
}
export type SummaryPage = {
  items: { values: SummaryValue[]; durationSeconds: number }[]
  total: number
  totalDurationSeconds: number
  limit: number
  offset: number
  timezone: string
  startDate: string
  endDate: string
  groupBy: SummaryValue['dimension'][]
  dateGrouping: 'day' | 'week' | 'month'
}
export type AnalyticsGroup = { key: string; label: string; durationSeconds: number }
export type ReportAnalytics = {
  totalDurationSeconds: number
  timezone: string
  startDate: string
  endDate: string
  dateGrouping: 'day' | 'week' | 'month'
  dates: AnalyticsGroup[]
  projects: AnalyticsGroup[]
  members: AnalyticsGroup[]
  tickets: AnalyticsGroup[]
  tags: AnalyticsGroup[]
}
export type WeekSummary = { weekStart: string; days: { date: string; durationSeconds: number }[] }
export type Page =
  | 'dashboard'
  | 'tracker'
  | 'entries'
  | 'reports'
  | 'projects'
  | 'tickets'
  | 'tags'
  | 'team'
  | 'settings'
  | 'profile'
export type RenameTarget = { kind: 'projects' | 'tags'; resource: Project | Tag }
