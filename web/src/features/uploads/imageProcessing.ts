export const ALLOWED_IMAGE_MIME_TYPES = [
  'image/png',
  'image/jpeg',
  'image/webp',
] as const

export type AllowedImageMimeType = (typeof ALLOWED_IMAGE_MIME_TYPES)[number]

export type AllowedThumbMimeType = 'image/webp' | 'image/jpeg'

export const MAX_ORIGINAL_IMAGE_BYTES = 10 * 1024 * 1024
export const AUTO_COMPRESS_THRESHOLD_BYTES = 5 * 1024 * 1024
export const MAX_THUMB_IMAGE_BYTES = 1 * 1024 * 1024
export const THUMB_MAX_EDGE = 960
export const COMPRESSED_MAX_EDGE = 2560

export type PreparedImageUpload = {
  originalBlob: Blob
  originalContentType: AllowedImageMimeType
  thumbBlob: Blob
  thumbContentType: AllowedThumbMimeType
  width: number
  height: number
  wasCompressed: boolean
}

export function isAllowedImageMimeType(
  value: string,
): value is AllowedImageMimeType {
  return (ALLOWED_IMAGE_MIME_TYPES as readonly string[]).includes(value)
}

export function validateSelectedImageFile(file: File): string | null {
  if (!isAllowedImageMimeType(file.type)) {
    return 'Please choose a PNG, JPEG, or WebP image.'
  }
  if (file.size <= 0) {
    return 'The selected image file is empty.'
  }
  if (file.size > MAX_ORIGINAL_IMAGE_BYTES) {
    return 'Images must be 10 MB or smaller.'
  }
  return null
}

type DecodedImage = {
  width: number
  height: number
  drawTo: (ctx: CanvasRenderingContext2D, width: number, height: number) => void
  dispose: () => void
}

async function decodeImage(file: File): Promise<DecodedImage> {
  if (typeof createImageBitmap === 'function') {
    const bitmap = await createImageBitmap(file)
    return {
      width: bitmap.width,
      height: bitmap.height,
      drawTo: (ctx, width, height) =>
        ctx.drawImage(bitmap, 0, 0, width, height),
      dispose: () => bitmap.close(),
    }
  }

  const objectUrl = URL.createObjectURL(file)
  try {
    const img = await new Promise<HTMLImageElement>((resolve, reject) => {
      const el = new Image()
      el.onload = () => resolve(el)
      el.onerror = () =>
        reject(new Error('Could not decode the selected image.'))
      el.src = objectUrl
    })
    return {
      width: img.naturalWidth,
      height: img.naturalHeight,
      drawTo: (ctx, width, height) => ctx.drawImage(img, 0, 0, width, height),
      dispose: () => URL.revokeObjectURL(objectUrl),
    }
  } catch (err) {
    URL.revokeObjectURL(objectUrl)
    throw err
  }
}

function renderCanvasToBlob(
  decoded: DecodedImage,
  targetWidth: number,
  targetHeight: number,
  mimeType: AllowedThumbMimeType,
  quality: number,
): Promise<Blob> {
  const canvas = document.createElement('canvas')
  canvas.width = targetWidth
  canvas.height = targetHeight
  const ctx = canvas.getContext('2d')
  if (!ctx) {
    return Promise.reject(
      new Error('Your browser could not initialize an image canvas.'),
    )
  }
  ctx.imageSmoothingEnabled = true
  ctx.imageSmoothingQuality = 'high'
  decoded.drawTo(ctx, targetWidth, targetHeight)

  return new Promise<Blob>((resolve, reject) => {
    canvas.toBlob(
      (blob) => {
        if (!blob || blob.size === 0) {
          reject(
            new Error(`Failed to encode ${mimeType} image in this browser.`),
          )
          return
        }
        resolve(blob)
      },
      mimeType,
      quality,
    )
  })
}

