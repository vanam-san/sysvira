// Opens the hub inside the desktop app: connecting, signing in, every problem
// and the hub's screens. The sample app knows a few special addresses.
// Usage: bun app.mjs URL OUTPUT_FOLDER [light|dark]
import { start } from './common.mjs'

const [url, out, theme = 'light'] = process.argv.slice(2)
const { page, problems, check, finish } = await start(url, out, theme)
const dialog = page.getByRole('dialog')
const button = (name) => page.getByRole('button', { name, exact: true })
const heading = (text) =>
  page.getByRole('heading', { name: text }).waitFor({ timeout: 15000 })
const side = (name) =>
  page
    .getByRole('group', { name: 'Show' })
    .getByRole('button', { name })
    .click()
const menu = (name) =>
  page
    .getByRole('navigation', { name: 'Main' })
    .getByRole('button', { name })
    .click()
const connect = async (address) => {
  await heading('Connect to a hub')
  await page.getByLabel('Address').fill(address)
  await button('Continue').click()
  await heading('Is this your hub?')
}
const trust = async (name) => {
  await connect(`${name}.example.lan`)
  await button('They match').click()
}

await page.goto(url)
await page.locator('h1').waitFor({ timeout: 15000 })
await side('Hub')
await heading('Connect to a hub')
await check('app-connect')
await page.setViewportSize({ width: 620, height: 410 })
await check('app-connect-zoom', { shot: false })
await page.setViewportSize({ width: 1240, height: 820 })

await connect('new.example.lan')
await check('app-compare')
await button('Cancel').click()
await trust('changed')
await heading('This isn’t the hub you trusted')
await page.getByText('Fingerprint now').waitFor()
await check('app-changed')
await button('Forget this hub').click()
await trust('offline')
await heading('The hub isn’t answering')
await check('app-silent')
await button('Forget this hub').click()
await trust('next')
await heading('This hub and this app don’t fit together')
await check('app-version')
await button('Forget this hub').click()

const forget = async () => {
  await menu('Settings')
  await button('Forget this hub').click()
  await dialog.getByRole('button', { name: 'Forget' }).click()
}
const later = () => dialog.getByRole('button', { name: 'Decide later' }).click()
await trust('newer')
await later()
await page.getByText('This hub runs Sysvira 2.9.0').waitFor()
await check('app-newer')
await forget()
await trust('fading')
await later()
await page.getByText('The hub isn’t answering').waitFor({ timeout: 15000 })
await check('app-fading')
await forget()
await trust('signin')
await heading('Sign in to your hub')
await check('app-signin')
await page.getByLabel('Name').fill('admin')
await page.getByLabel('Password').fill('a sample password')
await button('Sign in').click()
await later()
await forget()

await button('Connect').click()
await dialog.getByText('wants to connect').waitFor({ timeout: 15000 })
await check('app-request')
await later()
await check('app-machines')
await page.locator('a[href*="machine/web01"]').click()
await page.getByText('Apps right now').waitFor()
await page.waitForTimeout(700)
await check('app-machine')
for (const name of ['Alerts', 'Events', 'Agents', 'Settings']) {
  await menu(name)
  await heading(name)
  await page.waitForTimeout(500)
  await check(`app-${name.toLowerCase()}`)
}
for (const [label, width, height] of [
  ['small', 900, 600],
  ['zoom200', 620, 410],
]) {
  await page.setViewportSize({ width, height })
  for (const [key, name] of [
    'machines',
    'alerts',
    'events',
    'agents',
    'settings',
  ].entries()) {
    await page.keyboard.press(`Alt+Digit${key + 1}`)
    await page.waitForTimeout(500)
    await check(`app-${label}-${name}`)
  }
}
await page.setViewportSize({ width: 1240, height: 820 })
await page.keyboard.press('Control+b')
await check('app-collapsed')
await page.keyboard.press('Control+b')

// The app comes back where it was, and shows what waits on the hub.
await page.goto('about:blank')
await page.goto(url)
await later()
await heading('Settings')
await side('This PC')
await heading('Overview')
await page.waitForTimeout(2500)
await check('app-this-pc')
if (
  !(await page.getByRole('button', { name: /Hub.*need attention/ }).isVisible())
)
  problems.push('app-this-pc: the switch doesn’t show what waits on the hub')
await finish()
