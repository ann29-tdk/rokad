import { expect, headline, open, test, toast } from '../lab.js'

let made = 0
const fresh = () => `asha${(made += 1)}.${process.pid}@example.com`

async function fill(page, name, email, password) {
  await page.getByLabel('Your name').fill(name)
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Create account' }).click()
}

async function signIn(page, email, password) {
  await page.goto('/#signin')
  await page.getByLabel('Email').fill(email)
  await page.getByLabel('Password', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Sign in' }).click()
}

test('a new person signs up with the code from the email', async ({ page, lab }) => {
  const email = fresh()
  await page.goto('/')
  await expect(page.locator('h1')).toHaveText('See where your salary goes, note by note.')
  await fill(page, 'Asha Kale', email, 'monsoon on tin roofs')
  await expect(page.locator('h1')).toHaveText('Check your email.')
  const box = page.getByLabel('6-digit code')
  await expect(box).toBeFocused()

  const letter = await lab.mailbox.wait(email)
  expect(letter).toContain('Hello Asha Kale,')
  expect(letter).toContain('From: "Rokad" <book@rokad.test>')
  const code = await lab.mailbox.code(email)

  await box.pressSequentially(code === '000000' ? '111111' : '000000')
  await expect(page.locator('#code-note')).toHaveText('That code is not right. 4 tries left.')
  await box.fill('')
  await box.pressSequentially(code)
  await expect(headline(page)).toHaveText(/^Add your salary to lay out \w+\.$/)
  await expect(page.locator('.who')).toHaveText('Asha Kale')

  await page.reload()
  await expect(page.locator('.who')).toHaveText('Asha Kale')
})

test('without a mail server the book opens at once and no code is promised', async ({ page, unposted }) => {
  await page.goto(`${unposted}/#signin`)
  await expect(page.getByRole('link', { name: 'Create an account' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Forgot password' })).toHaveCount(0)
  await page.goto(`${unposted}/#forgot`)
  await expect(page.locator('h1')).toHaveText('Back to your book.')
  await page.goto(`${unposted}/#join`)
  await expect(page.getByText('It cannot be reset by email yet, so keep it safe.')).toBeVisible()
  await expect(page.getByText('We send a 6-digit code here.')).toHaveCount(0)
  await fill(page, 'Asha Kale', fresh(), 'monsoon on tin roofs')
  await expect(headline(page)).toHaveText(/^Add your salary to lay out \w+\.$/)
})

test('the name on the cover fills in while it is typed', async ({ page, isMobile }) => {
  test.skip(isMobile, 'the lines on the label need a wide screen')
  await page.goto('/#join')
  await page.getByLabel('Your name').pressSequentially('Asha Kale')
  await expect(page.locator('.lines dd').first()).toHaveText('Asha Kale')
})

test('the form says what is wrong beside each field', async ({ page }) => {
  await page.goto('/#join')
  await page.getByRole('button', { name: 'Create account' }).click()
  for (const label of ['Your name', 'Email', 'Password']) {
    await expect(page.getByLabel(label, { exact: true })).toHaveAttribute('aria-invalid', 'true')
  }
  await fill(page, 'Asha', 'not an address', 'short')
  await expect(page.getByLabel('Your name')).toHaveAttribute('aria-invalid', 'false')
  await expect(page.getByLabel('Email')).toHaveAttribute('aria-invalid', 'true')
  await expect(page.getByLabel('Password', { exact: true })).toHaveAccessibleDescription(/8 characters/)
})

test('a second sign-up with the same email looks the same but sends no code', async ({ page, lab, person }) => {
  await page.request.post('/api/sign-out')
  await page.goto('/#join')
  await fill(page, 'Someone Else', person.email, 'another long password')
  await expect(page.locator('h1')).toHaveText('Check your email.')
  const letter = await lab.mailbox.wait(person.email, 2)
  expect(letter).toContain('Subject: You already have a Rokad account')
})

test('five wrong codes lock the request and a new code can be asked for', async ({ page, lab }) => {
  test.setTimeout(120_000)
  const email = fresh()
  await page.goto('/#join')
  await fill(page, 'Asha Kale', email, 'monsoon on tin roofs')
  const box = page.getByLabel('6-digit code')
  await expect(box).toBeVisible()
  const code = await lab.mailbox.code(email)
  const wrong = code === '000000' ? '111111' : '000000'
  for (const left of [4, 3, 2, 1]) {
    await box.fill('')
    await box.fill(wrong)
    await expect(page.locator('#code-note')).toContainText(left === 1 ? '1 try left' : `${left} tries left`)
  }
  await box.fill('')
  await box.fill(wrong)
  await expect(page.locator('#code-note')).toHaveText('This code no longer works. Ask for a new one.')
  await box.fill('')
  await box.fill(code)
  await expect(page.locator('#code-note')).toHaveText('This code no longer works. Ask for a new one.')

  await expect(page.getByText(/New code in \d+ s/)).toBeVisible()
  await page.getByRole('button', { name: 'Send a new code' }).click({ timeout: 60_000 })
  await expect(toast(page)).toHaveText('A new code is on its way.')
  await box.fill('')
  await box.fill(await lab.mailbox.code(email, 2))
  await expect(page.locator('.who')).toHaveText('Asha Kale')
})

test('sign out, a wrong password, then the right one', async ({ page, person }) => {
  await open(page, 'account')
  await expect(page).toHaveTitle('Account, Rokad')
  await page.getByRole('button', { name: 'Sign out', exact: true }).click()
  await expect(page.locator('h1')).toHaveText('Back to your book.')
  await expect(page).toHaveTitle('Rokad')
  await signIn(page, person.email, 'wrong password')
  await expect(page.locator('.alert')).toHaveText('That email and password do not match.')
  await signIn(page, person.email, person.password)
  await expect(page.locator('.who')).toHaveText(person.name)
})

test('a forgotten password is replaced with a code', async ({ page, lab, person }) => {
  await page.request.post('/api/sign-out')
  await page.goto('/#signin')
  await page.getByLabel('Email').fill(person.email)
  await page.getByRole('link', { name: 'Forgot password' }).click()
  await expect(page.locator('h1')).toHaveText('Choose a new password.')
  await expect(page.getByLabel('Email')).toHaveValue(person.email)
  await page.getByRole('button', { name: 'Send code' }).click()
  await page.getByLabel('6-digit code').fill(await lab.mailbox.code(person.email, 2))
  await page.getByLabel('New password').fill('a new bullock cart')
  await page.getByRole('button', { name: 'Save password' }).click()
  await expect(page.locator('.who')).toHaveText(person.name)
  await page.request.post('/api/sign-out')
  expect((await page.request.post('/api/sign-in', { data: { email: person.email, password: person.password } })).status()).toBe(401)
  expect((await page.request.post('/api/sign-in', { data: { email: person.email, password: 'a new bullock cart' } })).status()).toBe(200)
})

test('an email without an account gets the same page and no letter', async ({ page, lab }) => {
  await page.goto('/#forgot')
  await page.getByLabel('Email').fill('nobody@example.com')
  await page.getByRole('button', { name: 'Send code' }).click()
  await expect(page.locator('h1')).toHaveText('Check your email.')
  await page.waitForTimeout(400)
  expect(lab.mailbox.to('nobody@example.com')).toHaveLength(0)
})

test('name, payday and look are kept', async ({ page, person }) => {
  await open(page, 'account')
  await expect(headline(page)).toHaveText('Meera’s book.')
  await page.getByLabel('Name', { exact: true }).fill('Meera Kulkarni Joshi')
  await page.getByLabel('Salary comes on the').selectOption('7')
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  await expect(toast(page)).toHaveText('Saved.')
  await expect(page.locator('.who')).toHaveText('Meera Kulkarni Joshi')
  await page.getByRole('button', { name: 'Night' }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect(page.getByLabel('Salary comes on the')).toHaveValue('7')
  expect(await page.evaluate(() => getComputedStyle(document.body).backgroundColor)).toBe('rgb(23, 22, 26)')
  await page.getByRole('button', { name: 'Day', exact: true }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light')
})

test('a changed password signs other devices out', async ({ page, person, playwright, lab }) => {
  const other = await playwright.request.newContext({ baseURL: lab.url })
  expect((await other.post('/api/sign-in', { data: { email: person.email, password: person.password } })).status()).toBe(200)
  await open(page, 'account')
  await page.getByLabel('Current password').fill('not this one')
  await page.getByLabel('New password').fill('two bullock carts')
  await page.getByRole('button', { name: 'Change password' }).click()
  await expect(page.getByLabel('Current password')).toHaveAttribute('aria-invalid', 'true')
  await page.getByLabel('Current password').fill(person.password)
  await page.getByRole('button', { name: 'Change password' }).click()
  await expect(toast(page)).toHaveText('Password changed. Other devices are signed out.')
  expect((await other.get('/api/goals')).status()).toBe(401)
  await other.dispose()
})

test('an account can be deleted for good', async ({ page, person }) => {
  await open(page, 'account')
  await page.getByRole('button', { name: 'Delete my account' }).click()
  await page.getByRole('button', { name: 'Keep my account' }).click()
  await page.getByRole('button', { name: 'Delete my account' }).click()
  await page.getByLabel('Your password').fill(person.password)
  await page.getByRole('button', { name: 'Delete everything' }).click()
  await expect(page.locator('h1')).toHaveText('Back to your book.')
  await signIn(page, person.email, person.password)
  await expect(page.locator('.alert')).toHaveText('That email and password do not match.')
})

test('a session that ends elsewhere leads back to sign in', async ({ page, person }) => {
  await open(page, 'month')
  await expect(page.locator('.who')).toHaveText(person.name)
  await page.context().clearCookies()
  await page.goto('/#year')
  await expect(page.locator('h1')).toHaveText('Back to your book.')
  await signIn(page, person.email, person.password)
  await expect(page.locator('.who')).toHaveText(person.name)
})

test('the sample book opens without an account', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('button', { name: 'Look inside with sample figures' }).click()
  await expect(page.locator('.pile .note').first()).toBeVisible()
  await expect(headline(page)).toContainText('₹')
  await open(page, 'account')
  await expect(headline(page)).toHaveText('A sample book.')
  await expect(page.getByText('Current password')).toHaveCount(0)
})
