import { expect, test as base } from '@playwright/test'
import readQR from 'jsqr'
import { spawn } from 'node:child_process'
import { createHmac } from 'node:crypto'
import { mkdtempSync, rmSync } from 'node:fs'
import net from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { PNG } from 'pngjs'

const binary = process.env.ROKAD || join(import.meta.dirname, '../server/bin/rokad')

class Mailbox {
  letters = []
  #server

  async open() {
    this.#server = net.createServer(socket => this.#talk(socket))
    await new Promise(done => this.#server.listen(0, '127.0.0.1', done))
    this.port = this.#server.address().port
  }

  close() {
    this.#server.close()
  }

  #talk(socket) {
    let left = ''
    let to = ''
    let body = null
    const say = line => socket.write(line + '\r\n')
    socket.setEncoding('utf8')
    socket.on('error', () => {})
    socket.on('data', chunk => {
      left += chunk
      for (;;) {
        const end = left.indexOf('\r\n')
        if (end < 0) return
        const line = left.slice(0, end)
        left = left.slice(end + 2)
        if (body) {
          if (line !== '.') body.push(line)
          else {
            const raw = body.join('\n')
            this.letters.push({ to, raw, subject: raw.match(/^Subject: (.*)$/m)[1], text: plain(raw) })
            body = null
            say('250 kept')
          }
        } else if (/^EHLO/i.test(line)) say('250 mailbox')
        else if (/^MAIL/i.test(line)) say('250 ok')
        else if (/^RCPT/i.test(line)) {
          to = line.match(/<(.+)>/)[1].toLowerCase()
          say('250 ok')
        } else if (/^DATA/i.test(line)) {
          body = []
          say('354 go on')
        } else if (/^QUIT/i.test(line)) socket.end('221 bye\r\n')
        else say('502 no')
      }
    })
    say('220 mailbox')
  }

  to(address, subject = /./) {
    return this.letters.filter(l => l.to === address.toLowerCase() && subject.test(l.subject))
  }

  async letter(address, subject, count = 1) {
    await expect.poll(() => this.to(address, subject).length, { message: `letters to ${address} about ${subject}` }).toBeGreaterThanOrEqual(count)
    return this.to(address, subject)[count - 1]
  }

  async code(address, count = 1) {
    return (await this.letter(address, /^\d{6} is your /, count)).subject.slice(0, 6)
  }
}

function plain(raw) {
  const [, part] = raw.split('Content-Transfer-Encoding: quoted-printable\n\n')
  const bytes = part.split('\n--')[0].replace(/=\n/g, '').replace(/=([0-9A-F]{2})/g, (_, hex) => String.fromCharCode(parseInt(hex, 16)))
  return Buffer.from(bytes, 'latin1').toString('utf8')
}

async function freePort() {
  const probe = net.createServer()
  await new Promise(done => probe.listen(0, '127.0.0.1', done))
  const { port } = probe.address()
  await new Promise(done => probe.close(done))
  return port
}

async function serve(extra) {
  const folder = mkdtempSync(join(tmpdir(), 'rokad-'))
  const port = await freePort()
  const settings = { PORT: port, DATABASE_URL: join(folder, 'book.db'), SECURE: 'off', TRUSTED_HOPS: 1, PER_MINUTE: 100000, ...extra }
  const lines = []
  const server = spawn(binary, { env: { ...process.env, ...settings }, stdio: ['ignore', 'pipe', 'inherit'] })
  server.stdout.on('data', d => lines.push(...String(d).trim().split('\n')))
  const url = `http://localhost:${port}`
  await expect.poll(async () => (await fetch(`${url}/api/health`).catch(() => null))?.status, { timeout: 15_000 }).toBe(200)
  const stop = async () => {
    const bad = lines.map(l => JSON.parse(l)).filter(l => l.level === 'ERROR' || l.status >= 500)
    server.kill('SIGTERM')
    await new Promise(done => server.once('exit', done))
    rmSync(folder, { recursive: true, force: true })
    expect(bad, 'errors in the server log').toEqual([])
  }
  return { url, lines, stop }
}

let people = 0
let addresses = 0

const laptopAgent = 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/149.0.0.0 Safari/537.36'

function listen(page) {
  const trouble = []
  page.on('pageerror', e => trouble.push(`page error: ${e.message}`))
  page.on('console', m => {
    const refused = /status of 4\d\d/.test(m.text()) && m.location().url.includes('/api/')
    if (['error', 'warning'].includes(m.type()) && !refused) trouble.push(`${m.type()}: ${m.text().split('\n')[0]} ${m.location().url}`)
  })
  return trouble
}

