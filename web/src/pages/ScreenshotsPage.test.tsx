import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { AuthUser } from '../features/auth/authApi'
import { AuthContext } from '../features/auth/authContext'
import {
  buildScreenshotMapLink,
  parseScreenshotMetadataForm,
  type ScreenshotItem,
} from '../features/screenshots/screenshotsApi'
import { validateSelectedImageFile } from '../features/uploads/imageProcessing'
import * as uploadsApi from '../features/uploads/uploadsApi'
import { renderWithQueryClient } from '../test/renderWithQueryClient'
import { ScreenshotsPage } from './ScreenshotsPage'

const authorUser: AuthUser = {
  userId: '00000000-0000-0000-0000-000000000002',
  discordId: '222222222222222222',
  discordUsername: 'spizl_dc',
  discordGlobalName: 'Spizl',
  discordAvatarUrl: null,
  role: 'member',
  themePreference: null,
  player: {
    playerId: '00000000-0000-0000-0000-000000000102',
    minecraftId: '10000000-0000-0000-0000-000000000102',
    username: 'Spizl',
  },
  canAuthor: true,
}

const sampleScreenshots: ScreenshotItem[] = [
  {
    id: '90000000-0000-0000-0000-000000000001',
    title: 'First light over Goon Mountain',
    caption: 'Early morning mist over the trading hall.',
    imageUrl: 'https://media.example.com/screenshots/orig/1.png',
    thumbUrl: 'https://media.example.com/screenshots/thumb/1.webp',
    width: 1920,
    height: 1080,
    // 21:00 UTC on Dec 9 == 08:00 AEDT on Dec 10 in Australia/Melbourne.
    takenAt: '2026-12-09T21:00:00Z',
    createdAt: '2026-12-09T21:00:00Z',
    dimension: 'overworld',
    coordinates: { x: -1129, y: 119, z: 1030 },
    uploader: {
      minecraftId: '10000000-0000-0000-0000-000000000102',
      username: 'Spizl',
    },
    canManage: true,
  },
  {
    id: '90000000-0000-0000-0000-000000000002',
    title: 'Nether ice tunnel',
    caption: '',
    imageUrl: 'https://media.example.com/screenshots/orig/2.png',
    thumbUrl: 'https://media.example.com/screenshots/thumb/2.webp',
    width: 1920,
    height: 1080,
    takenAt: '2026-12-07T00:00:00Z',
    createdAt: '2026-12-09T03:00:00Z',
    dimension: 'nether',
    coordinates: { x: -140, y: 120, z: 128 },
    uploader: {
      minecraftId: '10000000-0000-0000-0000-000000000103',
      username: 'MossByte',
    },
    canManage: false,
  },
]

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

