import { mutateApi } from '../../api/client'
import { prepareImageForUpload } from './imageProcessing'

export type UploadPurpose = 'screenshot' | 'story_cover'

export type UploadStage = 'optimizing' | 'presigning' | 'uploading'

type PresignedPut = {
  url: string
  headers: Record<string, string>
}

type PresignUploadResponse = {
  uploadId: string
  expiresAt: string
  original: PresignedPut
  thumbnail: PresignedPut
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
) {
  onStage?.('optimizing')
  const prepared = await prepareImageForUpload(file)

  onStage?.('presigning')
  const presigned = await mutateApi<PresignUploadResponse>(
    '/uploads/presign',
    'POST',
    {
      purpose,
      contentType: prepared.originalContentType,
      sizeBytes: prepared.originalBlob.size,
      thumbContentType: prepared.thumbContentType,
      thumbSizeBytes: prepared.thumbBlob.size,
      width: prepared.width,
      height: prepared.height,
    },
  )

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
