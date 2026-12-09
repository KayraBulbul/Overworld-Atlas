export function resolveSecureBlueMapUrl(
  raw: string | undefined,
  hash?: string,
): string | null {
  if (!raw) {
    return null
  }
  try {
    const parsed = new URL(raw.trim())
    if (parsed.protocol !== 'https:') {
      return null
    }
    const trimmedHash = hash?.trim()
    if (trimmedHash) {
      parsed.hash = trimmedHash.startsWith('#')
        ? trimmedHash
        : `#${trimmedHash}`
    }
    return parsed.toString()
  } catch {
    return null
  }
}
