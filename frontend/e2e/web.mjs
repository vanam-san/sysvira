// Checks what only the web demo does, with its security policy switched on:
// the engine starts, scans, compares and downloads, and phones get the tour.
// Usage: bun web.mjs URL OUTPUT_FOLDER
import { mkdirSync, readFileSync } from 'node:fs'
import { chromium } from 'playwright-core'

const [url, out] = process.argv.slice(2)
mkdirSync(out, { recursive: true })
const browser = await chromium.launch({
  executablePath: process.env.CHROMIUM ?? '/usr/bin/chromium',
  args: ['--no-sandbox'],
})
const problems = []
const expect = (ok, text) => {
  console.log(`${ok ? 'ok  ' : 'FAIL'} ${text}`)
  if (!ok) problems.push(text)
}
async function open(width, height) {
  const page = await browser.newPage({ viewport: { width, height } })
  page.setDefaultTimeout(15000)
  const requests = []
  page.on('request', (r) => requests.push(r.url()))
  page.on('console', (m) => {
    if (m.type() === 'error') expect(false, `console: ${m.text()}`)
  })
  page.on('pageerror', (e) => expect(false, `page error: ${e.message}`))
  await page.goto(url)
  await page.locator('h1').waitFor()
  return { page, requests }
}

const { page, requests } = await open(1240, 820)
await page.getByText('Sample data').first().waitFor()
await page.waitForFunction(() =>
  /\d+%/.test(
    document.querySelector('[data-slot=sidebar-footer]')?.textContent ?? '',
  ),
)
expect(true, 'the engine starts and readings appear')
expect(
  (await page.getByRole('button', { name: 'Compact window' }).count()) === 0,
  'the compact window button is hidden',
)
expect(
  /releases/.test(
    (await page.getByRole('link', { name: 'Download' }).getAttribute('href')) ??
      '',
  ),
  'the header links to the downloads',
)

// The longest gap between drawn frames shows whether the page froze.
const longestGap = () =>
  page.evaluate(() => {
    window.gap = 0
    let last = performance.now()
    const frame = (now) => {
      window.gap = Math.max(window.gap, now - last)
      last = now
      requestAnimationFrame(frame)
    }
    requestAnimationFrame(frame)
  })
await page.keyboard.press('Alt+Digit3')
await longestGap()
await page.getByRole('button', { name: 'Home folder' }).click()
await page.getByRole('tab', { name: 'Browse' }).waitFor()
await page.getByText('Videos').first().waitFor()
expect(true, 'the home folder scan finishes')
await page.getByRole('tab', { name: 'Duplicates' }).click()
await page.getByRole('button', { name: 'Find duplicates' }).click()
await page.getByText('is used by extra copies').first().waitFor()
expect(true, 'duplicates are found')
const gap = Math.round(await page.evaluate(() => window.gap))
expect(gap < 500, `the page stays responsive (longest gap ${gap} ms)`)
await page.getByRole('tab', { name: 'History' }).click()
for (const [label, option] of [
  ['Earlier scan', 1],
  ['Later scan', 0],
]) {
  await page.getByRole('combobox', { name: label }).click()
  await page.getByRole('option').nth(option).click()
}
await page.getByRole('button', { name: 'Compare', exact: true }).click()
await page
  .getByRole('list', { name: 'Changes' })
  .getByText('Downloads')
  .waitFor()
expect(true, 'the scan compares with last week')
await page.screenshot({ path: `${out}/history.png` })

await page.keyboard.press('Alt+Digit5')
const waiting = page.waitForEvent('download')
await page
  .getByRole('button', { name: /export|save/i })
  .first()
  .click()
const saved = await waiting
expect(
  JSON.parse(readFileSync(await saved.path(), 'utf8')).length > 5,
  `events download as ${saved.suggestedFilename()}`,
)
expect(
  requests.every((r) => r.startsWith(url) || /^(data|blob):/.test(r)),
  'nothing is requested from another host',
)

const phone = await open(390, 844)
await phone.page.waitForTimeout(1000)
expect(
  !phone.requests.some((r) => r.endsWith('.wasm')),
  'phones do not download the engine',
)
const wide = await phone.page.evaluate(
  () => document.documentElement.scrollWidth > innerWidth,
)
expect(!wide, 'the phone page fits its screen')
await phone.page.screenshot({ path: `${out}/phone.png` })
await browser.close()
process.exit(problems.length ? 1 : 0)
