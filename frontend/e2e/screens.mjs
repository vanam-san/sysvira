// Opens every screen in the real app with sample data. Saves screenshots and
// fails on accessibility problems, sideways overflow or browser errors.
// Usage: bun screens.mjs URL OUTPUT_FOLDER [light|dark] [wide|narrow]
import { start } from './common.mjs'

const [url, out, theme = 'light', part = ''] = process.argv.slice(2)
const { page, check, finish } = await start(url, out, theme)
const visit = async (key) => {
  await page.keyboard.press(`Alt+Digit${key}`)
  await page.waitForTimeout(900)
}
const settle = (text) =>
  page.getByText(text).first().waitFor({ timeout: 15000 })

await page.goto(url)
await page.locator('h1').waitFor({ timeout: 15000 })
if (part !== 'narrow') {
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
  await check('alerts')
  await page
    .getByRole('button', { name: /^Acknowledge \// })
    .first()
    .click()
  await check('alert-acknowledge')
  await page.keyboard.press('Escape')
  await page
    .getByRole('button', { name: /^Details/ })
    .first()
    .click()
  await check('alert-detail')
  await page.keyboard.press('Escape')
  await visit(6)
  await check('events')
  await visit(7)
  await check('startup')
  await page
    .locator('[data-slot=toggle-group-item]', { hasText: 'Services' })
    .click()
  await check('services')
  await visit(8)
  await check('settings')
  await page.keyboard.press('Control+k')
  await page.getByPlaceholder('Search screens').waitFor()
  await check('palette')
  await page.keyboard.press('Escape')
}
// Smallest window, and text at 200% (half the CSS pixels in the same window).
for (const [label, width, height] of part === 'wide'
  ? []
  : [
      ['small', 900, 600],
      ['zoom200', 620, 410],
    ]) {
  await page.setViewportSize({ width, height })
  for (const [key, name] of [
    'overview',
    'processes',
    'disk',
    'network',
    'alerts',
    'events',
    'startup',
    'settings',
  ].entries()) {
    await visit(key + 1)
    await check(`${label}-${name}`)
  }
}
await finish()
