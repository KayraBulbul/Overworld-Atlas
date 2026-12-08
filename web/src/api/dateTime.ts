const melbourneTimeZone = 'Australia/Melbourne'

const longDateFormatter = new Intl.DateTimeFormat('en-AU', {
  timeZone: melbourneTimeZone,
  day: 'numeric',
  month: 'long',
  year: 'numeric',
})

const shortDateFormatter = new Intl.DateTimeFormat('en-AU', {
  timeZone: melbourneTimeZone,
  day: 'numeric',
  month: 'short',
})

const dateKeyFormatter = new Intl.DateTimeFormat('en-AU', {
  timeZone: melbourneTimeZone,
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
})

const timeFormatter = new Intl.DateTimeFormat('en-AU', {
  timeZone: melbourneTimeZone,
  hour: 'numeric',
  minute: '2-digit',
  hour12: true,
})

const timeWithZoneFormatter = new Intl.DateTimeFormat('en-AU', {
  timeZone: melbourneTimeZone,
  hour: 'numeric',
  minute: '2-digit',
  hour12: true,
  timeZoneName: 'short',
})

function formatTimePart(formatter: Intl.DateTimeFormat, date: Date) {
  return formatter
    .format(date)
    .replace(/\bam\b/gi, 'AM')
    .replace(/\bpm\b/gi, 'PM')
}

export function formatStoryDate(iso: string | null): string {
  if (!iso) {
    return 'Date pending'
  }

  return longDateFormatter.format(new Date(iso))
}

export function formatEventShortDate(iso: string): string {
  return shortDateFormatter.format(new Date(iso))
}

export function formatEventFullDate(iso: string): string {
  return longDateFormatter.format(new Date(iso))
}

export function formatEventTimeRange(
  startIso: string,
  endIso: string | null,
): string {
  const start = new Date(startIso)

  if (!endIso) {
    return formatTimePart(timeWithZoneFormatter, start)
  }

  const end = new Date(endIso)
  const sameDay =
    dateKeyFormatter.format(start) === dateKeyFormatter.format(end)

  if (sameDay) {
    return `${formatTimePart(timeFormatter, start)} - ${formatTimePart(timeWithZoneFormatter, end)}`
  }

  return `${formatTimePart(timeFormatter, start)} to ${shortDateFormatter.format(end)} ${formatTimePart(timeWithZoneFormatter, end)}`
}
