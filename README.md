# Rokad

A cash book for your salary. Rokad (रोकड़) is the Hindi word for cash, and for the book a shopkeeper fills in by hand every evening.

The app lays your salary out as ₹500 notes. A note changes colour when you spend it, save it or set it aside for a bill, so one look tells you where the month went and what is left until payday.

It is live at https://rokad-eight.vercel.app. Press "Look inside with sample figures" to try it without an account.

![The month page with the sample book](docs/month.png)

![Month, savings, plan and year on a phone](docs/phone.png)

## What it does

- Type your gross pay, provident fund and professional tax once. Rokad works out what reaches the bank each month, including the higher professional tax in February and a raise from the month you name.
- Add an entry by typing one line, such as `auto 140 yesterday` or `chai 20`. It finds the amount, the date and the category.
- Bills stand along a road that ends at payday. A red bus shows today, and the headline says how much you can spend per day.
- Give a category a monthly limit, or fill clay pots with savings and see when a goal will be reached at your pace.
- Bring in a bank statement as CSV from HDFC, SBI, ICICI, Axis or a payment app. Names are cleaned up, categories are suggested, and what is already in the book is skipped. You check the list before anything is added.
- Search and filter the passbook, download it as CSV, or see April to March as twelve stacks of notes.
- Download the whole book as one file, open it in another account, or delete the account with everything in it.
- Sign-up and password reset use a 6-digit code sent by email.
- Anyone can look inside a sample book with made-up figures. It is deleted after a day.

It works on a phone and on a wide screen, in light and dark, from the keyboard and with a screen reader.

## Run it

You need Go 1.27, Rust 1.100 with the `wasm32-unknown-unknown` target, and make.

```sh
make run
```

Open http://localhost:8080. The book is kept in `server/data/rokad.db`, and emailed codes are printed in the terminal.

With Docker and Postgres instead:

```sh
docker compose up --build
```

## Put it on Vercel

1. Import the repository, choose the preset Container, and add the variable `PORT` with the value `8080`. The first build takes about six minutes.
2. Add Neon Postgres from the Vercel Marketplace and connect it to the project. This sets `DATABASE_URL`.
3. Redeploy, so that the server starts with the database.

The site works from here, without emailed codes. To switch them on, add one more variable and redeploy.

| Variable | Example for Gmail |
| --- | --- |
| `MAIL_URL` | `smtps://you@gmail.com:abcd efgh ijkl mnop@smtp.gmail.com:465` |

`abcd efgh ijkl mnop` stands for an app password, which you create in your Google account. It can stay as Google shows it, with the spaces. When the server accepts the address, "Forgot password" appears on the sign-in page. If the address has a mistake, the site keeps running without email and the log says why.

`vercel.json` runs the server in Singapore, the closest region to India that Neon offers there. Put the database in the same place, or change both.

## Settings

All settings are environment variables. None of them is needed to try the app on your own computer.

| Name | Default | Meaning |
| --- | --- | --- |
| `PORT` | `8080` | Port to listen on |
| `DATABASE_URL` | `data/rokad.db` | A file for SQLite, or a `postgres://` address |
| `MAIL_URL` | none | `smtp://user:password@host:587`, `smtps://user:password@host:465`, `brevo://KEY`, or `log:` to print letters. In a password, write `/`, `?`, `#` and `%` as `%2F`, `%3F`, `%23` and `%25` |
| `MAIL_FROM` | the mailbox in `MAIL_URL` | Sender of the letters, as in `Rokad <you@example.com>` |
| `VERIFY_EMAIL` | `on`, or `auto` on Vercel | Ask for a code at sign-up. `auto` asks once `MAIL_URL` is set |
| `SIGNUPS` | `on` | `off` stops new accounts |
| `SAMPLES` | `on` | `off` hides the sample book |
| `SECURE` | `on` | `off` allows sign-in over plain HTTP, for local use only |
| `TRUSTED_HOPS` | `0`, or `1` on Vercel | How many proxies stand in front of the server |
| `PER_MINUTE` | `600` | Requests allowed per address and minute |
| `ORIGINS` | none | Other sites that may call the API, separated by commas |
| `TZ_NAME` | `Asia/Kolkata` | Time zone that decides what day it is |

If someone loses a password on a server without email, set a new one with `rokad passwd name@example.com`.

## How it is built

```
web/core      Rust. Money, dates, sentences and the layout of the notes, without a browser
web/app       Rust. The pages, drawings and motion, compiled to WebAssembly with Leptos
web/bundle    Rust. Builds the app into hashed, compressed files
server        Go. The API, the book-keeping, email, and the web files in one program
fixtures      Real replies from the API, read by the tests on both sides
e2e           Browser tests
openapi.json  Description of all 48 API routes
```

A few decisions behind it:

- Money is counted in whole paise, never in fractions.
- The server uses Go's standard library and two database drivers, nothing else.
- Each route is declared once, with its input, output and errors. The checks, the API description and the tests all come from that declaration.
- The first visit downloads about 500 KB, typeface included. After that the browser keeps it.
- Animations only move, fade or tint, so they stay smooth on a slow phone. They switch off for people who ask their device for less motion.
- The eight category colours were chosen to stay apart for colour-blind readers, in light and dark.
- Passwords are stored as PBKDF2-SHA256 with 600,000 rounds. Codes, sessions and rate limits live in the database, so they survive a restart.

## Tests

| Command | What it checks |
| --- | --- |
| `make test` | Every API route and every documented error on SQLite, with the race detector, plus the Rust rules with random input. Set `TEST_POSTGRES` to a Postgres address to run the same tests there too |
| `make check` | Formatting and lints |
| `make fuzz` | Broken amounts, statements and names, a minute each |
| `make e2e` | The real app in Chrome, as a desktop and as a phone: accounts, entries, bills, goals, statements, every width from 320 to 2560 pixels, use from the keyboard, and automatic WCAG 2.2 AA checks |
| `make smooth` | Frame times while the app is used |
| `make load` | A hundred people using a running server at once |

The tests, the checks, a short round of fuzzing and the browser tests run on every push.

## Licence

MIT. The typeface is Anek by Ek Type, under the SIL Open Font License in `web/app/fonts/OFL.txt`.
