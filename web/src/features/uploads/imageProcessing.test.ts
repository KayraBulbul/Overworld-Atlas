import { afterEach, describe, expect, it, vi } from 'vitest'
import {
  AUTO_COMPRESS_THRESHOLD_BYTES,
  fitWithinMaxEdge,
  prepareImageForUpload,
  validateSelectedImageFile,
} from './imageProcessing'

function stubCanvasEnvironment({
  width,
  height,
  webpSupported = true,
  encodedSize = 4096,
}: {
  width: number
  height: number
  webpSupported?: boolean
  encodedSize?: number
}) {
  const drawCalls: Array<{ width: number; height: number }> = []
  const toBlobCalls: Array<{ mime: string; quality?: number }> = []

  vi.stubGlobal(
    'createImageBitmap',
    vi.fn().mockResolvedValue({
      width,
      height,
      close: vi.fn(),
    }),
  )

  const originalCreateElement = document.createElement.bind(document)
  vi.spyOn(document, 'createElement').mockImplementation((tag: string) => {
    if (tag !== 'canvas') {
      return originalCreateElement(tag)
    }
    const fakeCanvas = {
      width: 0,
      height: 0,
      getContext: () => ({
        imageSmoothingEnabled: true,
        imageSmoothingQuality: 'high',
        drawImage: (
          _img: unknown,
          _x: number,
          _y: number,
          w: number,
          h: number,
        ) => {
          drawCalls.push({ width: w, height: h })
        },
      }),
      toBlob: (
        cb: (blob: Blob | null) => void,
        type?: string,
        quality?: number,
      ) => {
        const requested = type ?? 'image/png'
        toBlobCalls.push({ mime: requested, quality })
        if (requested === 'image/webp' && !webpSupported) {
          // Simulate Safari returning image/png instead of image/webp.
          cb(new Blob([new Uint8Array(encodedSize)], { type: 'image/png' }))
          return
        }
        cb(new Blob([new Uint8Array(encodedSize)], { type: requested }))
      },
    }
    return fakeCanvas as unknown as HTMLElement
  })

  return { drawCalls, toBlobCalls }
}

describe('imageProcessing', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
  })

  it('rejects unsupported types, empty files, and >10MB files', () => {
    expect(
      validateSelectedImageFile(
        new File(['<svg/>'], 'x.svg', { type: 'image/svg+xml' }),
      ),
    ).toMatch(/PNG, JPEG, or WebP/)
    expect(
      validateSelectedImageFile(
        new File([], 'empty.png', { type: 'image/png' }),
      ),
    ).toMatch(/empty/)
    const tooLarge = new File(
      [new Uint8Array(10 * 1024 * 1024 + 1)],
      'big.png',
      {
        type: 'image/png',
      },
    )
    expect(validateSelectedImageFile(tooLarge)).toMatch(/10 MB/)
  })

  it('falls back to JPEG thumbnail when Safari returns PNG for image/webp', async () => {
    const { toBlobCalls } = stubCanvasEnvironment({
      width: 1920,
      height: 1080,
      webpSupported: false,
      encodedSize: 2048,
    })

    const png = new File([new Uint8Array(50_000)], 'capture.png', {
      type: 'image/png',
    })
    const prepared = await prepareImageForUpload(png)

    expect(prepared.originalBlob).toBe(png)
    expect(prepared.originalContentType).toBe('image/png')
    expect(prepared.thumbContentType).toBe('image/jpeg')
    expect(prepared.thumbBlob.type).toBe('image/jpeg')
    expect(toBlobCalls.some((c) => c.mime === 'image/webp')).toBe(true)
    expect(toBlobCalls.some((c) => c.mime === 'image/jpeg')).toBe(true)
  })

  it('re-encodes JPEGs under 5 MB to strip EXIF metadata', async () => {
    stubCanvasEnvironment({
      width: 1200,
      height: 800,
      webpSupported: true,
      encodedSize: 12_000,
    })

    const jpeg = new File([new Uint8Array(20_000)], 'photo.jpg', {
      type: 'image/jpeg',
    })
    const prepared = await prepareImageForUpload(jpeg)

    expect(prepared.originalBlob).not.toBe(jpeg)
    expect(prepared.originalContentType).toBe('image/jpeg')
    expect(prepared.thumbContentType).toBe('image/webp')
  })

  it('compresses >5MB PNGs to WebP and bounds tall thumbnails on longest edge', async () => {
    const { drawCalls } = stubCanvasEnvironment({
      width: 1000,
      height: 4000,
      webpSupported: true,
      encodedSize: 300_000,
    })

    const hugePng = new File(
      [new Uint8Array(AUTO_COMPRESS_THRESHOLD_BYTES + 100_000)],
      'tall.png',
      { type: 'image/png' },
    )
    const prepared = await prepareImageForUpload(hugePng)

    expect(prepared.wasCompressed).toBe(true)
    expect(prepared.originalContentType).toBe('image/webp')
    expect(prepared.width).toBe(640)
    expect(prepared.height).toBe(2560)
    expect(fitWithinMaxEdge(1000, 4000, 960)).toEqual({
      width: 240,
      height: 960,
    })
    expect(drawCalls).toContainEqual({ width: 240, height: 960 })
  })
})
