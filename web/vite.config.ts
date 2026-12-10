import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vitest/config'
import { loadEnv, type Plugin } from 'vite'
import react from '@vitejs/plugin-react'

const configDir = fileURLToPath(new URL('.', import.meta.url))

function parseHttpsOrigin(raw: string | undefined): string | null {
  if (!raw) {
    return null
  }
  try {
    const parsed = new URL(raw.trim())
    return parsed.protocol === 'https:' ? parsed.origin : null
  } catch {
    return null
  }
}

function buildCloudflareHeaders(
  env: Record<string, string>,
  mode: string,
): {
  source: string
  apiOrigin: string | null
  mapOrigin: string | null
  mediaOrigin: string | null
  r2UploadOrigin: string | null
} {
  const apiOrigin = parseHttpsOrigin(env.VITE_API_BASE_URL)
  const mapOrigin = parseHttpsOrigin(env.VITE_BLUEMAP_URL)
  const mediaOrigin = parseHttpsOrigin(env.VITE_MEDIA_BASE_URL)
  const r2UploadOrigin = parseHttpsOrigin(env.VITE_R2_UPLOAD_ORIGIN)

  const isCloudflareBuild = Boolean(
    process.env.CF_PAGES || process.env.WORKERS_CI,
  )
  if (mode === 'production' && isCloudflareBuild && !apiOrigin) {
    throw new Error(
      'Cloudflare production builds require VITE_API_BASE_URL to be a valid https:// URL.',
    )
  }
  if (mode === 'production' && isCloudflareBuild) {
    if (!mediaOrigin) {
      console.warn(
        '[cloudflare-pages-headers] Warning: VITE_MEDIA_BASE_URL is unset; R2 screenshots and story covers will be blocked by CSP img-src.',
      )
    }
    if (!r2UploadOrigin) {
      console.warn(
        '[cloudflare-pages-headers] Warning: VITE_R2_UPLOAD_ORIGIN is unset; browser presigned R2 uploads will be blocked by CSP connect-src.',
      )
    }
  }

  const connectOrigins = ["'self'"]
  if (apiOrigin) {
    connectOrigins.push(apiOrigin)
  }
  if (r2UploadOrigin && !connectOrigins.includes(r2UploadOrigin)) {
    connectOrigins.push(r2UploadOrigin)
  }
  const connectSrc = connectOrigins.join(' ')

  const imgOrigins = [
    "'self'",
    'https://api.mineatar.io',
    'https://cdn.discordapp.com',
  ]
  if (mediaOrigin && !imgOrigins.includes(mediaOrigin)) {
    imgOrigins.push(mediaOrigin)
  }
  imgOrigins.push('data:', 'blob:')
  const imgSrc = imgOrigins.join(' ')

  const frameSrc = mapOrigin ?? "'none'"

  const csp = [
    "default-src 'self'",
    "script-src 'self'",
    "style-src 'self'",
    "font-src 'self'",
    `img-src ${imgSrc}`,
    `connect-src ${connectSrc}`,
    `frame-src ${frameSrc}`,
    "object-src 'none'",
    "frame-ancestors 'none'",
    "base-uri 'self'",
    "form-action 'self'",
  ].join('; ')

  const source = [
    '/assets/*',
    '  Cache-Control: public, max-age=31536000, immutable',
    '',
    '/fonts/*',
    '  Cache-Control: public, max-age=2592000',
    '',
    '/theme-init.js',
    '  Cache-Control: public, max-age=3600',
    '',
    '/*',
    '  X-Content-Type-Options: nosniff',
    '  Referrer-Policy: strict-origin-when-cross-origin',
    '  Cross-Origin-Opener-Policy: same-origin',
    '  Permissions-Policy: camera=(), microphone=(), geolocation=()',
    `  Content-Security-Policy: ${csp}`,
    '',
  ].join('\n')

  return { source, apiOrigin, mapOrigin, mediaOrigin, r2UploadOrigin }
}

function cloudflareHeadersPlugin(
  env: Record<string, string>,
  mode: string,
): Plugin {
  return {
    name: 'cloudflare-pages-headers',
    apply: 'build',
    generateBundle() {
      const { source, apiOrigin, mapOrigin, mediaOrigin, r2UploadOrigin } =
        buildCloudflareHeaders(env, mode)
      console.info(
        `[cloudflare-pages-headers] connect-src=${apiOrigin ?? "'self'"}${r2UploadOrigin ? ` ${r2UploadOrigin}` : ''} img-src=${mediaOrigin ?? 'default'} frame-src=${mapOrigin ?? "'none'"}`,
      )
      this.emitFile({
        type: 'asset',
        fileName: '_headers',
        source,
      })
    },
  }
}

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, configDir, 'VITE_')

  return {
    plugins: [react(), cloudflareHeadersPlugin(env, mode)],
    server: {
      proxy: {
        '/api': 'http://localhost:8080',
      },
    },
    test: {
      environment: 'jsdom',
      setupFiles: './src/test/setup.ts',
    },
  }
})
