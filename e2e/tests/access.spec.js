import AxeBuilder from '@axe-core/playwright'
import { appCode, closed, expect, headline, open, sheet, test, turnOnApp } from '../lab.js'

const rules = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice']

async function audit(page, where) {
  await page.evaluate(() => Promise.all(document.getAnimations().filter(a => a.effect.getComputedTiming().iterations !== Infinity).map(a => a.finished.catch(() => {}))))
  const { violations } = await new AxeBuilder({ page }).withTags(rules).analyze()
  const told = violations.map(v => `${v.id}: ${v.help}\n${v.nodes.slice(0, 4).map(n => `   ${n.target.join(' ')} ${n.failureSummary.split('\n').slice(1, 2).join('').trim()}`).join('\n')}`)
  expect.soft(told, where).toEqual([])
}

for (const scheme of ['light', 'dark']) {
  test.describe(scheme, () => {
    test.use({ colorScheme: scheme })

    test(`every page passes the accessibility audit in ${scheme}`, async ({ page, sample }) => {
      test.setTimeout(90_000)
      for (const place of ['month', 'passbook', 'plan', 'savings', 'year', 'account']) {
        await open(page, place)
        await audit(page, `${place} in ${scheme}`)
      }
    })

    test(`the first page and the forms pass in ${scheme}`, async ({ page }) => {
      test.setTimeout(90_000)
      for (const place of ['join', 'signin', 'forgot']) {
        await page.goto(`/#${place}`)
        await expect(page.locator('h1')).toBeVisible()
        await audit(page, `${place} in ${scheme}`)
      }
      await page.request.post('/api/sample')
      await page.goto('/')
      await page.reload()
      for (const [place, press] of [['plan', 'Change the slip'], ['plan', 'Add a bill'], ['savings', 'Add a goal'], ['savings', 'Add money'], ['passbook', 'Bring in a statement']]) {
        await open(page, place)
        await page.getByRole('button', { name: press }).first().click()
        await sheet(page)
        await audit(page, `${press} in ${scheme}`)
        await page.keyboard.press('Escape')
        await closed(page)
      }
    })

    test(`every lock passes in ${scheme}`, async ({ page, person, lab }) => {
      test.setTimeout(120_000)
      await open(page, 'account')
      for (const press of ['Change it', 'Set up', 'Add one']) {
        await page.getByRole('button', { name: press }).click()
        const frame = await sheet(page)
        await audit(page, `${press} in ${scheme}`)
        if (press === 'Set up') {
          await frame.getByLabel('Your password').fill(person.password)
          await frame.getByRole('button', { name: 'Show the QR code' }).click()
          await expect(frame.locator('.qr')).toBeVisible()
          await audit(page, `the QR code in ${scheme}`)
        }
        await page.keyboard.press('Escape')
        await closed(page)
      }
      const { secret, codes } = await turnOnApp(page, person.password)
      expect(codes).toHaveLength(10)
      await page.reload()
      await page.getByRole('button', { name: 'Make new ones' }).click()
      const frame = await sheet(page)
      await frame.getByLabel('Your password').fill(person.password)
      await frame.getByRole('button', { name: 'Make ten new codes' }).click()
      await expect(frame.locator('.spares')).toBeVisible()
      await audit(page, `backup codes in ${scheme}`)
      await page.keyboard.press('Escape')
      await closed(page)
      await page.getByRole('button', { name: 'Delete my account' }).click()
      await page.getByRole('button', { name: 'Email me a code' }).click()
      await expect(page.getByLabel('6-digit code')).toBeVisible()
      await audit(page, `the account with everything on in ${scheme}`)

      const { code } = await (await page.request.post('/api/scan')).json()
      await page.goto(`/#scan-${code}`)
      await expect(page.locator('.tokens')).toBeVisible()
      await audit(page, `letting a device in, in ${scheme}`)

      await page.request.post('/api/sign-out')
      await page.goto('/#signin')
      await page.reload()
      await page.getByLabel('Email', { exact: true }).fill(person.email)
      await page.getByLabel('Password', { exact: true }).fill(person.password)
      await page.getByRole('button', { name: 'Sign in', exact: true }).click()
      await expect(page.getByLabel('6-digit code')).toBeVisible()
      await audit(page, `the second step in ${scheme}`)
      await page.getByRole('button', { name: 'Use a backup code' }).click()
      await audit(page, `a backup code in ${scheme}`)
      await page.getByRole('button', { name: 'Start again' }).click()

      const email = `audit.${scheme}.${process.pid}.${Date.now()}@example.com`
      await page.goto('/#join')
      await page.getByLabel('Your name').fill('Asha Kale')
      await page.getByLabel('Email').fill(email)
      await page.getByLabel('Password', { exact: true }).fill('monsoon on tin roofs')
      await page.getByRole('button', { name: 'Create account' }).click()
      await page.getByLabel('6-digit code').fill(await lab.mailbox.code(email))
      await expect(page.locator('.qr')).toBeVisible()
      await audit(page, `the first QR code in ${scheme}`)
      await page.getByLabel('6-digit code').fill(appCode((await page.locator('.key-text').textContent()).replaceAll(' ', '')))
      await expect(page.locator('.spares')).toBeVisible()
      await audit(page, `the first backup codes in ${scheme}`)
      expect(secret).toBeTruthy()
    })

    test(`the code for a phone passes in ${scheme}`, async ({ page, isMobile }) => {
      test.skip(isMobile, 'a phone does not show a code to itself')
      await page.goto('/#signin')
      await page.getByRole('button', { name: 'Scan with your phone' }).click()
      await expect(page.locator('.qr')).toBeVisible()
      await audit(page, `the code for a phone in ${scheme}`)
    })
  })
}

