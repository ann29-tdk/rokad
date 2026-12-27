import { expect, open, salary, sheet, test, today, turnOnApp } from '../lab.js'

const pages = ['month', 'passbook', 'plan', 'savings', 'year', 'account']
const widths = [320, 360, 390, 412, 540, 768, 820, 1024, 1280, 1440, 1920, 2560]

const look = page =>
  page.evaluate(() => {
    const wide = document.documentElement.clientWidth
    const seen = el => {
      const r = el.getBoundingClientRect()
      const s = getComputedStyle(el)
      return r.width > 0 && r.height > 0 && s.visibility !== 'hidden' && s.display !== 'none' && !el.closest('.hush,.skip,.toast,[aria-hidden=true]') && s.clipPath !== 'inset(50%)' && getComputedStyle(el.closest('thead,div') || el).clipPath !== 'inset(50%)'
    }
    const name = el => `${el.tagName.toLowerCase()}.${el.className} "${(el.textContent || '').trim().slice(0, 40)}"`
    const all = [...document.querySelectorAll('main *, header *, nav *')].filter(seen)
    return {
      sideways: document.documentElement.scrollWidth - wide,
      outside: all.filter(el => !el.closest('.fit > table')).filter(el => el.getBoundingClientRect().right > wide + 1 || el.getBoundingClientRect().left < -1).map(name),
      cut: all.filter(el => el.children.length === 0 && el.scrollWidth > el.clientWidth + 1 && getComputedStyle(el).overflowX === 'hidden').map(name),
      small: [...document.querySelectorAll('a,button,input,select,label.check,label.link')]
        .filter(seen)
        .filter(el => !el.closest('.stack,.tray,.road,.book tr') && !el.matches('label.check input'))
        .map(el => ({ el, r: el.getBoundingClientRect() }))
        .filter(({ r }) => r.height < 40 || r.width < 24)
        .map(({ el, r }) => `${name(el)} ${Math.round(r.width)}x${Math.round(r.height)}`),
    }
  })

test('every page fits every width', async ({ page, sample }) => {
  test.setTimeout(180_000)
  for (const width of widths) {
    await page.setViewportSize({ width, height: 900 })
    for (const place of pages) {
      await open(page, place)
      const found = await look(page)
      const where = `${place} at ${width}`
      expect.soft(found.sideways, `${where} scrolls sideways`).toBeLessThanOrEqual(0)
      expect.soft(found.outside, `${where} has something past the edge`).toEqual([])
      expect.soft(found.cut, `${where} cuts text off`).toEqual([])
      if (width < 760) expect.soft(found.small, `${where} has targets that are hard to press`).toEqual([])
    }
  }
})

test('the first page fits every width', async ({ page }) => {
  for (const place of ['join', 'signin', 'forgot']) {
    for (const width of widths) {
      await page.setViewportSize({ width, height: 700 })
      await page.goto(`/#${place}`)
      await expect(page.locator('h1')).toBeVisible()
      const found = await look(page)
      expect.soft(found.sideways, `${place} at ${width}`).toBeLessThanOrEqual(0)
      expect.soft(found.outside, `${place} at ${width}`).toEqual([])
    }
  }
})

test('every step of signing in fits every width', async ({ page, person }) => {
  test.setTimeout(150_000)
  const check = async step => {
    for (const width of widths) {
      await page.setViewportSize({ width, height: 700 })
      const found = await look(page)
      expect.soft(found.sideways, `${step} at ${width}`).toBeLessThanOrEqual(0)
      expect.soft(found.outside, `${step} at ${width}`).toEqual([])
      expect.soft(found.cut, `${step} at ${width}`).toEqual([])
      if (width < 760) expect.soft(found.small, `${step} at ${width} has targets that are hard to press`).toEqual([])
    }
    await page.setViewportSize({ width: 1366, height: 800 })
  }
  await turnOnApp(page, person.password)
  await open(page, 'account')
  await expect(page.getByRole('button', { name: 'Make new ones' })).toBeVisible()
  await check('the account')
  const { code } = await (await page.request.post('/api/scan')).json()
  await page.goto(`/#scan-${code}`)
  await expect(page.locator('.tokens')).toBeVisible()
  await check('letting a device in')
  await page.request.post('/api/sign-out')
  await page.goto('/#signin')
  await page.reload()
  await page.getByRole('button', { name: 'Scan with your phone' }).click()
  await expect(page.locator('.qr')).toBeVisible()
  await check('the code for a phone')
  await page.getByRole('button', { name: 'Use my password instead' }).click()
  await page.getByLabel('Email', { exact: true }).fill(person.email)
  await page.getByLabel('Password', { exact: true }).fill(person.password)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page.getByLabel('6-digit code')).toBeVisible()
  await check('the second step')
})

