<img src="docs/images/logo.png" width="140" alt="The ZetaChat logo: two speech bubbles that form a Z, with lightning between them">

# ZetaChat

Telegram, WhatsApp, a Discord bot and offline chat with people nearby, in one terminal window.

[![CI](https://github.com/SaiArnav/ZetaChat/actions/workflows/ci.yml/badge.svg)](https://github.com/SaiArnav/ZetaChat/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/go-1.26+-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![License](https://img.shields.io/github/license/SaiArnav/ZetaChat)](LICENSE)

![Home screen](docs/images/home.png)

![A chat](docs/images/chat.png)

Unofficial client. Not affiliated with or endorsed by Telegram, WhatsApp/Meta or Discord. ZetaChat uses the Telegram API
and is part of the Telegram ecosystem. All trademarks belong to their owners. The round signs of the services are drawn by ZetaChat's own code and only mark which service a part of
the screen belongs to.

The pictures show the built-in sample data (`zetachat --demo`).

## State of this version

Seen working with a real account, on Windows on 2026-12-29: linking WhatsApp, its chat list, history, unread
counts and reactions. **Everything else has only been tested with pretend services**: Telegram, Discord, Local between
two computers, and the newer pictures, downloads, profile photos and emoji.
[HANDOFF.md](HANDOFF.md) lists exactly what was and was not tested.

## Install

From the first release on (until then, build it yourself as below):

1. Download the zip for your computer from https://github.com/SaiArnav/ZetaChat/releases. Most Windows computers need
   `windows_amd64`, Macs since 2020 `darwin_arm64`, older ones `darwin_amd64`, most Linux computers `linux_amd64`.
2. Unpack it into a folder of your own, such as `ZetaChat` in your home folder. Not into Program Files: ZetaChat could not
   update itself there.
3. Windows: start `ZetaChat.exe`. Mac and Linux: open a terminal in the folder and type `./zetachat`.

The programs carry no paid signature of Windows or Apple yet. If Windows says "Windows protected your PC", click
**More info**, then **Run anyway**. On a Mac: System Settings, Privacy & Security, **Open Anyway**. To check a download by
hand, compare it with `checksums.txt` of the release, or ask GitHub where it was built:

```bash
gh attestation verify zetachat_v0.9.0_linux_amd64.zip --repo SaiArnav/ZetaChat
```

## Updates

Once a day ZetaChat asks GitHub whether there is a new version, and says so in one line. Press `ctrl+y` to see what is new,
then choose **Update and restart**, **Later** or **Skip this version**. Nothing is downloaded before you choose. The
download is taken only from GitHub and only with the signature of ZetaChat's makers; if anything is wrong with it, your
version stays as it is. To turn the question off: Settings, About, "Look for updates".

If a new version ends within 20 seconds, the next start asks whether to go back. If it does not start at all, or the power
went off in the middle of an update, rename `ZetaChat.exe.old` (`zetachat.old`) in the same folder back by hand.

## Build it yourself

You need [Go](https://go.dev/dl/) 1.26.12 or newer; an older one from 1.21 on fetches that by itself. A copy built this way
does not look for updates; use `git pull` and build again. In the ZetaChat folder:

macOS and Linux:

```bash
go build -o zetachat ./cmd/zetachat
```

```bash
./zetachat
```

Windows: double-click `ZetaChat.bat`. It builds `ZetaChat.exe` the first time and starts it. In a terminal:

```bash
go build -o ZetaChat.exe ./cmd/zetachat
```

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

Press `4`, choose a name and switch it on. Until then ZetaChat opens nothing to your network. While it is on, everybody on
the same network can see that name and that you use ZetaChat; ctrl+k, "Turn Local off" ends that. People who run ZetaChat on the same Wi-Fi or hotspot appear by themselves, with no internet and no
account. Messages and files (up to 1 GB) are encrypted between the two computers. A file that was interrupted goes
on where it stopped. `r` looks again.

A file from somebody you never wrote to waits for your yes: open the chat and click the question, or press ctrl+k. Nothing is
stored before that.

**Who is it really?** In Local anybody can call themselves anything, so new people show "not checked". Open the chat, press
ctrl+k and "Compare the safety code": if both of you see the same number, mark it as checked. Compare it face to face or by
phone, not in the chat.

Both sides need ZetaChat 0.9.0 or newer: older copies show up, but cannot exchange messages with it.

If nobody appears: office and campus Wi-Fi often keeps devices apart, and so do VPNs; a phone hotspot helps.
Allow ZetaChat on **private** networks when Windows Firewall asks, and local network access on macOS.

## Discord

Discord forbids apps that run your own account, and may close it. ZetaChat therefore connects only a **bot**, which
has its own name. It sees the servers it was added to and what people write to it. It **never** sees your friends, your own
direct messages or your other servers, so it is useful mainly for servers where you, or an admin you know, can add it.
[docs/discord.md](docs/discord.md) has the rules and their sources.

Press `5`, then:

1. Open https://discord.com/developers/applications and press New Application.
2. On its page Bot, switch on Message Content, Server Members and Presence.
3. Press Reset Token there and paste the token into ZetaChat.
4. ZetaChat shows a link. Open it in a browser and pick a server (you need the right "Manage Server" there).

Each server is a folder of its channels and threads: `u` in the chat list goes through them.

## Keys

`?` shows all of them, ctrl+k finds any command by name, and the mouse works everywhere.

| Key | What it does |
|---|---|
| `1` to `5`, arrows, enter | open Inbox, Telegram, WhatsApp, Local, Discord |
| tab | chat list or message box |
| enter, alt+enter | send, new line |
| up, in an empty message box | pick a message; then `r` reply, `+` react, `o` open, `s` save, `S` save in another folder, `x` stop a download, `c` copy, `f` forward, `e` edit, `d` delete |
| ctrl+f | search all messages on this computer, and on Telegram and Discord themselves |
| ctrl+o, or drop a file on the window | send a file or photo |
| ctrl+t, or `:tada:` while writing | any emoji; tab completes a code that you began |
| ctrl+r | record a voice message, up to the next ctrl+r. Needs the free program `ffmpeg`: `winget install ffmpeg`, `brew install ffmpeg` or `sudo apt install ffmpeg` |
| `u`, `/`, `P` in the chat list | unread or groups only, find a chat, show the profile photo |
| ctrl+b, ctrl+p | hide or show the chats, the details; the chat gets the room |
| `,` | settings |
| ctrl+g, ctrl+c | home, quit |

In an open photo: `+` and `-` zoom, arrows move, `0` fits, `n` and `p` next and previous, `s` or `S` save, `o` opens it
in another program. Programs and scripts that someone sends are only ever saved, never started.

In the message box: `/theme`, `/theme ledger light`, `/pet poke`, `/settings`, `/search word`, `/help`.

Messages written while offline wait, also through a restart, and go out once when the connection is back.

## Looks

Aurora, Ledger and Frame, each dark and light, and two special ones, Sukuna and Gojo. All of them have the same layout, so
nothing moves when you change it. Pinch the crab lives on the message box: it brings new messages, puts on sunglasses when
you send one, sleeps when nothing happens and cries without a connection.

**Sukuna** and **Gojo** bring a figure in place of the crab and a moving scene behind everything: a dark shrine with fire, or
deep space with stars and rings. While you type, the figure opens its domain, step by step; when you stop, it calms down.
The drawings are ZetaChat's own.

To see a picture of your own as the figure, put it here (`.png` or `.gif`; the program never sends it anywhere):

| Theme | File on Windows | elsewhere |
|---|---|---|
| Sukuna | `C:\Users\YOU\.zetachat\sukuna.png` or `sukuna.gif` | `~/.zetachat/sukuna.png` |
| Gojo | `C:\Users\YOU\.zetachat\gojo.png` or `gojo.gif` | `~/.zetachat/gojo.png` |

Best: 480 x 480 pixels, upright, with a transparent background. ZetaChat takes it within a few seconds, also a new one.

Settings, Animation has three steps: **full**, **reduced** (a still scene, the figure answers only to what you do) and **off**.
Everything stands still by itself while you scroll, while a window is open over the chat and while ZetaChat is not in front.
If "Animation effects" are off in Windows, ZetaChat begins with reduced.

![Aurora, Frame and Ledger, light and dark](docs/images/themes.png)

![Sukuna and Gojo, while typing](docs/images/domains.png)

## Photos

Photos are sharp in terminals that can show pictures, such as Windows Terminal 1.22 or newer, iTerm2, WezTerm, Kitty,
foot and xterm with sixel (so far seen only in xterm). Elsewhere, and inside tmux or screen, ZetaChat draws them with coloured blocks, which
is coarse; `o` in the photo opens the original. To choose yourself, set `ZETACHAT_GRAPHICS` to `sixel`, `kitty`, `iterm2`
or `blocks`. The setting "Photos inside chats" turns the small ones off. Video posters need `ffmpeg`.

A video (or a sticker that is one) from somebody you never wrote to gets a picture of its own only after you open it: such
files are the favourite way to attack a computer. "Previews of videos" turns those pictures off for everybody.

Stickers that move do so three times when they come into view and again when you choose them. The video kind (WebM, on
Telegram) needs `ffmpeg`; without it such a sticker is a still picture.

Profile photos come from each service. Whoever has none, or hides it from you, keeps coloured initials. You change
your own in the settings.

## Your name, photo and privacy

Press `,` and open Profile or Privacy, then the service. ZetaChat changes them at the service itself, so your phone and
your contacts see the change too.

| | Name | About | Photo | Who sees or reaches you |
|---|---|---|---|---|
| WhatsApp | yes | yes | yes | last seen, online, photo, about, read receipts, groups, calls |
| Telegram | first, last, username | yes | yes | last seen, photo, about, number, forwards, calls, groups |
| Local | yes | | yes | |
| Discord | the bot's | the bot's | the bot's | |

Lists of exceptions ("everyone except…") stay as you made them on the phone. The phone number, two-step verification and
deleting an account can only be changed on the phone. This was tested with pretend services, not yet with real accounts.

## Where things are kept

Everything is in the folder `.zetachat` in your home folder, and readable only by you:

| File | What |
|---|---|
| `whatsapp.db`, `sessions/telegram.json` | your sign-ins. **Never share these** |
| `keys.sealed` | the Telegram keys and the Discord bot's token, encrypted |
| `.env` | settings by hand. Keys that you put here move to `keys.sealed`. Where the system has no keyring they stay here: **never share it** |
| `cache.db` | chats and messages |
| `faces` | profile photos |
| `settings.json` | settings |
| `update.json` | when ZetaChat last asked for a new version, and which one you skipped |
| `local-people.json` | the keys of people you wrote with in Local, and whom you compared the safety code with |
| `zetachat.log` | technical log, without numbers, addresses, keys or file names. To show it to somebody, use Settings, Storage, "Save a log for support": you read the text before it is saved, and nothing is sent |

Windows encrypts the Telegram sign-in, the keys and the Local identity for your account; on a Mac and on Linux the key for
them is in the Keychain or keyring. `whatsapp.db` and `cache.db` are **not encrypted yet**, so turn on BitLocker, FileVault
or LUKS. On a new computer, or after the keyring was reset, link Telegram again and enter the token again.

To sign out, use ctrl+k, "Unlink WhatsApp", "Unlink Telegram" or "Unlink Discord" (which forgets the token).

`WHATSAPP_ENABLED=0` and `LOCAL_ENABLED=0` in `.env` turn a service off for good, and `LOCAL_NAME` sets the name
others see in Local. Keys and tokens count only in this file (or in one next to the program), not in a `.env` of the
folder you happen to start ZetaChat in.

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
tui/            the interface: canvas, themes, screens, crab
adapters/       telegram (gotd/td), whatsapp (whatsmeow), discord (discordgo), local, demo
core/           types shared by all services
internal/       pictures in the terminal, badges, media, notifications, a terminal for tests
storage/        SQLite: chats, messages, waiting messages
outbox/         sends waiting messages, in order and once
settings/       settings.json
```

## Security

[SECURITY.md](SECURITY.md) says what ZetaChat protects and what it does not. Found a weakness? Please use **Report a
vulnerability** on https://github.com/SaiArnav/ZetaChat/security, not a public issue, and leave out real messages, numbers
and tokens.

## Privacy, terms, becoming official

[Privacy policy](PRIVACY.md), [terms](TERMS.md), [security](SECURITY.md). WhatsApp does not allow unofficial apps for personal
accounts and may block one that uses them; linking is your own decision. [docs/official.md](docs/official.md) says what each
service allows and which steps lead there.

## License

[MIT](LICENSE)
