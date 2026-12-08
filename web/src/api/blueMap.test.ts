import { describe, expect, it } from 'vitest'
import { resolveSecureBlueMapUrl } from './blueMap'

describe('resolveSecureBlueMapUrl', () => {
  it('accepts valid HTTPS URLs and trims surrounding whitespace', () => {
    expect(
      resolveSecureBlueMapUrl('  https://map.overworldatlas.example/  '),
    ).toBe('https://map.overworldatlas.example/')
  })

  it('rejects empty, invalid, HTTP, and script URLs', () => {
    expect(resolveSecureBlueMapUrl(undefined)).toBeNull()
    expect(resolveSecureBlueMapUrl('')).toBeNull()
    expect(resolveSecureBlueMapUrl('not-a-url')).toBeNull()
    expect(resolveSecureBlueMapUrl('http://51.161.199.235:25674/')).toBeNull()
    expect(resolveSecureBlueMapUrl('javascript:alert(1)')).toBeNull()
  })
})
