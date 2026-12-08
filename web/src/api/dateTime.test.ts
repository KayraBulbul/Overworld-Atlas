import { describe, expect, it } from 'vitest'
import {
  formatEventFullDate,
  formatEventShortDate,
  formatEventTimeRange,
  formatStoryDate,
  melbourneInputToUtcIso,
  utcIsoToMelbourneInput,
} from './dateTime'

describe('Melbourne dateTime formatting', () => {
  it('formats winter UTC instants in AEST (UTC+10)', () => {
    const startIso = '2026-08-08T09:00:00Z'
    const endIso = '2026-08-08T11:30:00Z'

    expect(formatEventShortDate(startIso)).toBe('8 Aug')
    expect(formatEventFullDate(startIso)).toBe('8 August 2026')
    expect(formatEventTimeRange(startIso, null)).toContain('7:00 PM')
    expect(formatEventTimeRange(startIso, null)).toContain('AEST')
    expect(formatEventTimeRange(startIso, endIso)).toContain(
      '7:00 PM - 9:30 PM',
    )
    expect(formatEventTimeRange(startIso, endIso)).toContain('AEST')
  })

  it('formats summer UTC instants in AEDT (UTC+11)', () => {
    const startIso = '2026-01-15T08:00:00Z'

    expect(formatEventShortDate(startIso)).toBe('15 Jan')
    expect(formatEventTimeRange(startIso, null)).toContain('7:00 PM')
    expect(formatEventTimeRange(startIso, null)).toContain('AEDT')
  })

  it('formats story publication dates and handles missing publication date', () => {
    expect(formatStoryDate('2026-07-24T02:00:00Z')).toBe('24 July 2026')
    expect(formatStoryDate(null)).toBe('Date pending')
  })

  it('converts Melbourne datetime-local strings to and from UTC across AEST and AEDT', () => {
    // Winter: AEST (+10:00)
    expect(melbourneInputToUtcIso('2026-08-08T19:00')).toBe(
      '2026-08-08T09:00:00.000Z',
    )
    expect(utcIsoToMelbourneInput('2026-08-08T09:00:00.000Z')).toBe(
      '2026-08-08T19:00',
    )

    // Summer: AEDT (+11:00)
    expect(melbourneInputToUtcIso('2026-01-15T19:00')).toBe(
      '2026-01-15T08:00:00.000Z',
    )
    expect(utcIsoToMelbourneInput('2026-01-15T08:00:00.000Z')).toBe(
      '2026-01-15T19:00',
    )

    expect(melbourneInputToUtcIso('invalid')).toBeNull()
    expect(utcIsoToMelbourneInput(null)).toBe('')
  })

  it('handles Melbourne DST transition nights deterministically', () => {
    // October 2026 spring-forward (2026-10-04 02:00 AEST jumps to 03:00 AEDT):
    // 01:30 is AEST (+10) -> 15:30 UTC previous day; 03:30 is AEDT (+11) -> 16:30 UTC previous day.
    expect(melbourneInputToUtcIso('2026-10-04T01:30')).toBe(
      '2026-10-03T15:30:00.000Z',
    )
    expect(melbourneInputToUtcIso('2026-10-04T03:30')).toBe(
      '2026-10-03T16:30:00.000Z',
    )

    // April 2026 fall-back (2026-04-05 03:00 AEDT falls back to 02:00 AEST):
    // Ambiguous 02:30 resolves deterministically to AEST (+10) -> 16:30 UTC previous day.
    expect(melbourneInputToUtcIso('2026-04-05T02:30')).toBe(
      '2026-04-04T16:30:00.000Z',
    )
  })
})
