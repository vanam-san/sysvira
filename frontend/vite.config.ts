import { fileURLToPath } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import vue from '@vitejs/plugin-vue'
import { defineConfig, type Plugin } from 'vite'

const local = (path: string) => fileURLToPath(new URL(path, import.meta.url))

/** Turns the desktop page into the live demo's page. */
const webPage: Plugin = {
  name: 'sysvira-web-page',
  transformIndexHtml: {
    order: 'pre',
    handler: (html) => {
      const replace = (from: string | RegExp, to: string) => {
        const next = html.replace(from, to)
        if (next === html) throw new Error(`index.html has no ${from}`)
        html = next
      }
      replace('/src/main.ts', '/src/web/main.ts')
      // Only the demo may run WebAssembly, and it contacts no other host.
      replace(
        /content="default-src[^"]*"/,
        `content="default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'"`,
      )
      replace(
        '<title>Sysvira</title>',
        `<title>Sysvira live demo</title>
    <meta name="description" content="Try Sysvira in your browser with sample data. A read-only system monitor for Windows and Linux." />`,
      )
      return html
    },
  },
}

// `--mode web` builds the live demo, where the engine runs in the page.
export default defineConfig(({ mode }) => {
  const web = mode === 'web'
  return {
    base: web ? './' : '/',
    plugins: [vue(), tailwindcss(), web && webPage],
    resolve: {
      alias: [
        { find: '@', replacement: local('./src') },
        ...(web
          ? [
              {
                find: /^\.\.\/\.\.\/bindings\/.*\/service$/,
                replacement: local('./src/web/service.ts'),
              },
            ]
          : []),
      ],
    },
    // The app loads from disk, so one larger file is fine.
    build: {
      chunkSizeWarningLimit: 1000,
      outDir: web ? 'dist-web' : 'dist',
    },
    server: {
      host: '127.0.0.1',
      // Wails proxies this exact port. A silent fallback would leave its webview disconnected.
      port: Number(process.env.WAILS_VITE_PORT || 9245),
      strictPort: true,
      // Docker Desktop bind mounts do not always forward host file events.
      watch: { usePolling: process.env.WAILS_VITE_POLLING === '1' },
    },
  }
})
