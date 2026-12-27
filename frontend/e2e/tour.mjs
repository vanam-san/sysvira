// Records a short tour of the running app with sample data for the README.
// Saves numbered frames that ImageMagick joins into one animation.
// Usage: bun tour.mjs URL OUTPUT_FOLDER
import { mkdirSync, rmSync } from 'node:fs'
import { chromium } from 'playwright-core'

const [url, out] = process.argv.slice(2)
rmSync(out, { recursive: true, force: true })
mkdirSync(out, { recursive: true })
const browser = await chromium.launch({
  executablePath: process.env.CHROMIUM ?? '/usr/bin/chromium',
  args: ['--no-sandbox'],
})
const page = await browser.newPage({
  viewport: { width: 1240, height: 820 },
  colorScheme: 'dark',
  reducedMotion: 'reduce',
})
page.setDefaultTimeout(20000)
let count = 0
// One frame a second matches how often the app refreshes.
async function record(seconds) {
  for (let i = 0; i < seconds; i++) {
    const name = String(count++).padStart(3, '0')
    await page.screenshot({ path: `${out}/${name}.png` })
    await page.waitForTimeout(1000)
  }
}
const visit = async (key) => {
  await page.keyboard.press(`Alt+Digit${key}`)
  await page.waitForTimeout(1200)
}

await page.goto(url)
await page.locator('h1').waitFor()
await page.waitForTimeout(3000)
await record(6)
await visit(2)
await record(4)
await page.getByRole('row').nth(2).click()
await page.getByRole('tab', { name: 'Threads' }).waitFor()
await page.waitForTimeout(800)
await record(3)
await page.keyboard.press('Escape')
await visit(3)
await page.getByRole('button', { name: 'Home folder' }).click()
await page.getByRole('tab', { name: 'Browse' }).waitFor()
await page.waitForTimeout(800)
await record(3)
await visit(4)
await record(4)
await visit(5)
await record(3)
await visit(6)
await record(3)
await browser.close()
console.log(`${count} frames`)
