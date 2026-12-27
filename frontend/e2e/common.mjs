// Shared by the browser checks: opens a page, checks each screen and reports
// one line for every distinct problem.
import { mkdirSync } from 'node:fs'
import { createRequire } from 'node:module'
import { chromium } from 'playwright-core'

export async function start(url, out, theme) {
  const axe = createRequire(import.meta.url).resolve('axe-core/axe.min.js')
  mkdirSync(out, { recursive: true })
  const browser = await chromium.launch({
    executablePath: process.env.CHROMIUM ?? '/usr/bin/chromium',
    args: ['--no-sandbox'],
  })
  const page = await browser.newPage({
    viewport: { width: 1240, height: 820 },
    deviceScaleFactor: 1.5,
    colorScheme: theme,
    reducedMotion: 'reduce',
    bypassCSP: true,
    ignoreHTTPSErrors: true,
  })
  page.setDefaultTimeout(6000)
  const problems = []
  const expected = []
  let screen = ''
  page.on(
    'console',
    (m) =>
      m.type() === 'error' &&
      !expected.some((text) => m.text().includes(text)) &&
      problems.push(`${screen}: console: ${m.text()}`),
  )
  // Sysvira is local. No screen may contact another host.
  page.on('request', (r) => {
    if (
      !r.url().startsWith(url) &&
      !r.url().startsWith('data:') &&
      !r.url().startsWith('blob:') &&
      !r.url().startsWith(url.replace('http', 'ws'))
    )
      problems.push(`${screen}: request to ${r.url()}`)
  })
  page.on('pageerror', (e) => problems.push(`${screen}: ${e.message}`))

  async function check(name, { shot = true } = {}) {
    screen = name
    await page.waitForTimeout(400)
    if (shot) await page.screenshot({ path: `${out}/${name}-${theme}.png` })
    await page.addScriptTag({ path: axe })
    const result = await page.evaluate(() =>
      window.axe.run(document, { resultTypes: ['violations'] }),
    )
    for (const v of result.violations)
      problems.push(
        `${name}: ${v.impact} ${v.id}: ${v.nodes[0].target.join(' ').replace(/-v-\d+/, '')} [${(v.nodes[0].any[0]?.message ?? '').slice(0, 160)}]`,
      )
    const wide = await page.evaluate(() => {
      const content =
        document.querySelector('#content') ?? document.documentElement
      return content.scrollWidth - content.clientWidth
    })
    if (wide > 1) problems.push(`${name}: content is ${wide}px too wide`)
  }
  async function finish() {
    await browser.close()
    // One line per distinct problem, with the screens that have it.
    const grouped = new Map()
    for (const text of problems) {
      const [where, ...rest] = text.split(': ')
      grouped.set(rest.join(': '), [
        ...new Set([...(grouped.get(rest.join(': ')) ?? []), where]),
      ])
    }
    for (const [text, where] of grouped)
      console.log(`${text}\n    on ${where.join(', ')}`)
    if (!problems.length) console.log('No problems found.')
    process.exit(problems.length ? 1 : 0)
  }
  // A step that fails still shows what was found before it.
  process.on('uncaughtException', async (error) => {
    problems.push(`${screen}: ${error.message}`)
    await page.screenshot({ path: `${out}/failed-${theme}.png` })
    await finish()
  })
  return { page, problems, expected, check, finish }
}
