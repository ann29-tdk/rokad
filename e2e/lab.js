import { expect, test as base } from '@playwright/test'
import { spawn } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import net from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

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
            this.letters.push({ to, text: body.join('\n') })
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

  to(address) {
    return this.letters.filter(l => l.to === address.toLowerCase())
  }

  async wait(address, count = 1) {
    await expect.poll(() => this.to(address).length, { message: `letters to ${address}` }).toBeGreaterThanOrEqual(count)
    return this.to(address)[count - 1].text
  }

  async code(address, count = 1) {
    return (await this.wait(address, count)).match(/^Subject: (\d{6}) /m)[1]
  }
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
    const trouble = []
    page.on('pageerror', e => trouble.push(`page error: ${e.message}`))
    page.on('console', m => {
      const refused = /status of 4\d\d/.test(m.text()) && m.location().url.includes('/api/')
      if (['error', 'warning'].includes(m.type()) && !refused) trouble.push(`${m.type()}: ${m.text().split('\n')[0]} ${m.location().url}`)
    })
    await use(page)
    expect(trouble.filter(t => !allowed.some(a => a.test(t))), 'errors in the browser').toEqual([])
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