describe('ScreenshotsPage & upload validation', () => {
  it('validates image file types, sizes, strict integer coordinates, and map links', () => {
    const svg = new File(['<svg/>'], 'bad.svg', { type: 'image/svg+xml' })
    expect(validateSelectedImageFile(svg)).toMatch(/PNG, JPEG, or WebP/)

    const validPng = new File([new Uint8Array(128)], 'ok.png', {
      type: 'image/png',
    })
    expect(validateSelectedImageFile(validPng)).toBeNull()

    expect(
      parseScreenshotMetadataForm({
        title: 'Bridge',
        caption: '',
        takenDate: '',
        dimension: '',
        coordX: '1e3',
        coordY: '',
        coordZ: '10',
      }).error,
    ).toMatch(/whole integers/)

    expect(
      parseScreenshotMetadataForm({
        title: 'Bridge',
        caption: '',
        takenDate: '',
        dimension: '',
        coordX: '0x10',
        coordY: '',
        coordZ: '10',
      }).error,
    ).toMatch(/whole integers/)

    expect(
      parseScreenshotMetadataForm({
        title: 'Bridge',
        caption: '',
        takenDate: '',
        dimension: '',
        coordX: '100',
        coordY: '',
        coordZ: '',
      }).error,
    ).toMatch(/X and Z/)

    const parsed = parseScreenshotMetadataForm({
      title: 'Mountain Base',
      caption: 'Night view',
      takenDate: '2026-12-09',
      dimension: '',
      coordX: '-1129',
      coordY: '119',
      coordZ: '1030',
    })
    expect(parsed.error).toBeUndefined()
    expect(parsed.payload?.dimension).toBe('overworld')
    expect(parsed.payload?.coordX).toBe(-1129)

    expect(buildScreenshotMapLink(sampleScreenshots[0])).toBe(
      '/map?x=-1129&z=1030&y=119',
    )
    expect(buildScreenshotMapLink(sampleScreenshots[1])).toBeNull()
  })

  it('renders paginated gallery, filters by dimension, and preserves Melbourne date on lightbox edit & delete', async () => {
    const user = userEvent.setup()
    let capturedPatchBody: Record<string, unknown> | null = null
    let deleteCalled = false

    const fetchMock = vi
      .fn()
      .mockImplementation((input: string, init?: RequestInit) => {
        if (init?.method === 'PATCH') {
          capturedPatchBody = JSON.parse(String(init.body)) as Record<
            string,
            unknown
          >
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                ...sampleScreenshots[0],
                caption: capturedPatchBody?.caption ?? '',
              }),
          })
        }
        if (init?.method === 'DELETE') {
          deleteCalled = true
          return Promise.resolve({ ok: true, status: 204 })
        }
        if (input.includes('dimension=nether')) {
          return Promise.resolve({
            ok: true,
            json: () =>
              Promise.resolve({
                screenshots: [sampleScreenshots[1]],
                page: 1,
                pageSize: 12,
                totalItems: 1,
                totalPages: 1,
                hasPrevious: false,
                hasNext: false,
              }),
          })
        }
        return Promise.resolve({
          ok: true,
          json: () =>
            Promise.resolve({
              screenshots: sampleScreenshots,
              page: 1,
              pageSize: 12,
              totalItems: 2,
              totalPages: 1,
              hasPrevious: false,
              hasNext: false,
            }),
        })
      })
    vi.stubGlobal('fetch', fetchMock)

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/screenshots']}>
        <AuthContext
          value={{
            user: authorUser,
            isLoading: false,
            isError: false,
            persistThemePreference: () => {},
          }}
        >
          <ScreenshotsPage />
        </AuthContext>
      </MemoryRouter>,
    )

    expect(await screen.findAllByTestId('screenshot-entry')).toHaveLength(2)

    await user.click(
      screen.getByRole('button', {
        name: 'View screenshot: First light over Goon Mountain',
      }),
    )

    expect(screen.getByRole('link', { name: /view on map/i })).toHaveAttribute(
      'href',
      '/map?x=-1129&z=1030&y=119',
    )

    // Open inline edit -> date input must show Melbourne date 2026-12-10, not UTC 2026-12-09.
    await user.click(screen.getByRole('button', { name: 'Edit details' }))
    const dateInput = screen.getByLabelText('Date taken') as HTMLInputElement
    expect(dateInput.value).toBe('2026-12-10')

    // Editing only caption omits takenAt so server preserves existing timestamp verbatim.
    const captionField = screen.getByLabelText('Caption (optional)')
    await user.clear(captionField)
    await user.type(captionField, 'Updated fog note')
    await user.click(screen.getByRole('button', { name: 'Save changes' }))

    await waitFor(() => {
      expect(capturedPatchBody).not.toBeNull()
    })
    expect(capturedPatchBody).toMatchObject({ caption: 'Updated fog note' })
    expect(capturedPatchBody).not.toHaveProperty('takenAt')

    // Delete screenshot via ConfirmDialog.
    await user.click(screen.getByRole('button', { name: 'Delete' }))
    await user.click(screen.getByRole('button', { name: 'Delete permanently' }))
    await waitFor(() => {
      expect(deleteCalled).toBe(true)
    })

    // Filter to Nether dimension.
    await user.click(screen.getByRole('button', { name: 'Nether' }))
    await waitFor(() => {
      expect(screen.getAllByTestId('screenshot-entry')).toHaveLength(1)
    })
    expect(screen.getByText('Nether ice tunnel')).toBeInTheDocument()
  })

  it('reuses cached uploadId when retrying screenshot publish after a finalize failure', async () => {
    const user = userEvent.setup()
    const uploadSpy = vi
      .spyOn(uploadsApi, 'uploadImageToR2')
      .mockResolvedValue({
        uploadId: '88888888-8888-4888-8888-888888888888',
        expiresAt: new Date(Date.now() + 180_000).toISOString(),
        wasCompressed: false,
      })

    let postAttempts = 0
    const fetchMock = vi
      .fn()
      .mockImplementation((_input: string, init?: RequestInit) => {
        if (init?.method === 'POST') {
          postAttempts++
          if (postAttempts === 1) {
            return Promise.resolve({
              ok: false,
              status: 500,
              json: () =>
                Promise.resolve({
                  error: { code: 'database_error', message: 'Temporary error' },
                }),
            })
          }
          return Promise.resolve({
            ok: true,
            status: 201,
            json: () => Promise.resolve(sampleScreenshots[0]),
          })
        }
        return Promise.resolve({
          ok: true,
          json: () =>
            Promise.resolve({
              screenshots: [],
              page: 1,
              pageSize: 12,
              totalItems: 0,
              totalPages: 0,
              hasPrevious: false,
              hasNext: false,
            }),
        })
      })
    vi.stubGlobal('fetch', fetchMock)

    renderWithQueryClient(
      <MemoryRouter initialEntries={['/screenshots']}>
        <AuthContext
          value={{
            user: authorUser,
            isLoading: false,
            isError: false,
            persistThemePreference: () => {},
          }}
        >
          <ScreenshotsPage />
        </AuthContext>
      </MemoryRouter>,
    )

    await user.click(
      await screen.findByRole('button', { name: 'Upload screenshot' }),
    )
    const fileInput = document.querySelector(
      '#screenshot-file-input',
    ) as HTMLInputElement
    const file = new File([new Uint8Array(64)], 'shot.png', {
      type: 'image/png',
    })
    await user.upload(fileInput, file)
    await user.type(screen.getByLabelText('Title'), 'Harbour sunrise')

    // First submit fails at POST /screenshots.
    await user.click(screen.getByRole('button', { name: 'Publish screenshot' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Temporary error',
    )
    expect(uploadSpy).toHaveBeenCalledTimes(1)

    // Retry reuses the same uploadId without re-uploading to R2!
    await user.click(screen.getByRole('button', { name: 'Publish screenshot' }))
    await waitFor(() => {
      expect(postAttempts).toBe(2)
    })
    expect(uploadSpy).toHaveBeenCalledTimes(1)
  })
})
