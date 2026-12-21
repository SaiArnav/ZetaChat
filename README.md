# ZetaChat

Terminal-first messaging client — Telegram + WhatsApp + offline Local chat from the terminal.

[![CI](https://github.com/SaiArnav/ZetaChat/actions/workflows/ci.yml/badge.svg)](https://github.com/SaiArnav/ZetaChat/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/go-1.26+-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![License](https://img.shields.io/github/license/SaiArnav/ZetaChat)](LICENSE)
[![Stars](https://img.shields.io/github/stars/SaiArnav/ZetaChat)](https://github.com/SaiArnav/ZetaChat/stargazers)
[![Forks](https://img.shields.io/github/forks/SaiArnav/ZetaChat)](https://github.com/SaiArnav/ZetaChat/forks)
[![Issues](https://img.shields.io/github/issues/SaiArnav/ZetaChat)](https://github.com/SaiArnav/ZetaChat/issues)
[![Pull Requests](https://img.shields.io/github/issues-pr-closed/SaiArnav/ZetaChat)](https://github.com/SaiArnav/ZetaChat/pulls)
[![Top language](https://img.shields.io/github/languages/top/SaiArnav/ZetaChat)](https://github.com/SaiArnav/ZetaChat)
[![Commit activity](https://img.shields.io/github/commit-activity/m/SaiArnav/ZetaChat)](https://github.com/SaiArnav/ZetaChat/commits)
[![Go Report Card](https://goreportcard.com/badge/github.com/SaiArnav/ZetaChat)](https://goreportcard.com/report/github.com/SaiArnav/ZetaChat)

An Ember-styled Bubble Tea TUI: an opening page with Telegram/WhatsApp
logo cards, then a dense "power layout" — numbered panels
(`[1] Chats [2] Messages [3] Info`), platform tabs, two-line chat rows
and a timestamp-gutter transcript. Connect Telegram (MTProto) and/or
WhatsApp (QR pairing), browse chats, read and send messages, and search
history — all from your terminal.

## Features

- **Opening page** — Telegram (paper plane), WhatsApp (phone bubble) and
  merged Inbox cards with block-art logos, live status, account names and
  chat/unread counts (from cache before connecting).
- **Power layout** — `1`/`2`/`3` focus panels, `[`/`]` switch platform
  tabs, `ctrl+k` jump-to-chat palette, info panel on wide terminals,
  single-pane under 70 columns, click-to-open and wheel-per-pane.
- **Offline outbox** — sending always queues first (◷ clock), persists in
  SQLite, and auto-delivers on reconnect with per-chat FIFO ordering,
  backoff, and client-ID dedupe (Telegram `random_id`, WhatsApp message
  ID) so a crash can't double-send. Edit/delete queued with `e`/`d`,
  retry failed with `r`, inspect with `zetachat outbox [--json]`.
  Queue an attachment by sending a lone existing file path; it is copied
  to `~/.zetachat/outbox/` until delivered.
- **WhatsApp by QR** — link your phone once with an on-screen QR code.
  Pairing requests a **full history sync** from your phone; chats and
  messages persist in the local SQLite cache, so history survives
  restarts and stays searchable. Names show your **saved contact name**
  first, then the person's push name, then their number — and the
  number itself is always in the info panel (`WhatsApp · +91…`).
- **Local (offline, Bitchat-style)** — a 4th opening-page card. ZetaChat
  users on the same Wi-Fi/hotspot find each other automatically (no
  internet, account, or server) and chat peer-to-peer with end-to-end
  encryption (ECDH + AES-GCM): 1-to-1 chats, a shared **Local room**,
  and file sending. Identity is a local keypair + display name in
  `~/.zetachat/local-identity.json`; set `LOCAL_NAME=Your Name` in
  `.env` to choose the name, `LOCAL_ENABLED=0` to disable. Messages to
  an offline peer queue in the outbox and deliver when they reappear.
  Discovery refreshes **live, like WhatsApp/Telegram**: peers appear
  and disappear on the home card and in the Local list automatically,
  switching Wi-Fi (e.g. college Wi-Fi → phone hotspot) is detected
  within seconds and rescanned on the new network, and pressing `r`
  on the home page or in Local forces an immediate rescan. Note
  college/office Wi-Fi often blocks device-to-device traffic (AP
  isolation) — use a phone hotspot there.
  **Windows firewall:** on first run, allow ZetaChat on **private**
  networks when prompted, or peers won't be discovered.
- **CLI** — `chats`, `open`, `search`, `send`, `whoami`, `outbox` with
  `--json` output for scripting (chat commands are Telegram; `outbox`
  is local-only and works offline with no login).
- **Caching** — SQLite store keeps chats (with previews), messages and
  the outbox locally, so the TUI paints instantly and works offline.
- **Interactive auth** — phone → code → 2FA password → terms, prompted
  in-app (TUI) or on stdin (CLI).
- **Plugin-ready** — the `core.LiveMessenger` interface means new platforms
  drop in as new adapters.

## Windows: one-click

Download **ZetaChat-windows.zip**, extract it anywhere, and double-click
**ZetaChat.bat** — that's it. The zip contains `ZetaChat.exe` (the app)
and `ZetaChat.bat` (the launcher). Keep both files in the same folder.

- No Go installation needed when using the zip.
- **SmartScreen:** the exe is unsigned, so on first run Windows may show
  "Windows protected your PC". That's expected for a small open-source
  build, not a virus warning — click **More info → Run anyway**.
- From a source checkout instead: double-click `ZetaChat.bat` and it
  builds `ZetaChat.exe` automatically if Go is installed, or run
  `build-windows.bat` / `make windows` to build the exe yourself.
- First run: pick WhatsApp on the opening page and scan the QR code
  (WhatsApp → Settings → Linked devices → Link a device). For Telegram,
  put `TELEGRAM_API_ID` / `TELEGRAM_API_HASH` in a `.env` file next to
  the exe (see Setup below).
- Logs go to `%USERPROFILE%\.zetachat\zetachat.log`, never over the UI.

## Setup

At least one platform must be enabled in `.env`.

1. Telegram — get API credentials from [my.telegram.org](https://my.telegram.org/apps):

   ```
   TELEGRAM_API_ID=123456
   TELEGRAM_API_HASH=your_hash_here
   ```

   (Legacy `APP_ID` / `APP_HASH` keys are also accepted.)

2. WhatsApp — needs **no credentials**. On first launch ZetaChat shows a QR
   code; open WhatsApp on your phone → Settings → Linked devices → Link a
   device and scan it. The session is stored in `~/.zetachat/whatsapp.db`,
   and chat history in `~/.zetachat/cache.db`.

   **History:** pairing asks your phone for a full history sync, and
   everything received is saved locally. Opening a chat also asks the
   phone for the next older chunk of messages (your phone needs to be
   online; the older messages appear the next time you open the chat).
   WhatsApp has no server-side history API, so history can never be
   fetched without your phone. **Already linked before this version?**
   The fuller history only comes with a fresh pairing: unlink ZetaChat
   in WhatsApp → Linked devices, then scan the QR code once more.
   Your existing local cache is kept either way.

   **Names & numbers:** chats show the name you saved in your phone's
   contacts, falling back to the person's WhatsApp push name, then
   their number. The number is shown next to the name in the info
   panel. Contacts WhatsApp only identifies by a hidden ID (LID) are
   matched back to their number when WhatsApp provides the mapping;
   otherwise the ID is shown until a mapping arrives.

   Note: live WhatsApp pairing/history behaviour is not yet verified
   against a real account from the development environment — the
   first real scan is the test, and `~/.zetachat/zetachat.log` is the
   file to share if anything looks wrong.

3. Build:

   ```bash
   go build -o zetachat.exe ./cmd/zetachat
   ```

4. Run:

   ```bash
   ./zetachat            # TUI
   ./zetachat chats      # CLI
   ```

The Telegram session lives at `~/.zetachat/sessions/telegram.json`, the
WhatsApp session at `~/.zetachat/whatsapp.db`, and the cache at
`~/.zetachat/cache.db`.

## Usage

### TUI keys

Opening page: `←`/`→` (or `j`/`k`) select a card, `enter` opens it,
`1`-`4` jump straight in, `?` help, `q` quit.

Chats:

| Key               | Action                                   |
| ----------------- | ---------------------------------------- |
| `1` / `2` / `3`   | focus chats / messages / info panel      |
| `tab`             | cycle panels                             |
| `[` / `]`         | switch platform tab                      |
| `j`/`k`, `↑`/`↓`  | navigate chats / scroll messages         |
| `enter`           | open chat · send message (composer)      |
| `i`               | reply (focus composer)                   |
| `shift+enter`     | newline in composer                      |
| `/`               | search messages                          |
| `ctrl+k`          | jump-to-chat palette                     |
| `e` / `r` / `d`   | edit queued / retry failed / delete      |
| `M`               | toggle mouse (text selection)            |
| `esc`             | back                                     |
| `?` / `q`         | help / quit (outside composer)           |

### CLI

```bash
zetachat chats                # list chats
zetachat chats --json         # machine-readable
zetachat open @username       # recent messages
zetachat search "golang"      # global search
zetachat send @arnav "hey!"   # sends after a y/N confirm
zetachat send u123 "hi" --yes # skip the confirm for scripts
zetachat whoami               # logged-in user
zetachat outbox               # queued/failed messages (offline, no login)
zetachat outbox --json        # machine-readable
```

Chat IDs: `u<id>` private chats, `g<id>` basic groups, `s<id>`
supergroups/channels, or `@username`.

## Architecture

```
cmd/zetachat/   entry point: TUI + CLI dispatch
tui/            Bubble Tea model, dashboard, views, theme, keys
adapters/       platform adapters (telegram/ via gotd/td, whatsapp/ via whatsmeow)
core/           platform-neutral types (Message, Chat, LiveMessenger)
config/         .env loading + paths
storage/        SQLite cache + outbox table
outbox/         offline delivery worker (FIFO, backoff, dedupe)
```

## License

[MIT](LICENSE)
