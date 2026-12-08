export function resolveSecureBlueMapUrl(
  raw: string | undefined,
): string | null {
  if (!raw) {
    return null
  }
  try {
    const parsed = new URL(raw.trim())
    return parsed.protocol === 'https:' ? parsed.toString() : null
  } catch {
    return null
  }
}
