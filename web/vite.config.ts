import { defineConfig } from 'vitest/config'
import { loadEnv, type Plugin } from 'vite'
import react from '@vitejs/plugin-react'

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

function buildCloudflareHeaders(env: Record<string, string>): string {
  const apiOrigin = parseHttpsOrigin(env.VITE_API_BASE_URL)
  const mapOrigin = parseHttpsOrigin(env.VITE_BLUEMAP_URL)

  const connectSrc = apiOrigin ? `'self' ${apiOrigin}` : "'self'"
  const frameSrc = mapOrigin ?? "'none'"

  const csp = [
    "default-src 'self'",
    "script-src 'self'",
    "style-src 'self'",
    "font-src 'self'",
    "img-src 'self' https://api.mineatar.io data:",
    `connect-src ${connectSrc}`,
    `frame-src ${frameSrc}`,
    "frame-ancestors 'none'",
    "base-uri 'self'",
    "form-action 'self'",
  ].join('; ')

  return [
    '/assets/*',
    '  Cache-Control: public, max-age=31536000, immutable',
    '',
    '/fonts/*',
    '  Cache-Control: public, max-age=31536000, immutable',
    '',
    '/theme-init.js',
    '  Cache-Control: public, max-age=3600',
    '',
    '/*',
    '  X-Content-Type-Options: nosniff',
    '  Referrer-Policy: strict-origin-when-cross-origin',
    '  Permissions-Policy: camera=(), microphone=(), geolocation=()',
    `  Content-Security-Policy: ${csp}`,
    '',
  ].join('\n')
}

function cloudflareHeadersPlugin(env: Record<string, string>): Plugin {
  return {
    name: 'cloudflare-pages-headers',
    apply: 'build',
    generateBundle() {
      this.emitFile({
        type: 'asset',
        fileName: '_headers',
        source: buildCloudflareHeaders(env),
      })
    },
  }
}

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), 'VITE_')

  return {
    plugins: [react(), cloudflareHeadersPlugin(env)],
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
