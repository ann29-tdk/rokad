import { closed, expect, headline, open, sheet, test } from '../lab.js'

const cheap = new Set(['transform', 'opacity', 'background-color', 'display', 'overlay', 'none'])

test('every animation only moves, fades or tints', async ({ page }) => {
  await page.goto('/#join')
  await expect(page.locator('h1')).toBeVisible()
  const used = await page.evaluate(() => {
    const out = []
    const walk = rules => {
      for (const rule of rules) {
        if (rule instanceof CSSKeyframesRule) for (const frame of rule.cssRules) for (const name of frame.style) out.push([name, `@keyframes ${rule.name}`])
        else if (rule.style?.transitionProperty) for (const name of rule.style.transitionProperty.split(',')) out.push([name.trim(), rule.selectorText])
        if (rule.cssRules && !(rule instanceof CSSKeyframesRule)) walk(rule.cssRules)
      }
    }
    for (const s of document.styleSheets) walk(s.cssRules)
    return out
  })
  expect(used.length).toBeGreaterThan(30)
  expect(used.filter(([name]) => !cheap.has(name) && !name.startsWith('--'))).toEqual([])
})

test('nothing jumps while the app is used', async ({ page }) => {
  await page.addInitScript(() => {
    window.shifts = []
    new PerformanceObserver(list => {
      for (const e of list.getEntries()) if (!e.hadRecentInput) window.shifts.push({ value: e.value, what: e.sources.map(s => s.node?.className || s.node?.nodeName) })
    }).observe({ type: 'layout-shift', buffered: true })
  })
  await page.goto('/')
  await expect(page.locator('h1')).toBeVisible()
  await page.waitForTimeout(600)
  await page.getByRole('button', { name: 'Look inside with sample figures' }).click()
  await expect(page.locator('.pile .note').first()).toBeVisible()
  await page.waitForTimeout(2200)
  await page.getByRole('button', { name: 'By day' }).click()
  await page.waitForTimeout(900)
  for (const place of ['passbook', 'plan', 'savings', 'year', 'month']) {
    await open(page, place)
    await page.waitForTimeout(500)
  }
  const shifts = await page.evaluate(() => window.shifts)
  const total = shifts.reduce((sum, s) => sum + s.value, 0)
  expect(total, JSON.stringify(shifts)).toBeLessThan(0.02)
})

test('the notes move to their new places and back', async ({ page, sample }) => {
  await open(page, 'month')
  const places = () => page.locator('.pile .note').evaluateAll(all => all.map(n => n.getAttribute('style').match(/--col:\s*(\d+).*--row:\s*(\d+)/).slice(1).join()))
  const before = await places()
  await page.getByRole('button', { name: 'By day' }).click()
  await expect.poll(places).not.toEqual(before)
  const after = await places()
  expect(new Set(after).size).toBe(after.length)
  await page.getByRole('button', { name: 'By category' }).click()
  await expect.poll(places).toEqual(before)
})

test('fast hands do not break anything', async ({ page, sample }) => {
  await open(page, 'month')
  for (let i = 0; i < 12; i += 1) await page.locator('.steps a').nth(i % 3 === 2 ? 1 : 0).click({ noWaitAfter: true })
  for (const place of ['Passbook', 'Plan', 'Savings', 'Year', 'This month', 'Passbook', 'Year', 'Plan']) await page.getByRole('link', { name: place, exact: true }).first().click({ noWaitAfter: true })
  await expect(page).toHaveTitle('Plan, Rokad')
  await expect(headline(page)).toContainText('reaches you each month')
  for (let i = 0; i < 4; i += 1) {
    await page.getByRole('button', { name: 'Add a bill' }).click()
    await sheet(page)
    await page.keyboard.press('Escape')
  }
  await closed(page)
  await page.getByRole('button', { name: 'Add a bill' }).click()
  await expect((await sheet(page)).getByRole('heading', { name: 'A bill that repeats' })).toBeVisible()
})