export const test = base.extend({
  lab: [
    async ({}, use) => {
      const mailbox = new Mailbox()
      await mailbox.open()
      const database = process.env.E2E_DATABASE_URL ? { DATABASE_URL: process.env.E2E_DATABASE_URL } : {}
      const server = await serve({ MAIL_URL: `smtp://127.0.0.1:${mailbox.port}`, MAIL_FROM: 'Rokad <book@rokad.test>', ...database })
      await use({ url: server.url, lines: server.lines, mailbox })
      await server.stop()
      mailbox.close()
    },
    { scope: 'worker' },
  ],

  paused: async ({}, use) => {
    const mailbox = new Mailbox()
    await mailbox.open()
    const server = await serve({ MAIL_URL: `smtp://127.0.0.1:${mailbox.port}`, MAIL_FROM: 'Rokad <book@rokad.test>', AWAIT_MAIL: 'on' })
    await use({ url: server.url, mailbox })
    await server.stop()
    mailbox.close()
  },

  unposted: async ({}, use) => {
    const server = await serve({ MAIL_URL: '', VERIFY_EMAIL: 'auto', AWAIT_MAIL: 'on' })
    await use(server.url)
    await server.stop()
  },

  baseURL: async ({ lab }, use) => use(lab.url),

  extraHTTPHeaders: async ({}, use, info) => {
    addresses += 1
    await use({ 'X-Forwarded-For': `10.${info.workerIndex % 250}.${Math.floor(addresses / 250)}.${(addresses % 250) + 1}` })
  },

  allowed: [[], { option: true }],

  page: async ({ page, allowed }, use) => {
    const trouble = listen(page)
    await use(page)
    expect(trouble.filter(t => !allowed.some(a => a.test(t))), 'errors in the browser').toEqual([])
  },

  laptop: async ({ browser, baseURL }, use) => {
    addresses += 1
    const context = await browser.newContext({ baseURL, viewport: { width: 1366, height: 800 }, userAgent: laptopAgent, extraHTTPHeaders: { 'X-Forwarded-For': `10.251.${Math.floor(addresses / 250)}.${(addresses % 250) + 1}` } })
    const page = await context.newPage()
    const trouble = listen(page)
    await use(page)
    await context.close()
    expect(trouble, 'errors in the browser').toEqual([])
  },

  person: async ({ lab, page }, use) => {
    people += 1
    const who = { name: 'Meera Joshi', email: `meera${people}.${process.pid}@example.com`, password: 'a slow bullock cart' }
    const joined = await page.request.post('/api/join', { data: who })
    const { ticket } = await joined.json()
    const done = await page.request.post('/api/join/confirm', { data: { ticket, code: await lab.mailbox.code(who.email) } })
    expect(done.status()).toBe(201)
    await use(who)
  },

  sample: async ({ page }, use) => {
    expect((await page.request.post('/api/sample')).status()).toBe(201)
    await use()
  },
})

export { expect }

export const headline = page => page.locator('h1 > .hush')

const titles = { month: /^\w+ \d{4}, Rokad$/, passbook: 'Passbook, Rokad', plan: 'Plan, Rokad', savings: 'Savings, Rokad', year: 'Year, Rokad', account: 'Account, Rokad' }

export async function open(page, place) {
  await page.goto(`/#${place}`)
  await expect(page).toHaveTitle(titles[place])
  await expect(page.locator('main h1')).toBeVisible()
}

export async function sheet(page) {
  const frame = page.locator('dialog.sheet[open]')
  await expect(frame).toBeVisible()
  await frame.evaluate(d => Promise.all(d.getAnimations().map(a => a.finished.catch(() => {}))))
  return frame
}

export async function closed(page) {
  await expect(page.locator('dialog.sheet[open]')).toHaveCount(0)
}

export const toast = page => page.locator('.toast')

export async function today(page) {
  return (await (await page.request.get('/api/start')).json()).today
}

export function shift(date, days) {
  const d = new Date(`${date}T00:00:00Z`)
  d.setUTCDate(d.getUTCDate() + days)
  return d.toISOString().slice(0, 10)
}

export async function salary(page, slip = {}) {
  const day = await today(page)
  const month = day.slice(0, 7)
  const reply = await page.request.put(`/api/slips/${month}`, { data: { once: false, gross: 5_000_000, pf: 180_000, tax: 20_000, tax_feb: 30_000, other: 0, employer_pf: 180_000, ...slip } })
  expect(reply.ok()).toBeTruthy()
  return month
}

export async function scanned(code) {
  const { data, width, height } = PNG.sync.read(await code.screenshot())
  const found = readQR(new Uint8ClampedArray(data), width, height)
  expect(found, 'a camera can read the code').not.toBeNull()
  return found.data
}

export function appCode(secret, steps = 0) {
  const letters = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  const bits = [...secret].map(c => letters.indexOf(c).toString(2).padStart(5, '0')).join('')
  const key = Buffer.from(bits.match(/.{8}/g).map(b => parseInt(b, 2)))
  const step = Buffer.alloc(8)
  step.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000) + steps))
  const sum = createHmac('sha1', key).update(step).digest()
  return String((sum.readUInt32BE(sum[19] & 15) & 0x7fffffff) % 1_000_000).padStart(6, '0')
}

export async function turnOnApp(page, password) {
  const { ticket, secret } = await (await page.request.post('/api/authenticator', { data: { password } })).json()
  const done = await page.request.post('/api/authenticator/confirm', { data: { ticket, code: appCode(secret, -1) } })
  expect(done.status()).toBe(200)
  return { secret, codes: (await done.json()).codes }
}

export async function fingerprint(page, options = {}) {
  const wire = await page.context().newCDPSession(page)
  await wire.send('WebAuthn.enable')
  const { authenticatorId } = await wire.send('WebAuthn.addVirtualAuthenticator', {
    options: { protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true, ...options },
  })
  return { wire, authenticatorId }
}
