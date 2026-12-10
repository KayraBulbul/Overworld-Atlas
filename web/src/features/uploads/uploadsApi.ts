import { mutateApi } from '../../api/client'
import {
  prepareImageForUpload,
  type AllowedThumbMimeType,
} from './imageProcessing'

export type UploadPurpose = 'screenshot' | 'story_cover'

export type UploadStage = 'optimizing' | 'presigning' | 'uploading'

export type PresignedPut = {
  url: string
  headers: Record<string, string>
}

export type PresignUploadResponse = {
  uploadId: string
  expiresAt: string
  original: PresignedPut
  thumbnail: PresignedPut
}

export type PresignUploadPayload = {
  purpose: UploadPurpose
  contentType: string
  sizeBytes: number
  thumbContentType: AllowedThumbMimeType
  thumbSizeBytes: number
  width: number
  height: number
}

export function presignImageUpload(
  payload: PresignUploadPayload,
): Promise<PresignUploadResponse> {
  return mutateApi<PresignUploadResponse>('/uploads/presign', 'POST', payload)
}

async function putBlobToPresignedUrl(
  target: PresignedPut,
  blob: Blob,
): Promise<void> {
  const response = await fetch(target.url, {
    method: 'PUT',
    headers: target.headers,
    body: blob,
  })
  if (!response.ok) {
    throw new Error(
      `Storage upload failed (HTTP ${response.status}). Please try again.`,
    )
  }
}

export async function uploadImageToR2(
  purpose: UploadPurpose,
  file: File,
  onStage?: (stage: UploadStage) => void,
): Promise<{ uploadId: string; expiresAt: string; wasCompressed: boolean }> {
  onStage?.('optimizing')
  const prepared = await prepareImageForUpload(file)

  onStage?.('presigning')
  const presigned = await presignImageUpload({
    purpose,
    contentType: prepared.originalContentType,
    sizeBytes: prepared.originalBlob.size,
    thumbContentType: prepared.thumbContentType,
    thumbSizeBytes: prepared.thumbBlob.size,
    width: prepared.width,
    height: prepared.height,
  })

  onStage?.('uploading')
  await Promise.all([
    putBlobToPresignedUrl(presigned.original, prepared.originalBlob),
    putBlobToPresignedUrl(presigned.thumbnail, prepared.thumbBlob),
  ])

  return {
    uploadId: presigned.uploadId,
    expiresAt: presigned.expiresAt,
    wasCompressed: prepared.wasCompressed,
  }
}

export function isReusableUpload(
  cached: { file: File; uploadId: string; expiresAt: string } | null,
  file: File,
): boolean {
  if (!cached || cached.file !== file) {
    return false
  }
  const expiresMs = Date.parse(cached.expiresAt)
  return Number.isFinite(expiresMs) && expiresMs - Date.now() > 30_000
}
