// Measures scrolling in the process table with 5,000 rows.
// Usage: bun scroll.mjs URL
import { chromium } from 'playwright-core'

const count = 5000
const browser = await chromium.launch({
  executablePath: process.env.CHROMIUM ?? '/usr/bin/chromium',
  args: ['--no-sandbox'],
})
const page = await browser.newPage({ viewport: { width: 1240, height: 820 } })
await page.route('**/wails/runtime**', async (route) => {
  const response = await route.fetch()
  const text = await response.text()
  if (!text.startsWith('{"rows":[{"pid"'))
    return route.fulfill({ response, body: text })
  const body = JSON.parse(text)
  body.rows = Array.from({ length: count }, (_, i) => ({
    ...body.rows[i % body.rows.length],
    pid: i + 1,
    cpu: Math.random() * 10,
  }))
  await route.fulfill({ response, body: JSON.stringify(body) })
})
await page.goto(`${process.argv[2]}/#processes`)
await page
  .getByText(`${count} of ${count} processes`)
  .waitFor({ timeout: 15000 })
const result = await page.evaluate(async () => {
  const grid = document.querySelector('[role=grid]')
  const frames = []
  let last = performance.now()
  for (let i = 0; i < 400; i++) {
    grid.scrollTop += 180
    await new Promise(requestAnimationFrame)
    const now = performance.now()
    frames.push(now - last)
    last = now
  }
  frames.sort((a, b) => a - b)
  return {
    median: frames[200].toFixed(1),
    p95: frames[380].toFixed(1),
    worst: frames.at(-1).toFixed(1),
    rendered: grid.querySelectorAll('[role=row]').length,
    scrolled: Math.round(grid.scrollTop),
  }
})
await browser.close()
console.log(
  `${count} rows: median frame ${result.median} ms, 95% under ${result.p95} ms, worst ${result.worst} ms, ${result.rendered} rows in the page, scrolled ${result.scrolled}px`,
)
