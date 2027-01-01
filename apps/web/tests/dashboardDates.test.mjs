import assert from 'node:assert/strict'
import test from 'node:test'
import { calendarDayCount, dashboardDateRange } from '../src/features/dashboard/dashboardDates.ts'

test('current week starts on Monday and ends today', () => {
  assert.deepEqual(dashboardDateRange('this-week', '2027-01-01'), {
    startDate: '2026-12-28',
    endDate: '2027-01-01',
  })
  assert.deepEqual(dashboardDateRange('this-week', '2027-01-04'), {
    startDate: '2027-01-04',
    endDate: '2027-01-04',
  })
})

test('last week and last month use full periods across year boundaries', () => {
  assert.deepEqual(dashboardDateRange('last-week', '2027-01-01'), {
    startDate: '2026-12-21',
    endDate: '2026-12-27',
  })
  assert.deepEqual(dashboardDateRange('last-month', '2027-01-01'), {
    startDate: '2026-12-01',
    endDate: '2026-12-31',
  })
})

test('today and current month end today; previous month handles leap years', () => {
  assert.deepEqual(dashboardDateRange('today', '2028-03-12'), {
    startDate: '2028-03-12',
    endDate: '2028-03-12',
  })
  assert.deepEqual(dashboardDateRange('this-month', '2028-03-12'), {
    startDate: '2028-03-01',
    endDate: '2028-03-12',
  })
  assert.deepEqual(dashboardDateRange('last-month', '2028-03-12'), {
    startDate: '2028-02-01',
    endDate: '2028-02-29',
  })
})

test('daily average divisor is inclusive and independent of daylight saving time', () => {
  assert.equal(calendarDayCount('2027-03-13', '2027-03-15'), 3)
  assert.equal(calendarDayCount('2027-01-01', '2027-01-01'), 1)
})
