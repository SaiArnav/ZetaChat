# ZetaChat

Telegram, WhatsApp and offline chat with people nearby, in one terminal window.

[![CI](https://github.com/SaiArnav/ZetaChat/actions/workflows/ci.yml/badge.svg)](https://github.com/SaiArnav/ZetaChat/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/go-1.26+-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![License](https://img.shields.io/github/license/SaiArnav/ZetaChat)](LICENSE)

![Home screen](docs/images/home.png)

![A chat](docs/images/chat.png)

The pictures show the built-in sample data (`zetachat --demo`).

## State of this version

Everything below is tested with pretend services. Showing a real WhatsApp code works. **Linking a real
WhatsApp or Telegram account, and Local between two computers, have not been tested yet.**
[HANDOFF.md](HANDOFF.md) lists exactly what was and was not tested.

## Run it

You need [Go](https://go.dev/dl/) 1.26 or newer to build it. In the ZetaChat folder:

macOS and Linux:

```bash
go build -o zetachat ./cmd/zetachat
```

```bash
./zetachat
```

Windows: double-click `ZetaChat.bat`. It builds `ZetaChat.exe` the first time and starts it.
If Windows Terminal is installed, the launcher reopens itself inside it —
that is where the pet renders as a real image (Sixel, Windows Terminal
1.22 or newer; check with `wt --version`). PowerShell or cmd *inside*
Windows Terminal gets the pop pet too; the old console window falls back
to smooth cell rendering. Set `ZETACHAT_NO_WT=1` to stay in the current
console. In a terminal:

```bash
go build -o ZetaChat.exe ./cmd/zetachat
```

The exe is not signed. If Windows says "Windows protected your PC", click **More info**, then **Run anyway**.

To look around without any account:

```bash
./zetachat --demo
```

A window of at least 80 by 24 characters works best; from 100 columns the chat list and the chat stand side
by side, and from 140 details as well. Any terminal with colour will do, such as Windows Terminal, iTerm2 or
Terminal on macOS.

## Link WhatsApp

Press `3`. On your phone open WhatsApp, Settings (or the ⋮ menu), Linked devices, Link a device, and point
it at the code. The code renews itself. Your chats then arrive from your phone, which has to be online.

## Link Telegram

Press `2`. Telegram wants every app to have its own keys, so the first time you are asked for two values:

1. Open https://my.telegram.org/apps and sign in.
2. Create an app there; any name will do.
3. Copy its API ID and API hash into ZetaChat.

Then type your phone number, the code Telegram sends you and, if you set one, your two-step password.

## Local

Press `4`. People who run ZetaChat on the same Wi-Fi or hotspot appear by themselves, with no internet and no
account. Messages and files are encrypted between the two computers. `r` looks again.

If nobody appears: office and campus Wi-Fi often keeps devices apart, and so do VPNs; a phone hotspot helps.
Allow ZetaChat on **private** networks when Windows Firewall asks, and local network access on macOS.

## Keys

`?` shows all of them, ctrl+k finds any command by name, and the mouse works everywhere.

| Key | What it does |
|---|---|
| `1` to `4`, arrows, enter | open Inbox, Telegram, WhatsApp, Local |
| tab | chat list or message box |
| enter, alt+enter | send, new line |
| up, in an empty message box | pick a message; then `r` reply, `+` react, `o` open, `s` save, `c` copy, `f` forward, `e` edit, `d` delete |
| ctrl+f | search all messages on this computer |
| ctrl+o, or drop a file on the window | send a file or photo |
| ctrl+r | record a voice message (needs `ffmpeg`) |
| `u`, `/` in the chat list | unread or groups only, find a chat |
| `,` | settings |
| ctrl+g, ctrl+c | home, quit |
| ctrl+b, or the « / » button at the top of the sidebar | compact / expand the sidebar (icons only when compact) |

In the message box: `/theme`, `/theme ledger light`, `/pet crab`, `/settings`, `/search word`, `/help`.

Messages written while offline wait, also through a restart, and go out once when the connection is back.

## Looks

Three themes, Aurora, Ledger and Frame, each dark and light. The chat box is a roomy bordered box (accent border while writing), panes are separated by clean lines, and the sidebar compacts to icons with the « button at its top or ctrl+b — the choice is remembered.

### The pet

A small companion lives on the message box edge and on the home screen.
Clawd the crab, ported from
[Muelle](https://github.com/crafter-station/Muelle) (MIT, see
`THIRD_PARTY_LICENSES.md`). Turn it off in Settings or with `/pet off`. It hops on a new message carrying the mail, waves when you hover
it, droops offline, sleeps when you are away, and now and then puts on
sunglasses and nods,
spins, or stretches. Settings has its size, how often it acts, and its
rendering: `auto` draws a real image in terminals with Kitty graphics or
Sixel (Kitty, Ghostty, WezTerm, iTerm2, recent Windows Terminal) and smooth
anti-aliased cells everywhere else.

![Themes](docs/images/themes.png)

## Where things are kept

Everything is in the folder `.zetachat` in your home folder, and readable only by you:

| File | What |
|---|---|
| `whatsapp.db`, `sessions/telegram.json` | your sign-ins. **Never share these** |
| `.env` | the Telegram keys |
| `cache.db` | chats and messages |
| `settings.json` | settings |
| `zetachat.log` | log. Read it before sharing; it can contain phone numbers |

To sign out, use ctrl+k, "Unlink WhatsApp" or "Unlink Telegram".

`WHATSAPP_ENABLED=0` and `LOCAL_ENABLED=0` in `.env` turn a service off, and `LOCAL_NAME` sets the name
others see in Local.

## Command line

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

## For developers

```bash
go vet ./... && go test ./...
```

```
cmd/zetachat/   start, command line
tui/            the interface: canvas, themes, screens, pet
adapters/       telegram (gotd/td), whatsapp (whatsmeow), local, demo
core/           types shared by all services
storage/        SQLite: chats, messages, waiting messages
outbox/         sends waiting messages, in order and once
settings/       settings.json
```

## License

[MIT](LICENSE)
