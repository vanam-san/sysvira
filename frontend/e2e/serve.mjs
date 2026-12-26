// Serves the web demo below a folder, as GitHub Pages does.
// Usage: bun serve.mjs FOLDER PORT
import { join, normalize } from 'node:path'

const [folder, port] = process.argv.slice(2)
const base = '/sysvira/'
Bun.serve({
  hostname: '127.0.0.1',
  port: Number(port),
  async fetch(request) {
    const { pathname } = new URL(request.url)
    if (!pathname.startsWith(base))
      return new Response('Not found', { status: 404 })
    const name = normalize(pathname.slice(base.length) || 'index.html')
    const file = Bun.file(join(folder, name))
    return (await file.exists())
      ? new Response(file)
      : new Response('Not found', { status: 404 })
  },
})
