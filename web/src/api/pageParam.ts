export function parsePageParam(raw: string | null): number {
  if (!raw) {
    return 1
  }
  const parsed = Number.parseInt(raw, 10)
  return Number.isInteger(parsed) && parsed >= 1 ? parsed : 1
}

export function parseInteger(raw: string): number | null {
  const trimmed = raw.trim()
  const value = Number(trimmed)
  return /^-?\d+$/.test(trimmed) && Number.isSafeInteger(value) ? value : null
}
