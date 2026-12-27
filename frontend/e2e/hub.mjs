// Opens every screen of the hub with sample machines, on a computer and on a
// phone, and checks the main actions.
// Usage: bun hub.mjs URL OUTPUT_FOLDER [light|dark] [desk|phone]
import { start } from './common.mjs'

const [url, out, theme = 'light', part = 'desk'] = process.argv.slice(2)
const { page, problems, expected, check, finish } = await start(url, out, theme)
const open = async (path) => {
  await page.goto(`${url}/#/${path}`)
  await page.locator('h1').first().waitFor({ timeout: 15000 })
  await page.waitForTimeout(700)
}
const dialog = page.getByRole('dialog')

const later = async () => {
  const button = dialog.getByRole('button', { name: 'Decide later' })
  if (await button.isVisible()) await button.click()
}

if (part === 'desk') {
  await page.goto(url)
  await dialog.getByText('wants to connect').waitFor({ timeout: 15000 })
  await check('hub-request')
  await dialog.getByRole('button', { name: 'Decide later' }).click()
  await page.locator('h1').waitFor()
  await check('hub-machines')
  await page.getByText('Table', { exact: true }).click()
  await check('hub-machines-table')
  await page.getByText('Cards', { exact: true }).click()
  await page.getByRole('button', { name: 'Add an agent' }).click()
  await check('hub-key')
  await dialog.getByRole('button', { name: 'Create a key' }).click()
  await dialog.getByText('Copy the key now').waitFor()
  await check('hub-key-made')
  await dialog.getByRole('button', { name: 'Done' }).click()

  await page.locator('a[href*="machine/web01"]').click()
  await page.getByText('Apps right now').waitFor()
  await page.waitForTimeout(700)
  await check('hub-machine')
  await page
    .getByRole('region', { name: 'Apps right now' })
    .getByRole('button')
    .first()
    .click()
  await check('hub-app')
  await page.keyboard.press('Escape')
  for (const range of ['24 hours', '7 days', '30 days']) {
    await page.getByText(range, { exact: true }).click()
    await page.waitForTimeout(500)
    await check(`hub-machine-${range.replace(' ', '')}`)
  }
  for (const tab of [
    'processes',
    'network',
    'containers',
    'services',
    'events',
  ]) {
    await open(`machine/web01/${tab}`)
    await later()
    await page.waitForTimeout(1200)
    await check(`hub-${tab}`)
  }
  await open('machine/office')
  await later()
  await check('hub-machine-totals')
  // The hub refuses lists that this machine doesn't share.
  expected.push('status of 403')
  await open('machine/office/processes')
  await later()
  await page.waitForTimeout(800)
  await check('hub-notshared')
  await open('machine/kiosk')
  await later()
  await check('hub-offline')

  await open('alerts')
  await later()
  await check('hub-alerts')
  await page
    .getByRole('button', { name: /^Details/ })
    .first()
    .click()
  await page.waitForTimeout(500)
  await check('hub-alert')
  await page.keyboard.press('Escape')
  await open('rules')
  await later()
  await check('hub-rules')
  await open('rules/db01')
  await later()
  await check('hub-rules-machine')
  await open('events')
  await later()
  await check('hub-events')
  await open('settings')
  await later()
  await check('hub-settings')
  await page.getByRole('button', { name: 'Add a person' }).click()
  await check('hub-person')
  await page.keyboard.press('Escape')
  await open('agents')
  await later()
  await check('hub-agents')
  await page
    .getByRole('button', { name: /^Remove access/ })
    .first()
    .click()
  await check('hub-remove')
  await page.keyboard.press('Escape')
  await finish()
}

// A phone, with the same screens.
await page.setViewportSize({ width: 390, height: 844 })
for (const path of [
  'machines',
  'machine/web01',
  'machine/web01/processes',
  'machine/web01/services',
  'alerts',
  'rules',
  'events',
  'agents',
  'settings',
]) {
  await open(path)
  await later()
  await page.waitForTimeout(400)
  await check(`hub-phone-${path.replaceAll('/', '-')}`)
}

// Accepting from the list removes the request everywhere.
await page.setViewportSize({ width: 1240, height: 820 })
await open('agents')
await later()
await page.getByRole('button', { name: 'Accept lab-03' }).click()
await page.getByText('Nobody is waiting.').waitFor()

// The sample hub signs everyone in, so its answer is changed for this screen.
await page.route('**/api/session', (route) =>
  route.fulfill({
    json: { signedIn: false, demo: false, address: 'hub.example.lan:8443' },
  }),
)
await page.goto('about:blank')
await page.goto(url)
await page.getByText('Sign in to your hub').waitFor()
await check('hub-signin')
if (!problems.length) console.log('Hub actions work.')
await finish()
