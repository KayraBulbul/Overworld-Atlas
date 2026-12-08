import { describe, expect, it } from 'vitest'
import { parseStoriesPage, parseStoryDetail } from './storiesApi'

describe('storiesApi parsers', () => {
  it('parses a stories page response', () => {
    const page = parseStoriesPage({
      stories: [
        {
          slug: 'bridge-beneath-the-fog',
          title: 'The Bridge Beneath the Fog',
          excerpt: 'Three rebuilds and two missing shulker boxes.',
          author: {
            minecraft_id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
            username: 'StoneLark',
          },
          published_at: '2026-07-24T12:00:00Z',
        },
      ],
      page: 1,
      page_size: 12,
      total_items: 1,
      total_pages: 1,
      has_previous: false,
      has_next: false,
    })

    expect(page.stories).toHaveLength(1)
    expect(page.stories[0].author.username).toBe('StoneLark')
  })

  it('parses a story detail response', () => {
    const detail = parseStoryDetail({
      slug: 'bridge-beneath-the-fog',
      title: 'The Bridge Beneath the Fog',
      excerpt: 'Excerpt',
      body: 'First paragraph.\n\nSecond paragraph.',
      author: {
        minecraft_id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
        username: 'StoneLark',
      },
      published_at: '2026-07-24T12:00:00Z',
      updated_at: '2026-07-24T12:00:00Z',
    })

    expect(detail.body).toContain('Second paragraph.')
  })

  it('rejects invalid published_at timestamps', () => {
    expect(() =>
      parseStoryDetail({
        slug: 'bad',
        title: 'Bad',
        excerpt: 'Bad',
        body: 'Body',
        author: {
          minecraft_id: 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa',
          username: 'StoneLark',
        },
        published_at: 'not-a-date',
        updated_at: null,
      }),
    ).toThrow()
  })
})
