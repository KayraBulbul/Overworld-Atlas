import {
  keepPreviousData,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query'
import {
  createScreenshot,
  deleteScreenshot,
  fetchAccountScreenshots,
  fetchScreenshotById,
  fetchScreenshots,
  updateScreenshot,
  type CreateScreenshotPayload,
  type FetchScreenshotsParams,
  type ScreenshotMetadataPayload,
} from './screenshotsApi'

export const accountScreenshotsQueryKey = ['account', 'screenshots'] as const

export function screenshotsQueryKey(params: FetchScreenshotsParams) {
  return [
    'screenshots',
    'list',
    {
      page: params.page ?? 1,
      pageSize: params.pageSize ?? 12,
      dimension: params.dimension ?? '',
    },
  ] as const
}

export function screenshotDetailQueryKey(id: string) {
  return ['screenshots', 'detail', id] as const
}

export function useScreenshots(
  params: FetchScreenshotsParams = {},
  options: { enabled?: boolean } = {},
) {
  return useQuery({
    queryKey: screenshotsQueryKey(params),
    queryFn: ({ signal }) => fetchScreenshots(params, signal),
    placeholderData: keepPreviousData,
    enabled: options.enabled ?? true,
  })
}

export function useScreenshot(id: string, options: { enabled?: boolean } = {}) {
  return useQuery({
    queryKey: screenshotDetailQueryKey(id),
    queryFn: ({ signal }) => fetchScreenshotById(id, signal),
    enabled: id.length > 0 && (options.enabled ?? true),
  })
}

export function useAccountScreenshots(enabled: boolean) {
  return useQuery({
    queryKey: accountScreenshotsQueryKey,
    queryFn: ({ signal }) => fetchAccountScreenshots(signal),
    enabled,
  })
}

export function useCreateScreenshot() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (payload: CreateScreenshotPayload) => createScreenshot(payload),
    onSuccess: (created) => {
      queryClient.setQueryData(screenshotDetailQueryKey(created.id), created)
      void queryClient.invalidateQueries({ queryKey: ['screenshots', 'list'] })
      void queryClient.invalidateQueries({
        queryKey: accountScreenshotsQueryKey,
      })
    },
  })
}

export function useUpdateScreenshot() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: ({
      id,
      payload,
    }: {
      id: string
      payload: ScreenshotMetadataPayload
    }) => updateScreenshot(id, payload),
    onSuccess: (updated) => {
      queryClient.setQueryData(screenshotDetailQueryKey(updated.id), updated)
      void queryClient.invalidateQueries({ queryKey: ['screenshots', 'list'] })
      void queryClient.invalidateQueries({
        queryKey: accountScreenshotsQueryKey,
      })
    },
  })
}

export function useDeleteScreenshot() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (id: string) => deleteScreenshot(id),
    onSuccess: (_, id) => {
      queryClient.removeQueries({ queryKey: screenshotDetailQueryKey(id) })
      void queryClient.invalidateQueries({ queryKey: ['screenshots', 'list'] })
      void queryClient.invalidateQueries({
        queryKey: accountScreenshotsQueryKey,
      })
    },
  })
}
