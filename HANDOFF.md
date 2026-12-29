# Handoff

All work goes straight to `main`: small commits, tests first, no force-push, no pull request.

## Checklist (resume here)

Rules: do the phases in order, push after every green step, fix red CI before anything else, update
this list in the same commit. Never link a real account in the cloud, never commit personal data.
Labels: **live** = seen by the owner with a real account; **fakes** = only tested with pretend
services; **broken** = known not to work. Commit hashes are in `git log --oneline`; a step's subject
starts with its number.

| Step | State |
|---|---|
| 1.1 Sharp pictures: sixel, Kitty, iTerm2, finer blocks; viewer with zoom, pan, next, previous | done, fakes + sixel seen in a real xterm; Windows Terminal not seen (`20aee46`) |
| 1.2 Downloads (`tui/transfer.go`): progress, `x` stops, `o` tries again, `S` saves in a chosen folder, plain errors, log lines without addresses | done, fakes (`82b93d5`) |
| 1.3 Telegram reads an expired reference again once; WhatsApp asks the phone to upload again (`download`, `askPhone`); Local sends files up to 1 GB in checked parts and goes on where it stopped (`adapters/local/file.go`); progress while sending (Telegram, Local) | done, fakes; both computers need this version for big Local files (`10f8fd4`) |
| 1.4 Pictures inside chats (`tui/preview.go`): the full file if it is here, else a small one from the service (`core.Previewer`, up to 5 MB, never bothers the phone); video posters; setting "Photos inside chats" | done, fakes + seen in xterm (`db21d08`) |
| 1.5 Photos are sent as photos, with captions: audit found that right; fixed: photos held sideways are upright (`internal/media/exif.go`), WhatsApp photos go out without the place and other camera data, transparent pictures get a white background | done, fakes; a look at the receiving phone is still needed (`b2ecf36`) |
| 2.1a Profile photos in the interface (`tui/face.go`): list, chat header, details, senders in groups, members, search, commands; `P` or a click opens the full photo; kept in `~/.zetachat/faces`, checked once a day or when the service reports a change | done (`780be92`), fakes + demo seen in xterm |
| 2.1b Profile photos from the services: `avatar.go` in the WhatsApp (asks 8 per second at most, rests 2 minutes after "too many"), Telegram and Local adapters; Local people choose theirs under Settings, "My photo in Local" | done (`2a91daa`), fakes; no real account or second computer yet |
| 2.2 Emoji: `internal/emoji` (1923 emoji from emojibase-data 18, MIT; `gen.go` rebuilds the file), picker in `tui/emoji.go` for reactions (`+`) and writing (`ctrl+t`), search, categories, recent, skin tones, `:code:` and tab; Telegram offers only what the chat takes (`core.ReactionLimiter`) | done (`04ba4e9`), fakes + demo seen in xterm |
| 3.0 Telegram audit: already there: linking, text and media both ways, reply, edit, delete, forward, typing, read ticks, online, groups, outbox, unlink. Gaps: 3.1 to 3.4 | done |
| 3.1 Whole history (`tui/history.go`, `storage/pages.go`): scrolling up reads older messages, places where messages are missing are marked and filled; ctrl+f also searches Telegram itself and jumps to any result (`core.ServerHistory`) | done (`e146584`), fakes |
| 3.2 Archived chats and Telegram folders in the list (`tui/folders.go`, `core.FolderSource`): `u`, a click on More, or ctrl+k | done (`8e3b3b5`), fakes |
| 3.3 Stickers (WebP, 512 by 512, without text) are sent as stickers on Telegram and WhatsApp; GIFs are named; "last seen recently"; answers show what they are about and lead there | done (`33cc813`), fakes |
| 4.0 WhatsApp audit: already there: linking with a fresh code, reconnect, history sync, names and LIDs, all media as the right type, reply, reactions, edit, delete, forward, typing, read receipts, online, groups and admins, search, notifications, outbox, unlink. Gaps: 4.1 | done |
| 4.1 Older messages come from the phone while scrolling (`adapters/whatsapp/history.go`), with a clear message when it does not answer; what is sent to a chat with disappearing messages disappears too (it did not); stickers (with 3.3), animated stickers and newer polls are shown; archive (with 3.2) | done, fakes |
| 5 Discord: research note, bot setup, adapter | not started (docs site blocked in the cloud so far) |

