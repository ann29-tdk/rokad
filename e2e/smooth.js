import { chromium } from '@playwright/test'

const base = process.argv[2] || 'http://localhost:8080'
const slow = Number(process.env.SLOW || 4)
const browser = await chromium.launch(process.env.CHROME ? { executablePath: process.env.CHROME, args: ['--no-sandbox'] } : { channel: 'chrome' })
const page = await browser.newPage({ viewport: { width: 412, height: 915 }, deviceScaleFactor: 1, reducedMotion: 'no-preference' })
const cdp = await page.context().newCDPSession(page)
await cdp.send('Emulation.setCPUThrottlingRate', { rate: slow })

await page.addInitScript(() => {
  window.watch = () => {
    const seen = { frames: [], long: [], shift: 0 }
    let last = performance.now()
    let on = true
    const step = now => {
      seen.frames.push(now - last)
      last = now
      if (on) requestAnimationFrame(step)
    }
    requestAnimationFrame(now => {
      last = now
      requestAnimationFrame(step)
    })
    const long = new PerformanceObserver(l => l.getEntries().forEach(e => seen.long.push(Math.round(e.duration))))
    long.observe({ type: 'longtask' })
    const shift = new PerformanceObserver(l => l.getEntries().forEach(e => (seen.shift += e.hadRecentInput ? 0 : e.value)))
    shift.observe({ type: 'layout-shift' })
    window.unwatch = () => {
      on = false
      long.disconnect()
      shift.disconnect()
      return seen
    }
  }
})

const rows = []
async function scene(name, act, wait) {
  await page.evaluate(() => window.watch())
  await act()
  await page.waitForTimeout(wait)
  const { frames, long, shift } = await page.evaluate(() => window.unwatch())
  const sorted = [...frames].sort((a, b) => a - b)
  const late = frames.filter(f => f > 25).length
  rows.push({ scene: name, frames: frames.length, 'typical ms': +sorted[Math.floor(sorted.length / 2)].toFixed(1), 'slowest 5% ms': +sorted[Math.floor(sorted.length * 0.95)].toFixed(1), 'late frames': late, 'long tasks ms': long.join(' ') || 'none', shift: +shift.toFixed(4) })
}

const title = text => page.waitForFunction(t => document.title.startsWith(t), text)
await page.goto(base)
await page.waitForSelector('h1')
await page.waitForTimeout(800)
await scene('cover, bus driving', async () => {}, 2500)
await scene('cover opens, notes dealt', () => page.click('text=Look inside with sample figures'), 3200)
await scene('notes sorted by day', () => page.click('text=By day'), 1000)
await scene('notes sorted by category', () => page.click('text=By category'), 1000)
await scene('one month back', () => page.locator('.steps a').first().click(), 1800)
await scene('to the passbook', async () => { await page.click('.dock a:nth-of-type(2)'); await title('Passbook') }, 600)
await scene('passbook scrolls', async () => { for (let i = 0; i < 20; i += 1) await page.mouse.wheel(0, 120) }, 500)
await scene('to savings', async () => { await page.click('.dock a:nth-of-type(3)'); await title('Savings') }, 600)
await scene('entry form opens', () => page.click('[aria-label="Add an entry"]'), 700)
await scene('entry form closes', () => page.keyboard.press('Escape'), 600)
console.log(`Chrome, 412 x 915, processor slowed ${slow} times`)
console.table(rows)
await browser.close()
