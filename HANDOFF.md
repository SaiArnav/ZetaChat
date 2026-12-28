# Handoff

Branch `claude/great-bell-g5q51j`. `main` is untouched, there is no pull request.

## Run

Needs Go 1.27 or later, no C compiler.

    go build -o zetachat ./cmd/zetachat
    ./zetachat            # the real thing
    ./zetachat --demo     # made-up chats, no account

On Windows build `zetachat.exe` instead: `go build -o zetachat.exe ./cmd/zetachat`.

Link WhatsApp: press `3` on the home screen, then on the phone: WhatsApp, Linked
devices, Link a device, scan. The code needs a window of about 110 x 36, or 80 x 41;
in a smaller one the screen says so.

Everything is kept in `~/.zetachat` (folder readable by you only): `whatsapp.db` is the
WhatsApp session, `cache.db` the chats and messages, `zetachat.log` the log.
Never commit or share these: whoever has `whatsapp.db` can read and write as you. To force a fresh link, unlink the device on the phone.

## State of the WhatsApp slice

| Part | State |
|---|---|
| Link screen | A real WhatsApp code appears, reads back correctly from the screen with a standard QR reader, renews itself, and a second visit brings a new one. Expiry and errors tested with a pretend service. **Scanning it with a phone is not tested** |
| Session kept over a restart | Tested: a stored device is found again with the same keys, files are 0600. **Not tested with a real account** |
| Chat list, history, live receive, text reply | Built and tested with a pretend service and with recorded event types. **Not tested with real WhatsApp** |

### Daily use (stage 1)

Built and tested with pretend services. **None of it is tested with a real account.**

| Part | How |
|---|---|
| Reconnect after a drop | By itself; messages wait and go out once. If WhatsApp refuses, it tries again after a minute. `r` in the list tries at once |
| Unlink | ctrl+k, "Unlink WhatsApp"; keep or delete its chats here. Unlinking on the phone is noticed too |
| Typing, read receipts | Both ways, only while the chat is on screen and the window has focus |
| Notifications | Windows, macOS, Linux; not for muted chats, quiet hours or the chat you are looking at. Tested up to the command that is run, **not seen on a real desktop** |
| Search | ctrl+f, all messages stored on this computer, enter jumps to the message |
| Photos, voice, documents | up to pick a message, `o` opens, `s` saves. Photos show in the terminal, voice opens in the system's player. File types that could run something are only saved |
| Sending files | ctrl+o browses, or drop a file on the window. ctrl+r records a voice message (needs `ffmpeg`; tested with a tone, **not with a microphone**) |
| React, edit, delete, forward, copy | up to pick a message, enter shows what is possible |

Everything after the scan needs the owner's phone, and is left to the live check below so
that the session stays on the owner's own computer. No account was ever linked in the cloud.

### Telegram (stage 2)

Press `2`. Telegram needs an API ID and hash once, from https://my.telegram.org/apps; the app asks for
them, checks them and keeps them in `~/.zetachat/.env` (0600). Then phone number, code and, if set, the
two-step password. The session is `~/.zetachat/sessions/telegram.json`, so a restart does not ask again.
Without internet at the start it keeps trying every 20 seconds.

Sign-in, wrong answers, chat list, history, live receive, reply and restart are tested with a pretend
service. **Nothing here is tested with the real Telegram.**

### Settings (stage 3)

The first start asks for a look and a penguin (Pebble is preselected), once. Later: `,` for settings,
`?` for all keys, ctrl+k for commands, or `/theme ledger light`, `/pet ziggy`, `/settings`, `/search word`,
`/help` in the message box. The theme and penguin pickers show each choice live; esc puts the old one back.
Everything is kept in `~/.zetachat/settings.json`. Keys can be changed there, not yet in the app.

## Session files and git

Session files live in `~/.zetachat`, outside the checkout. In case a copy ends up in the
checkout, `.gitignore` covers `*.db` with its `-wal`, `-shm` and `-journal` files,
`sessions/`, `telegram.json`, `.zetachat/`, `*.log`, `.env` and `settings.json`. Checked on
2026-12-28: none of these is tracked, and none was ever committed on any branch.

## Live check, on your own computer

1. Run it, press `3`, scan. Expect "WhatsApp is linked" and chats arriving within a minute or so.
2. Open a chat. History comes from the phone; older messages appear a little after opening.
3. Have someone write to you; it should appear by itself. Type a reply and press enter; expect ticks.
4. Quit with ctrl+c and start again. Press `3`: chats must show at once, with no code.

If something fails, note what the screen says and look in `~/.zetachat/zetachat.log`.
Read the log before sharing it; it can contain phone numbers.

## Known gaps

- The checks from the 38 removed old-interface tests are only partly carried over
  (home cards, counts, frame sizes, QR code, retry, no doubled messages are). To compare:
  `git show 5cbc409:tui/<file>_test.go`.
- README, launchers and CI still describe the old version.
- Idle CPU is about 1.2% of one core. Accepted for now.

## Next step

1. Do the live check above and fix what it shows.
2. The same for Telegram: press `2`, sign in, read, reply, restart.
3. The rest of the old test checks, then the plan from task T12 on:
   `docs/superpowers/plans/2026-12-28-zetachat-complete.md`.

## Checks

    go vet ./... && go test ./...

Pictures of real frames: `ZETA_SHOTS=/some/folder go test ./tui -run Shots`
