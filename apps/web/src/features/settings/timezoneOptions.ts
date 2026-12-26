const supportedTimezones = Intl.supportedValuesOf('timeZone')

export function timezoneOptions(current: string) {
  return [
    ...new Set([
      'UTC',
      Intl.DateTimeFormat().resolvedOptions().timeZone,
      current,
      ...supportedTimezones,
    ]),
  ]
    .filter(Boolean)
    .map((timezone) => ({ value: timezone, label: timezone }))
}
