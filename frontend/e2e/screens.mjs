// Opens every screen in the real app with sample data. Saves screenshots and
// fails on accessibility problems, sideways overflow or browser errors.
// Usage: bun screens.mjs URL OUTPUT_FOLDER [light|dark]
import { mkdirSync } from 'node:fs'
import { createRequire } from 'node:module'
import { chromium } from 'playwright-core'

const [url, out, theme = 'light'] = process.argv.slice(2)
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
})
page.setDefaultTimeout(6000)
const problems = []
let screen = ''
page.on(
  'console',
  (m) =>
    m.type() === 'error' && problems.push(`${screen}: console: ${m.text()}`),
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
const visit = async (key) => {
  await page.keyboard.press(`Alt+Digit${key}`)
  await page.waitForTimeout(900)
}
const settle = (text) =>
  page.getByText(text).first().waitFor({ timeout: 15000 })

await page.goto(url)
await page.locator('h1').waitFor({ timeout: 15000 })
await page.waitForTimeout(2500)
await check('overview')
await visit(2)
await check('processes')
await page.getByRole('row').nth(2).click()
await page.getByRole('tab', { name: 'Threads' }).waitFor()
await check('process-detail')
await page.keyboard.press('Escape')
await page.getByRole('button', { name: 'Tree' }).click()
await check('process-tree')
await page.getByRole('button', { name: 'Tree' }).click()
await visit(3)
await check('disk-start')
await page.getByRole('button', { name: 'Home folder' }).click()
await page.getByRole('tab', { name: 'Browse' }).waitFor({ timeout: 20000 })
await check('disk')
for (const tab of [
  'Largest',
  'File types',
  'Duplicates',
  'Leftovers',
  'History',
]) {
  await page.getByRole('tab', { name: tab }).click()
  if (tab === 'Duplicates') {
    await page.getByRole('button', { name: 'Find duplicates' }).click()
    await settle('is used by extra copies')
  }
  await check(`disk-${tab.toLowerCase().replace(' ', '-')}`)
}
await visit(4)
await page.waitForTimeout(1500)
await check('network')
await visit(5)
await check('events')
await visit(6)
await check('startup')
await page
  .locator('[data-slot=toggle-group-item]', { hasText: 'Services' })
  .click()
await check('services')
await visit(7)
await check('settings')
await page.keyboard.press('Control+k')
await page.getByPlaceholder('Search screens').waitFor()
await check('palette')
await page.keyboard.press('Escape')

// Smallest window, and text at 200% (half the CSS pixels in the same window).
for (const [label, width, height] of [
  ['small', 900, 600],
  ['zoom200', 620, 410],
]) {
  await page.setViewportSize({ width, height })
  for (const [key, name] of [
    'overview',
    'processes',
    'disk',
    'network',
    'events',
    'startup',
    'settings',
  ].entries()) {
    await visit(key + 1)
    await check(`${label}-${name}`)
  }
}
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