async function encodeWebPOrJpeg(
  decoded: DecodedImage,
  targetWidth: number,
  targetHeight: number,
  quality: number,
): Promise<{ blob: Blob; contentType: AllowedThumbMimeType }> {
  try {
    const webp = await renderCanvasToBlob(
      decoded,
      targetWidth,
      targetHeight,
      'image/webp',
      quality,
    )
    // Check MIME before size: Safari silently returns image/png when asked for image/webp.
    if (webp.type === 'image/webp') {
      return { blob: webp, contentType: 'image/webp' }
    }
  } catch {
    // Fall through to JPEG fallback below.
  }

  const jpeg = await renderCanvasToBlob(
    decoded,
    targetWidth,
    targetHeight,
    'image/jpeg',
    quality,
  )
  if (jpeg.type !== 'image/jpeg') {
    throw new Error('This browser could not encode a WebP or JPEG image.')
  }
  return { blob: jpeg, contentType: 'image/jpeg' }
}

export function fitWithinMaxEdge(
  width: number,
  height: number,
  maxEdge: number,
): { width: number; height: number } {
  const longest = Math.max(width, height)
  if (longest <= maxEdge) {
    return { width, height }
  }
  const scale = maxEdge / longest
  return {
    width: Math.max(1, Math.round(width * scale)),
    height: Math.max(1, Math.round(height * scale)),
  }
}

export async function prepareImageForUpload(
  file: File,
): Promise<PreparedImageUpload> {
  const validationError = validateSelectedImageFile(file)
  if (validationError) {
    throw new Error(validationError)
  }

  const decoded = await decodeImage(file)
  try {
    if (decoded.width <= 0 || decoded.height <= 0) {
      throw new Error('Selected image has invalid dimensions.')
    }

    let originalBlob: Blob = file
    let originalContentType: AllowedImageMimeType =
      file.type as AllowedImageMimeType
    let width = decoded.width
    let height = decoded.height
    let wasCompressed = false

    const isJpeg = file.type === 'image/jpeg'
    const needsSizeOptimization = file.size > AUTO_COMPRESS_THRESHOLD_BYTES

    if (needsSizeOptimization) {
      const resized = fitWithinMaxEdge(
        decoded.width,
        decoded.height,
        COMPRESSED_MAX_EDGE,
      )
      let encoded = await encodeWebPOrJpeg(
        decoded,
        resized.width,
        resized.height,
        0.9,
      )
      if (encoded.blob.size > AUTO_COMPRESS_THRESHOLD_BYTES) {
        encoded = await encodeWebPOrJpeg(
          decoded,
          resized.width,
          resized.height,
          0.8,
        )
      }
      if (
        encoded.blob.size <= MAX_ORIGINAL_IMAGE_BYTES &&
        (isJpeg || encoded.blob.size < file.size)
      ) {
        originalBlob = encoded.blob
        originalContentType = encoded.contentType
        width = resized.width
        height = resized.height
        wasCompressed = true
      }
    } else if (isJpeg) {
      // Re-encode JPEGs through canvas so EXIF/GPS camera metadata is never published.
      const stripped = await renderCanvasToBlob(
        decoded,
        decoded.width,
        decoded.height,
        'image/jpeg',
        0.92,
      )
      if (
        stripped.type === 'image/jpeg' &&
        stripped.size <= MAX_ORIGINAL_IMAGE_BYTES
      ) {
        originalBlob = stripped
        originalContentType = 'image/jpeg'
      }
    }

    const thumbDims = fitWithinMaxEdge(
      decoded.width,
      decoded.height,
      THUMB_MAX_EDGE,
    )
    let thumbEncoded = await encodeWebPOrJpeg(
      decoded,
      thumbDims.width,
      thumbDims.height,
      0.82,
    )
    if (thumbEncoded.blob.size > MAX_THUMB_IMAGE_BYTES) {
      thumbEncoded = await encodeWebPOrJpeg(
        decoded,
        thumbDims.width,
        thumbDims.height,
        0.65,
      )
    }
    if (thumbEncoded.blob.size > MAX_THUMB_IMAGE_BYTES) {
      throw new Error('Could not generate a compact thumbnail for this image.')
    }

    return {
      originalBlob,
      originalContentType,
      thumbBlob: thumbEncoded.blob,
      thumbContentType: thumbEncoded.contentType,
      width,
      height,
      wasCompressed,
    }
  } finally {
    decoded.dispose()
  }
}

export function formatFileSize(bytes: number): string {
  if (bytes >= 1024 * 1024) {
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  }
  return `${Math.max(1, Math.round(bytes / 1024))} KB`
}
