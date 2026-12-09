import { describe, expect, it } from 'vitest'
import { resolveSecureBlueMapUrl } from './blueMap'

describe('resolveSecureBlueMapUrl', () => {
  it('accepts valid HTTPS URLs and trims surrounding whitespace', () => {
    expect(
      resolveSecureBlueMapUrl('  https://map.overworldatlas.example/  '),
    ).toBe('https://map.overworldatlas.example/')
  })

  it('applies a camera hash when provided', () => {
    expect(
      resolveSecureBlueMapUrl(
        'https://map.overworldatlas.example/',
        '#updatedgs:-1292:121:957:0:-3.14:1.38:0:0:free',
      ),
    ).toBe(
      'https://map.overworldatlas.example/#updatedgs:-1292:121:957:0:-3.14:1.38:0:0:free',
    )
    expect(
      resolveSecureBlueMapUrl(
        'https://map.overworldatlas.example/#old',
        'updatedgs:-1209:18:998:430:0:0:0:0:perspective',
      ),
    ).toBe(
      'https://map.overworldatlas.example/#updatedgs:-1209:18:998:430:0:0:0:0:perspective',
    )
  })

  it('rejects empty, invalid, HTTP, and script URLs', () => {
    expect(resolveSecureBlueMapUrl(undefined)).toBeNull()
    expect(resolveSecureBlueMapUrl('')).toBeNull()
    expect(resolveSecureBlueMapUrl('not-a-url')).toBeNull()
    expect(resolveSecureBlueMapUrl('http://51.161.199.235:25674/')).toBeNull()
    expect(resolveSecureBlueMapUrl('javascript:alert(1)')).toBeNull()
  })
})
