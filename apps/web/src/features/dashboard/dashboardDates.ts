export type DashboardPeriod =
  'today' | 'this-week' | 'last-week' | 'this-month' | 'last-month' | 'custom'

export type DashboardDateRange = { startDate: string; endDate: string }

export const dashboardPeriods: { value: DashboardPeriod; label: string }[] = [
  { value: 'today', label: 'Today' },
  { value: 'this-week', label: 'This week' },
  { value: 'last-week', label: 'Last week' },
  { value: 'this-month', label: 'This month' },
  { value: 'last-month', label: 'Last month' },
  { value: 'custom', label: 'Custom range' },
]

const dayMs = 86_400_000
const dateString = (date: Date) => date.toISOString().slice(0, 10)

// Work with calendar days in UTC, after determining today in the selected timezone.
export function dashboardDateRange(
  period: Exclude<DashboardPeriod, 'custom'>,
  today: string,
): DashboardDateRange {
  const date = new Date(`${today}T00:00:00Z`)
  const monday = new Date(date.getTime() - ((date.getUTCDay() + 6) % 7) * dayMs)
  switch (period) {
    case 'today':
      return { startDate: today, endDate: today }
    case 'this-week':
      return { startDate: dateString(monday), endDate: today }
    case 'last-week':
      return {
        startDate: dateString(new Date(monday.getTime() - 7 * dayMs)),
        endDate: dateString(new Date(monday.getTime() - dayMs)),
      }
    case 'this-month':
      return { startDate: `${today.slice(0, 7)}-01`, endDate: today }
    case 'last-month':
      return {
        startDate: dateString(new Date(Date.UTC(date.getUTCFullYear(), date.getUTCMonth() - 1, 1))),
        endDate: dateString(new Date(Date.UTC(date.getUTCFullYear(), date.getUTCMonth(), 0))),
      }
  }
}

export function calendarDayCount(startDate: string, endDate: string) {
  return (Date.parse(`${endDate}T00:00:00Z`) - Date.parse(`${startDate}T00:00:00Z`)) / dayMs + 1
}