Seen **live** by the owner on Windows, 2026-12-29: WhatsApp linking, chat list, history, unread, reactions.
Reported **broken** then: Telegram and Local photos do not open. One Local cause found and fixed in 1.2: after a
photo was sent, the adapter's old path came back and the photo no longer opened. Telegram's cause is not
known; the message on screen now stays with the photo and the log (`~/.zetachat/zetachat.log`, lines with
`download:`) has the reason.

### How pictures work

`internal/graphics` asks the terminal what it can show before Bubble Tea starts, then sits between
Bubble Tea and the terminal. Pictures are cut into strips of one text row; a line carries a tag per
strip and the writer swaps tags for picture data. `tui/pics.go` prepares pictures in the background,
`Canvas.place` puts them on screen. Blocks are always drawn underneath, so a picture that is not
ready or half covered falls back row by row. Inside tmux, screen and zellij only blocks are used.
`ZETACHAT_GRAPHICS=sixel|kitty|iterm2|blocks` overrules the detection; the log says what was chosen.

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

What stays out, and why:

- WhatsApp keeps no messages on its servers. Search covers what is on this computer; older messages come from the phone,
  50 at a time, and only while it is online.
- Calls, channels, status updates and voting in polls: polls show, the rest does not. The library has parts for channels and
  votes, so those two can be added; calls it cannot answer.
- A GIF file is sent as a file: WhatsApp takes GIFs only as video, and making one needs a video encoder.
- Disappearing messages stay on this computer after they are gone from the phones.
- "Last seen" shows only if both people allow it, as on the phone.

### Telegram (stage 2)

Press `2`. Telegram needs an API ID and hash once, from https://my.telegram.org/apps; the app asks for
them, checks them and keeps them in `~/.zetachat/.env` (0600). Then phone number, code and, if set, the
two-step password. The session is `~/.zetachat/sessions/telegram.json`, so a restart does not ask again.
Without internet at the start it keeps trying every 20 seconds.

Sign-in, wrong answers, chat list, history, live receive, reply and restart are tested with a pretend
service. **Nothing here is tested with the real Telegram.**

What stays out, and why:

- Secret chats: the library (gotd) has no part for them, and they live on one device only. Calls: no library for a terminal.
- Premium's own emoji are pictures without a character. As reactions they show as ✨.
- Moving stickers (TGS, WebM) show as a still picture. Moving WebP files go out as files, since Telegram has its own format.
- The list holds the newest 500 chats and 100 archived ones; folders are made of those. Search and history reach everything.
- After a long time offline Telegram may say "too much to list". Then the chats are read again: nothing is lost, but there is no
  notification for each message.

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

## Old checks, speed, Windows (stage 4)

- All that the 38 removed tests checked is checked again, in `tui/carried_test.go` and the older test
  files. This found three faults, now fixed: `r` did nothing on the home screen, a chat without a name
  showed its number twice, and the penguin was missing on two small home screens.
- Idle CPU at 120x35, sample data, 30 s: home 0.8%, chat 0.9%, without the penguin 0.6% of one core.
- The Windows build is made and checked with `go vet` from Linux. **It was never started on Windows.**
  CI runs the tests on Windows and Linux, but only on main and pull requests, so not yet for this branch.

## Known gaps

- Seen with a real account (WhatsApp, Windows, by the owner): linking, chat list, history, unread, reactions. Everything else was
  tested with pretend services only; no two computers, real desktop notifications or microphone yet.
- From the original wish list, not built: group member tools, app lock, chat export, link previews,
  update check, several accounts, emoji and @name completion, changing keys inside the app, download packages.

## Next step

1. Do the live check above and fix what it shows.
2. The same for Telegram: press `2`, sign in, read, reply, restart.
3. Start it once on Windows and once on macOS.

## Checks

    go vet ./... && go test ./...

Pictures of real frames: `ZETA_SHOTS=/some/folder go test ./tui -run Shots`
