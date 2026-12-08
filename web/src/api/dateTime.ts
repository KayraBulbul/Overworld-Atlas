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

const melbournePartsFormatter = new Intl.DateTimeFormat('en-CA', {
  timeZone: melbourneTimeZone,
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hourCycle: 'h23',
})

function formatTimePart(formatter: Intl.DateTimeFormat, date: Date) {
  return formatter
    .format(date)
    .replace(/\bam\b/gi, 'AM')
    .replace(/\bpm\b/gi, 'PM')
}

function getMelbourneParts(date: Date) {
  const map: Record<string, string> = {}
  for (const part of melbournePartsFormatter.formatToParts(date)) {
    if (part.type !== 'literal') {
      map[part.type] = part.value
    }
  }
  return {
    year: Number(map.year),
    month: Number(map.month),
    day: Number(map.day),
    hour: Number(map.hour === '24' ? '0' : map.hour),
    minute: Number(map.minute),
    second: Number(map.second),
  }
}

function melbourneOffsetMs(utcMs: number): number {
  const parts = getMelbourneParts(new Date(utcMs))
  const asUtc = Date.UTC(
    parts.year,
    parts.month - 1,
    parts.day,
    parts.hour,
    parts.minute,
    parts.second,
  )
  return asUtc - utcMs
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
    longDateFormatter.format(start) === longDateFormatter.format(end)

  if (sameDay) {
    return `${formatTimePart(timeFormatter, start)} - ${formatTimePart(timeWithZoneFormatter, end)}`
  }

  return `${formatTimePart(timeFormatter, start)} to ${shortDateFormatter.format(end)} ${formatTimePart(timeWithZoneFormatter, end)}`
}

/**
 * Formats an ISO timestamp into a `YYYY-MM-DDTHH:mm` value in Australia/Melbourne wall-clock time
 * for `<input type="datetime-local">`.
 */
export function utcIsoToMelbourneInput(iso: string | null): string {
  if (!iso) {
    return ''
  }
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) {
    return ''
  }
  const p = getMelbourneParts(date)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${p.year}-${pad(p.month)}-${pad(p.day)}T${pad(p.hour)}:${pad(p.minute)}`
}

/**
 * Converts a `YYYY-MM-DDTHH:mm` wall-clock value interpreted in Australia/Melbourne (AEST/AEDT)
 * into a UTC ISO-8601 string for the Go API.
 */
export function melbourneInputToUtcIso(localValue: string): string | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})$/.exec(
    localValue.trim(),
  )
  if (!match) {
    return null
  }
  const [, yearStr, monthStr, dayStr, hourStr, minuteStr] = match
  const year = Number(yearStr)
  const month = Number(monthStr)
  const day = Number(dayStr)
  const hour = Number(hourStr)
  const minute = Number(minuteStr)

  const wallAsUtc = Date.UTC(year, month - 1, day, hour, minute, 0)
  const firstGuess = wallAsUtc - melbourneOffsetMs(wallAsUtc)
  const refinedUtc = wallAsUtc - melbourneOffsetMs(firstGuess)
  return new Date(refinedUtc).toISOString()
}