test('the whole app works from the keyboard', async ({ page, sample, isMobile }) => {
  test.skip(isMobile, 'phones have no Tab key')
  await open(page, 'month')
  await page.keyboard.press('Tab')
  await expect(page.locator('.skip')).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.locator('main')).toBeFocused()

  await page.getByLabel('Add an entry in one line').focus()
  await page.keyboard.type('35 chai')
  await page.keyboard.press('Enter')
  await expect(page.locator('.toast')).toContainText('Added ₹35 for Chai.')

  await open(page, 'savings')
  const opener = page.getByRole('button', { name: 'Add a goal' })
  await opener.focus()
  await page.keyboard.press('Enter')
  const frame = await sheet(page)
  for (let i = 0; i < 14; i += 1) {
    await page.keyboard.press('Tab')
    const inside = await frame.evaluate(d => d.contains(document.activeElement) || document.activeElement === document.body)
    expect(inside, 'focus stays inside the open form').toBe(true)
  }
  await page.keyboard.press('Escape')
  await closed(page)
  await expect(opener).toBeFocused()

  await page.getByRole('link', { name: 'Year', exact: true }).first().focus()
  await page.keyboard.press('Enter')
  await expect(headline(page)).toContainText('You kept')
})

test('what is focused is always outlined', async ({ page, sample, isMobile }) => {
  test.skip(isMobile, 'phones have no Tab key')
  await open(page, 'month')
  const bare = []
  for (let i = 0; i < 45; i += 1) {
    await page.keyboard.press('Tab')
    const told = await page.evaluate(() => {
      const el = document.activeElement
      if (!el || el === document.body) return null
      const marked = s => s.outlineStyle !== 'none' && parseFloat(s.outlineWidth) >= 2
      const ring = marked(getComputedStyle(el)) || getComputedStyle(el).boxShadow !== 'none' || (el.matches('.quick input') && el.closest('form').matches(':focus-within'))
      return ring ? null : `${el.tagName} ${el.className} ${el.textContent.slice(0, 30)}`
    })
    if (told) bare.push(told)
  }
  expect(bare).toEqual([])
})

test.describe('with less motion', () => {
  test.use({ contextOptions: { reducedMotion: 'reduce' } })

  test('nothing moves for people who asked for less motion', async ({ page }) => {
    await page.goto('/#join')
    await expect(page.locator('h1')).toBeVisible()
    await page.waitForTimeout(300)
    const moving = () => page.evaluate(() => document.getAnimations().filter(a => a.playState === 'running').map(a => a.animationName || a.transitionProperty))
    expect(await moving()).toEqual([])
    await page.getByRole('button', { name: 'Look inside with sample figures' }).click()
    await expect(page.locator('.pile .note').first()).toBeVisible()
    await page.waitForTimeout(200)
    expect(await moving()).toEqual([])
    await page.getByRole('button', { name: 'By day' }).click()
    await page.waitForTimeout(50)
    expect(await moving()).toEqual([])
  })
})
