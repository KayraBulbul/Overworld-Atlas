import { describe, expect, it } from 'vitest'
import { parsePlayersPage } from './playersApi'

describe('parsePlayersPage', () => {
  it('parses a valid paginated players payload', () => {
    const parsed = parsePlayersPage({
      players: [
        {
          minecraft_id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
          username: 'MagicGN',
        },
      ],
      page: 1,
      page_size: 12,
      total_items: 1,
      total_pages: 1,
      has_previous: false,
      has_next: false,
    })

    expect(parsed.players).toEqual([
      {
        minecraftId: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
        username: 'MagicGN',
      },
    ])
    expect(parsed.totalItems).toBe(1)
  })

  it('rejects malformed player payloads', () => {
    expect(() =>
      parsePlayersPage({
        players: [{ minecraft_id: '', username: 'MagicGN' }],
        page: 1,
        page_size: 12,
        total_items: 1,
        total_pages: 1,
        has_previous: false,
        has_next: false,
      }),
    ).toThrow()
  })
})
