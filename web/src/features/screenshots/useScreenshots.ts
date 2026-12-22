import {
  keepPreviousData,
  useQuery,
  type QueryClient,
} from '@tanstack/react-query'
import { useCacheMutation } from '../../api/useCacheMutation'
import {
  createScreenshot,
  deleteScreenshot,
  fetchAccountScreenshots,
  fetchScreenshotById,
  fetchScreenshots,
  updateScreenshot,
  type FetchScreenshotsParams,
  type ScreenshotItem,
} from './screenshotsApi'

const accountScreenshotsQueryKey = ['account', 'screenshots']
const screenshotListKeys = [['screenshots', 'list'], accountScreenshotsQueryKey]

function screenshotDetailQueryKey(id: string) {
  return ['screenshots', 'detail', id]
}

function cacheScreenshot(queryClient: QueryClient, saved: ScreenshotItem) {
  queryClient.setQueryData(screenshotDetailQueryKey(saved.id), saved)
}

export function useScreenshots({
  page = 1,
  pageSize = 12,
  dimension = '',
}: FetchScreenshotsParams = {}) {
  const params = { page, pageSize, dimension }

  return useQuery({
    queryKey: ['screenshots', 'list', params],
    queryFn: ({ signal }) => fetchScreenshots(params, signal),
    placeholderData: keepPreviousData,
  })
}

export function useScreenshot(id: string, enabled: boolean) {
  return useQuery({
    queryKey: screenshotDetailQueryKey(id),
    queryFn: ({ signal }) => fetchScreenshotById(id, signal),
    enabled: enabled && id.length > 0,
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
  return useCacheMutation(createScreenshot, screenshotListKeys, cacheScreenshot)
}

export function useUpdateScreenshot() {
  return useCacheMutation(updateScreenshot, screenshotListKeys, cacheScreenshot)
}

export function useDeleteScreenshot() {
  return useCacheMutation(
    deleteScreenshot,
    screenshotListKeys,
    (queryClient, _, id) =>
      queryClient.removeQueries({ queryKey: screenshotDetailQueryKey(id) }),
  )
}
