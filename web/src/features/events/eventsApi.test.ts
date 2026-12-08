import { describe, expect, it } from 'vitest'
import { parseEventDetail, parseEventsPage } from './eventsApi'

describe('eventsApi parsers', () => {
  it('parses an events page with nullable end_date', () => {
    const page = parseEventsPage({
      status: 'upcoming',
      events: [
        {
          slug: 'end-city-expedition',
          title: 'End City Expedition',
          description: 'Bring spare gear.',
          organiser: {
            minecraft_id: 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
            username: 'MossByte',
          },
          start_date: '2026-08-08T09:00:00Z',
          end_date: null,
          published_at: '2026-08-01T00:00:00Z',
          status: 'upcoming',
        },
      ],
      page: 1,
      page_size: 12,
      total_items: 1,
      total_pages: 1,
      has_previous: false,
      has_next: false,
    })

    expect(page.events[0].endDate).toBeNull()
    expect(page.status).toBe('upcoming')
  })

  it('rejects unknown event statuses', () => {
    expect(() =>
      parseEventDetail({
        slug: 'bad',
        title: 'Bad',
        description: 'Bad',
        organiser: {
          minecraft_id: 'bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb',
          username: 'MossByte',
        },
        start_date: '2026-08-08T09:00:00Z',
        end_date: null,
        published_at: '2026-08-01T00:00:00Z',
        updated_at: '2026-08-01T00:00:00Z',
        status: 'cancelled',
      }),
    ).toThrow()
  })
})
