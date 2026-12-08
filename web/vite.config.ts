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
): { source: string; apiOrigin: string | null; mapOrigin: string | null } {
  const apiOrigin = parseHttpsOrigin(env.VITE_API_BASE_URL)
  const mapOrigin = parseHttpsOrigin(env.VITE_BLUEMAP_URL)

  const isCloudflareBuild = Boolean(
    process.env.CF_PAGES || process.env.WORKERS_CI,
  )
  if (mode === 'production' && isCloudflareBuild && !apiOrigin) {
    throw new Error(
      'Cloudflare production builds require VITE_API_BASE_URL to be a valid https:// URL.',
    )
  }

  const connectSrc = apiOrigin ? `'self' ${apiOrigin}` : "'self'"
  const frameSrc = mapOrigin ?? "'none'"

  const csp = [
    "default-src 'self'",
    "script-src 'self'",
    "style-src 'self'",
    "font-src 'self'",
    "img-src 'self' https://api.mineatar.io https://cdn.discordapp.com data:",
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

  return { source, apiOrigin, mapOrigin }
}

function cloudflareHeadersPlugin(
  env: Record<string, string>,
  mode: string,
): Plugin {
  return {
    name: 'cloudflare-pages-headers',
    apply: 'build',
    generateBundle() {
      const { source, apiOrigin, mapOrigin } = buildCloudflareHeaders(env, mode)
      console.info(
        `[cloudflare-pages-headers] connect-src=${apiOrigin ?? "'self'"} frame-src=${mapOrigin ?? "'none'"}`,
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