test('every form fits a small phone and a desktop', async ({ page, sample }) => {
  test.setTimeout(150_000)
  for (const [width, height] of [[320, 568], [390, 844], [1366, 768]]) {
    await page.setViewportSize({ width, height })
    const forms = [
      ['plan', page.getByRole('button', { name: 'Change the slip' })],
      ['plan', page.locator('.bill-box .row').first()],
      ['plan', page.locator('.limit-box .row').first()],
      ['savings', page.getByRole('button', { name: 'Add a goal' })],
      ['savings', page.getByRole('button', { name: 'Add money' }).first()],
      ['passbook', page.locator('.book .plainly').first()],
      ['passbook', page.getByRole('button', { name: 'Bring in a statement' }).first()],
    ]
    for (const [place, opener] of forms) {
      await open(page, place)
      await opener.click()
      const frame = await sheet(page)
      const box = await frame.evaluate(d => {
        const r = d.getBoundingClientRect()
        const leaf = d.querySelector('.leaf')
        const past = [...d.querySelectorAll('*')].filter(e => !e.closest('.hush') && e.getBoundingClientRect().right > r.right + 1).map(e => e.className)
        return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, wide: leaf.scrollWidth - leaf.clientWidth, past }
      })
      const where = `${await frame.locator('h2').textContent()} at ${width}`
      expect.soft(box.wide, `${where} scrolls sideways`).toBeLessThanOrEqual(0)
      expect.soft(box.past, `${where} has something past the edge`).toEqual([])
      expect.soft(box.left, where).toBeGreaterThanOrEqual(-1)
      expect.soft(box.right, where).toBeLessThanOrEqual(width + 1)
      expect.soft(box.bottom, where).toBeLessThanOrEqual(height + 1)
      if (await frame.locator('.foot').count()) {
        const last = frame.locator('.foot .btn')
        await last.scrollIntoViewIfNeeded()
        await expect.soft(last, where).toBeInViewport({ ratio: 0.9 })
      }
      await page.keyboard.press('Escape')
      await expect(page.locator('dialog.sheet[open]')).toHaveCount(0)
    }
  }
})

test('the forms for the locks fit a small phone and a desktop', async ({ page, person }) => {
  for (const [width, height] of [[320, 568], [390, 844], [1366, 768]]) {
    await page.setViewportSize({ width, height })
    await open(page, 'account')
    for (const press of ['Change it', 'Set up', 'Add one']) {
      await page.getByRole('button', { name: press }).click()
      const frame = await sheet(page)
      if (press === 'Set up') {
        await frame.getByLabel('Your password').fill(person.password)
        await frame.getByRole('button', { name: 'Show the QR code' }).click()
        await expect(frame.locator('.qr')).toBeVisible()
      }
      const box = await frame.evaluate(d => {
        const r = d.getBoundingClientRect()
        const leaf = d.querySelector('.leaf')
        const past = [...d.querySelectorAll('*')].filter(e => !e.closest('.hush') && e.getBoundingClientRect().right > r.right + 1).map(e => e.className)
        return { wide: leaf.scrollWidth - leaf.clientWidth, past, bottom: r.bottom }
      })
      expect.soft(box.wide, `${press} at ${width}`).toBeLessThanOrEqual(0)
      expect.soft(box.past, `${press} at ${width}`).toEqual([])
      expect.soft(box.bottom, `${press} at ${width}`).toBeLessThanOrEqual(height + 1)
      await page.keyboard.press('Escape')
      await expect(page.locator('dialog.sheet[open]')).toHaveCount(0)
    }
  }
})

test('very long names and very large sums still fit', async ({ page, person }) => {
  expect(person.name).toBeTruthy()
  await salary(page, { gross: 999_999_999_00, pf: 0, tax: 0, tax_feb: 0, employer_pf: 0 })
  const day = await today(page)
  const long = 'Venkatanarasimharajuvaripeta-railway-station-canteen-breakfast-with-the-whole-department'
  await page.request.patch('/api/me', { data: { name: 'Venkatanarasimharajuvaripeta Subrahmanyeswaran' } })
  const { categories } = await (await page.request.get('/api/categories')).json()
  await page.request.patch(`/api/categories/${categories[0].id}`, { data: { name: 'Everything-to-do-with-the-old-house-in-the-village', limit: 888_888_888_00 } })
  await page.request.post('/api/entries', { data: { kind: 'spend', amount: 777_777_777_77, note: long, category_id: categories[0].id, date: day, paid_by: 'upi' } })
  await page.request.post('/api/bills', { data: { name: long.slice(0, 60), amount: 111_111_111_11, day: 28, paid_by: 'bank', auto: false, from: day.slice(0, 7) } })
  await page.request.post('/api/goals', { data: { name: long.slice(0, 60), target: 999_999_999_00, opening: 555_555_555_55 } })
  for (const width of [320, 390, 768, 1024, 1366]) {
    await page.setViewportSize({ width, height: 900 })
    for (const place of pages) {
      await open(page, place)
      const found = await look(page)
      expect.soft(found.sideways, `${place} at ${width}`).toBeLessThanOrEqual(0)
      expect.soft(found.outside, `${place} at ${width}`).toEqual([])
    }
  }
})
