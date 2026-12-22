import { useEffect, useRef, useState } from 'react'
import { ApiError } from '../../api/client'
import { validateSelectedImageFile } from './imageProcessing'
import {
  uploadImageToR2,
  type UploadPurpose,
  type UploadStage,
} from './uploadsApi'

const unusableUploadCodes = [
  'invalid_upload',
  'upload_expired',
  'upload_already_used',
  'upload_not_found',
  'invalid_image_content',
]

export function useImageUpload(purpose: UploadPurpose) {
  const [file, setFile] = useState<File | null>(null)
  const [previewUrl, setPreviewUrl] = useState<string | null>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const cachedRef = useRef<{
    file: File
    uploadId: string
    expiresAt: string
  } | null>(null)

  useEffect(() => {
    if (!file) {
      setPreviewUrl(null)
      return
    }
    const url = URL.createObjectURL(file)
    setPreviewUrl(url)
    return () => URL.revokeObjectURL(url)
  }, [file])

  function forgetUpload() {
    cachedRef.current = null
  }

  return {
    file,
    previewUrl,
    inputRef,
    forgetUpload,

    selectFile(selected: File | null): string | null {
      if (!selected) {
        return null
      }
      const error = validateSelectedImageFile(selected)
      if (!error) {
        forgetUpload()
        setFile(selected)
      }
      return error
    },

    clear() {
      forgetUpload()
      setFile(null)
      if (inputRef.current) {
        inputRef.current.value = ''
      }
    },

    async upload(
      selected: File,
      onStage: (stage: UploadStage) => void,
    ): Promise<string> {
      const cached = cachedRef.current
      if (
        cached?.file === selected &&
        Date.parse(cached.expiresAt) - Date.now() > 30_000
      ) {
        return cached.uploadId
      }
      const uploaded = await uploadImageToR2(purpose, selected, onStage)
      cachedRef.current = { file: selected, ...uploaded }
      return uploaded.uploadId
    },

    handleUploadError(error: unknown, fallback: string): string {
      if (
        error instanceof ApiError &&
        unusableUploadCodes.includes(error.code)
      ) {
        forgetUpload()
      }
      return error instanceof Error ? error.message : fallback
    },
  }
}
