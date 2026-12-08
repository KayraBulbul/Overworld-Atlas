export function parsePageParam(raw: string | null): number {
  if (!raw) {
    return 1
  }
  const parsed = Number.parseInt(raw, 10)
  return Number.isInteger(parsed) && parsed >= 1 ? parsed : 1
}
