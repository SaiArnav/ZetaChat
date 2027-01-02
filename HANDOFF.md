# Handoff

Current work: branch `feat/security-updater` only, `main` untouched until the owner says so. Small commits, tests first,
no force-push, no pull request, no tag.

## Security for the public release, and the updater (current)

Findings: [SECURITY-AUDIT.md](SECURITY-AUDIT.md). Plan, approved 2027-01-02: [PLAN-security-updater.md](PLAN-security-updater.md).
The next open box is where to go on. Labels: **live** = seen with a real account or computer, **tests** = only with
pretend services and made-up files, **untested live** = nobody has tried the part that needs a real system.

| Step | Finding | State |
|---|---|---|
| 1 | 1 sticker crash | done, tests |
| 2 | 2 wrong ending opened | done, tests. What Windows opens: untested live |
| 3 | 3 disk filling in Local | done, tests (`adapters/local/offer.go`, `tui/offer.go`). Two real computers: untested live |
| 4 | 9 old Go, 26 CI | done: Go 1.26.12, `gorilla/websocket` 1.5.3 (GitHub alert 1), CI on `feat/**` with `govulncheck`, actions pinned to commits, read only |
| 5 | 8 huge pictures | done, tests (`internal/media/large.go`). Received: 40 megapixels, 160 MB unpacked, 100 scans, one large one at a time; own pictures as before |
| 6 | 10, 25 downloads without an end | done, tests with fakes (`internal/media/capped.go`). WhatsApp and Discord: 5 MB unasked, else the announced size plus 1 MB. Real servers: untested live |
| 7 | 12 foreign `.env` | done, tests. Keys in the folder one starts in are passed over, with a notice |
| 8 | 4 vanished room messages | done, tests (`adapters/local/repeat_test.go`) |
| 9 | 5 flooding in Local | done, tests (`adapters/local/limits.go`): text 64 KB, quote 1 KB, dates 5 minutes ahead, 200 strangers nearby and 200 who wrote within a week; who only walks past is forgotten |
| 10 | 7 Local on by itself | done, tests (`tui/local.go`). Who used Local before keeps it on |
| 11 | 6 who is it? | done, tests (`adapters/local/people.go`, `tui/safety.go`). Two real screens side by side: untested live |
| 12 | 11 ffmpeg | done, tests with a real ffmpeg (`mayPlay` in `tui/preview.go`). In a group it counts that you wrote there, not to whom |
| 13 | 14 log | done, tests (`internal/applog`, `tui/report.go`). A name with spaces and no quotes around it can leave a word behind, so the text is shown before it is saved |
| 14 | 13 sign-ins on disk, first step | done, tests (`internal/vault`): Windows with real DPAPI only in CI, Mac Keychain and your real Telegram session untested. WhatsApp later |
| 15 | 23 one key for both directions, 24 IPv6 addresses | done, tests (`adapters/local/wire.go`). Breaks with older versions, both sides say so; two real computers: untested live |
| 16 | 17 `--json`, 18 parts of a character, 19 clipboard | done, tests (`internal/safe`). A copied text keeps line breaks inside it, not at its end |
| 17 | 20 notification text, 21 arguments, 22 mark on the Mac | done, tests; the two Mac parts ran on a real Mac in CI (green), a notification on a real screen: untested live. Linux: documented |
| 18 | 28 settings that do nothing | done, tests. `TestPIN` went with the PIN, as planned; `check_updates` gets its job in step 21 |
| 19 | 16 updater: look, download, check | done, tests with a pretend GitHub (`internal/update`). Against the real GitHub: untested, there is no release yet. **Needs your public key** in `internal/update/keys.go` |
| 20 | 16 updater: swap, restart, way back | done, tests with a real program that replaces itself (Linux here; real Windows and Mac in CI, green). Your Windows Terminal and virus scanner: untested live |
| 20b | two red tests on Windows in CI | fixed: a database in use could not be deleted, and a long folder hid the name of a saved log |
| 21 | 16 notice, dialog, settings, going back | done, tests. **Verified live here on Linux** with the real program: "Updated to", the question after a crash, going back, and "Look now" against the real GitHub (no release yet). The whole update through the dialog was **run here on Linux** with two real builds, a throwaway key and a pretend GitHub: download, check, swap, restart, "Updated to 0.9.1" |
| 21b | two tests too strict for a slow or Windows computer | fixed. The Windows folder itself was right: only your account and the system are named (CI log). A job for the Mac parts was missing and is added |
| 22 | 16 releases: tool, workflow, CHANGELOG | done, tests (`cmd/release`: what it packs and signs is accepted by the updater; two builds are the same). The workflow itself has **never run**: it needs a tag, your key and the `release` environment |

### What is verified how

| | |
|---|---|
| **Live with a real account** | nothing of this work. From before: linking WhatsApp, chats, history, unread counts, reactions, on Windows, 2026-12-29 |
| **Live on a real system, without accounts** | Linux, here: keys in a real GNOME keyring; the whole update with two real builds, a throwaway key and a pretend GitHub; "Updated to"; going back after an early end; asking the real GitHub, which has no release yet |
| **Real Windows or Mac in CI, no person watching** | Windows: DPAPI, the folder's rights, a program replacing itself. Mac: reading the notification text, the quarantine mark, a program replacing itself |
| **Tests with made-up files and services only** | everything else in the table |
| **Untested live** | Telegram with the encrypted session; Discord; Local between two computers (file question, safety code, new format); the Mac's Keychain; notifications on a real screen; the update in Windows Terminal, with SmartScreen and a virus scanner; the release workflow |

### Left open

- **13, second step (medium):** the WhatsApp session and the saved chats are not encrypted on disk. A job of its own after the
  first release; the README and SECURITY.md say so.
- **15, 27 (medium, low):** switches on GitHub that only the owner has: Part 6 of the plan.
- **11 (medium), the rest:** ffmpeg still runs with the user's rights, now only for people one has written to.
- **21 (low), the rest:** on Linux `notify-send` takes the text as an argument; documented.
- **22 on Linux:** there is no such mark.
- No signature of Windows or Apple; SignPath after the first release.

**Next:** the owner's yes for `main`. Then keys, tag and release as in [docs/releasing.md](docs/releasing.md).
| 23 | README, releasing, HANDOFF | done ([docs/releasing.md](docs/releasing.md)): install, updates, security notes, reporting, release steps, trying the updater on Windows |
| 24 | **new, medium**: a WebP of 41 bytes kept the processor busy for 10 seconds, at the largest allowed size over a minute | found by the new CI job that damages pictures, fixed, test first. WebP is read into memory before it is unpacked; 0.4 seconds now |

## Bugs, speed, two domains, security, the official route

Design: `docs/superpowers/specs/2026-12-31-domains-and-speed-design.md`.
The next open box is where to go on.

- [x] Baseline at 150x45, and only changed cells are sent (`internal/graphics/cells.go`)
- [x] Names in full (the greeting took the first word, cards cut at 17 columns);
  the exact cause of a failed download on the screen; Telegram files: one
  question for a small file, a new connection when the one to the file's data
  centre fails, no endless wait. Tested with fakes. The owner's photo failure
  itself was never seen here; these are the causes found by reading the library
- [x] Moving stickers (`internal/media/clip.go`, `tui/moving.go`): WebP, GIF, PNG
  and Lottie need nothing, WebM needs ffmpeg. Three rounds, again when chosen.
  Tested with fakes
- [x] Animation full/reduced/off, still while typing and scrolling (`tui/domain.go`)
- [x] Sukuna and Gojo: own art (`internal/figure`), background, figure, typing
  opens the domain, own photo at `~/.zetachat/sukuna.png` or `gojo.png`
- [x] The two domains: looked at in xterm with pictures and as blocks, with an own PNG and GIF in the slot
- [x] Bug hunt: random runs (`tui/monkey_test.go`) through every screen, theme, service and size, with bursts, offline and
  online, disappearing messages, changed animation; the glass (`tui/glass_test.go`) with and without pictures; race detector
- [x] Security audit, all tested with fakes: rights of files; damaged files; marks on downloads; strangers in
  Local; log without numbers and tokens (`internal/applog`); keys not handed to other programs; updated libraries
  (`govulncheck` finds none); history searched for keys, numbers, sessions: none
- [x] Telegram's terms: sponsored messages (`adapters/telegram/ads.go`, `tui/ad.go`), media that open once,
  disappearing messages (`storage/files.go`), typing always told. Tested with fakes
- [x] Official route: `docs/official.md`, `docs/listing.md`, `PRIVACY.md`, `TERMS.md`, `SECURITY.md`
- [x] Review of the whole diff (`3de267a..0a571cb`): 20 findings, all fixed with a test first
- [x] Numbers, 150 by 45, sample chats, measured in this order: before, after. "Data" is what the terminal has to draw,
  the part that made Sukuna slow on Windows; Windows itself was not measured

  | | Aurora | Sukuna | Gojo |
  |---|---|---|---|
  | CPU, start page at rest | 0.8, 1.0 % | 3.0, 2.8 % | 3.2 % |
  | CPU, chat at rest; after 20 s | 1.3, 1.8 % | 2.8, 1.6 % | 1.5 % |
  | CPU, typing | 5.9, 5.3 % | 6.8, 8.5 % | 9.1 % |
  | CPU, not in front | 0.6, 1.2 % | 0.4, 0.8 % | 0.8 % |
  | Data, chat at rest | 5, 4 KB/s | 111, 29 KB/s | 25 KB/s |
  | Data, scrolling | 105, 19 KB/s | 137, 34 KB/s | 31 KB/s |
  | Key to screen, typing (95 %) | 16, 18 ms | 28, 10 ms | 19 ms |
  | Key to screen, scrolling (95 %) | 33, 13 ms | 79, 18 ms | 19 ms |
  | Memory | 34, 35 MB | 34, 42 MB | 42 MB |

## One layout, the cursed theme, a crab, settings like on a phone

Design: `docs/superpowers/specs/2026-12-31-one-layout-cursed-theme-design.md`.
Labels as below. The next open box is where to go on.

- [x] The app stopped while the theme changed, the screen half old and half
  new. Tested with fakes: a terminal that stops reading blocked `Screen.Write`,
  and with it every key. Now the Screen has a writer of its own (`Start`), only
  the newest frame is drawn, and only the panes of a row that changed are sent.
  Writes over half a second are in the log (`pictures: the terminal took`).
- [x] Pictures beside settings and other popups stay sharp; nothing fades.
- [x] One layout for all themes (`tui/skin.go`), `TestThemesMoveNothing`
- [x] `ctrl+b` closes and opens the chats, `ctrl+p` the details, remembered; the
  message box has 3 rows and grows to 8
- [x] Small round signs in place of `wa tg lan dc`
- [x] Pinch the crab (`tui/crab.go`) in place of the penguins, a sharp picture
  where the terminal shows them
- [x] The ZetaChat mark (`internal/badge/mark.go`), preview sent to the owner
- [x] The Sukuna theme (`tui/fire.go`): fire on every edge, 6 frames a second of
  at most 21 KB at 150x45, no photo sent again (`TestFireIsCheap`). Own art;
  the figure itself is not drawn
- [x] Settings in sections (`tui/options.go`); name, about, photo and privacy at
  the services (`core/self.go`, `self.go` in each adapter). Tested with fakes.
  Unsure until seen live: WhatsApp's own photo (sent without a target, as
  WhatsApp Web does) and whether the phone takes the new name at once
- [x] Look at every screen in every theme, long random test, review of the diff

## Phase of 2026-12-31: stuck picture, round logos, hard testing

Labels: Verified live = seen with a real account; Tested with fakes = tests
and a real terminal with pretend services; Known broken.

### 1. The stuck picture (`4774c36`)

- [x] Root cause, tested with fakes: Bubble Tea measured some rows as narrower
  than Windows Terminal does (`1️⃣` with a newer emoji such as `🫩` in one
  message). The row wrapped, the page scrolled, a message covered the header,
  and Bubble Tea never repaired rows that it thought unchanged. Not seen on the
  owner's computer yet, so another trigger is possible; these ways to the same
  picture are closed too: a window that gets smaller while a frame is on its
  way, and PowerShell/ffmpeg writing to our console on Windows.
- [x] Fix: `internal/graphics/frame.go` alone draws. Rows have absolute places,
  no wrapping, no line feeds; each picture has an owner and is in the log
  (`pictures:` lines). `internal/vt` is a terminal for tests that behaves like
  Windows Terminal; `TestNothingStaysOnTheGlass` plays random sequences on it.
- [x] Widths of new emoji, joined Hindi letters and their vowel signs.
- [ ] Look at it live on Windows.

### 2. Round logos (`7d51713`)

- [x] `internal/badge` draws them (own vector shapes, four times supersampled,
  clear corners); `tui/logo.go` places them: 12x6 cells on home cards and
  linking, 8x4 in details and low cards, 6x3 on the rail, 4x2 in the chat
  header. Without pictures: a disc of quarter blocks with the glyph from four
  rows up, below that the initial. Names stay beside them, also with unread
  messages. Seen in a real xterm with sixel and with blocks.
- [x] People without a photo are round too; a script that the built-in font
  lacks (Hindi, Arabic) gets the disc made of blocks.
- [x] "Unofficial client" note in README and `ctrl+k`, About ZetaChat.
- [x] Long account names on the home cards end in "…" and stay in one piece.

### 3. Hard testing

All tested with fakes; commits `9ff7f2d`, `8863ef6`, `4bb7f53`, `6b5a83d` and the one after it.

- [x] Names instead of internal numbers, polls with answers, moving stickers as
  a still picture, typing and notices end on time, line breaks in names.
- [x] The place while reading further up, transparent stickers on their bubble.
- [x] Errors in plain words everywhere; downloads that take too long, and files
  that arrive but cannot be shown, are in the log too (`download:`).
- [x] `tui/stress_test.go`: late pictures in any order, bursts, 10,000 events and
  200 window sizes. `tui/golden_test.go`: 12 golden screens. `tui/audit_test.go`:
  the rest of the list. CI: race detector on Linux, skipped tests are listed.
- [ ] Look at it live on Windows: stickers, photos, the reason with a Telegram
  photo that does not open.
- [ ] Known: Arabic
  and Hebrew are put in order by the terminal, not by ZetaChat.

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
| 2.1b Profile photos from the services: `avatar.go` in the WhatsApp (asks 8 per second at most, rests 2 minutes after "too many"), Telegram and Local adapters; Local people choose theirs under Settings, Profile, Local | done (`2a91daa`), fakes; no real account or second computer yet |
| 2.2 Emoji: `internal/emoji` (1923 emoji from emojibase-data 18, MIT; `gen.go` rebuilds the file), picker in `tui/emoji.go` for reactions (`+`) and writing (`ctrl+t`), search, categories, recent, skin tones, `:code:` and tab; Telegram offers only what the chat takes (`core.ReactionLimiter`) | done (`04ba4e9`), fakes + demo seen in xterm |
| 3.0 Telegram audit: already there: linking, text and media both ways, reply, edit, delete, forward, typing, read ticks, online, groups, outbox, unlink. Gaps: 3.1 to 3.4 | done |
| 3.1 Whole history (`tui/history.go`, `storage/pages.go`): scrolling up reads older messages, places where messages are missing are marked and filled; ctrl+f also searches Telegram itself and jumps to any result (`core.ServerHistory`) | done (`e146584`), fakes |
| 3.2 Archived chats and Telegram folders in the list (`tui/folders.go`, `core.FolderSource`): `u`, a click on More, or ctrl+k | done (`8e3b3b5`), fakes |
| 3.3 Stickers (WebP, 512 by 512, without text) are sent as stickers on Telegram and WhatsApp; GIFs are named; "last seen recently"; answers show what they are about and lead there | done (`33cc813`), fakes |
| 4.0 WhatsApp audit: already there: linking with a fresh code, reconnect, history sync, names and LIDs, all media as the right type, reply, reactions, edit, delete, forward, typing, read receipts, online, groups and admins, search, notifications, outbox, unlink. Gaps: 4.1 | done |
| 4.1 Older messages come from the phone while scrolling (`adapters/whatsapp/history.go`), with a clear message when it does not answer; what is sent to a chat with disappearing messages disappears too (it did not); stickers (with 3.3), animated stickers and newer polls are shown; archive (with 3.2) | done (`a48f869`), fakes |
| 5.1 Discord: research note (`docs/discord.md`), bot set-up in the app, adapter (`adapters/discord`, discordgo): servers as folders, channels, threads, direct messages to the bot, history, search, files, reactions, reply, edit, delete, forward, typing, faces, members, presence | done, fakes: a pretend gateway and HTTP service. No real bot was ever connected (`987a236`) |

Seen **live** by the owner on Windows, 2026-12-29: WhatsApp linking, chat list, history, unread, reactions.
Reported **broken** then: Telegram and Local photos do not open. One Local cause found and fixed in 1.2: after a
photo was sent, the adapter's old path came back and the photo no longer opened. Telegram's cause is not
known; the message on screen now stays with the photo and the log (`~/.zetachat/zetachat.log`, lines with
`download:`) has the reason.

### How pictures work

`internal/graphics` asks the terminal what it can show before Bubble Tea starts. It is the only thing
that draws: Bubble Tea only gets the number of a frame, `Screen` compares that frame with what is on
the glass and writes the rows that differ. Pictures are cut into strips of one text row; a line carries
a tag per strip, with the part of the screen that owns it. `tui/pics.go` prepares pictures in the background,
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
- Moving stickers in WebM move only with ffmpeg. Moving WebP files go out as files, since Telegram has its own format.
- The list holds the newest 500 chats and 100 archived ones; folders are made of those. Search and history reach everything.
- After a long time offline Telegram may say "too much to list". Then the chats are read again: nothing is lost, but there is no
  notification for each message.

### Discord

Press `5` and follow the screen. Only a bot token works; `docs/discord.md` says why. The token is in `~/.zetachat/.env`
(0600), is taken out of the environment at the start, and is never logged. "What the Discord bot can see", under ctrl+k,
names the switches that are off and copies the invitation link.

What stays out, and why:

- Your own account, friends and direct messages: Discord forbids it to apps.
- Voice channels: no sound in a terminal. Forums show as their posts (threads). Old, archived threads are not listed.
- Unread counts, pins, mutes and archive exist only in ZetaChat; bots have none. After a restart a chat with news is marked
  without a number. Servers that notify only for mentions start muted here.
- The bot does not write to someone first: Discord may block bots that do it often.
- Videos have no small picture before they are downloaded. The library has no such field.
- Buttons, menus and slash commands of other bots do not show.

### Settings (stage 3)

The first start asks for a look, once. Later: `,` for settings,
`?` for all keys, ctrl+k for commands, or `/theme ledger light`, `/pet ziggy`, `/settings`, `/search word`,
`/help` in the message box. The theme picker shows each choice live; esc puts the old one back.
Everything is kept in `~/.zetachat/settings.json`. Keys can be changed there, not yet in the app.

## Session files and git

Session files live in `~/.zetachat`, outside the checkout. In case a copy ends up in the
checkout, `.gitignore` covers `*.db` with its `-wal`, `-shm` and `-journal` files,
`sessions/`, `telegram.json`, `.zetachat/`, `*.log`, `.env` and `settings.json`. Checked on
2026-12-28: none of these is tracked, and none was ever committed on any branch.

## Live check, on your own computer

Build first (Windows: delete `ZetaChat.exe`, then double-click `ZetaChat.bat`). Use Windows Terminal 1.22 or newer.

1. **Photo:** `3`, open a chat with a photo, up to pick it, `o`. It must be sharp. Try `+`, `-`, arrows, `0`, `n`, `p`, then `S` to
   save it in a folder. The log line `pictures:` says how pictures are drawn; `blocks` means the terminal has no sixel.
2. **Faces:** the chat list shows profile photos within a minute. `P` opens one large.
3. **Reactions:** up, `+`, type `heart`, enter. The phone must show it. In Telegram the picker offers fewer, and says why.
4. **Sending:** ctrl+o, a photo, a caption, enter. On the phone it must be a photo, not a file. Then a voice message (ctrl+r) and a PDF.
5. **WhatsApp history:** scroll up in a chat with the phone online; older messages come. Switch the phone off; a clear message comes.
6. **Telegram:** `2`, keys, phone number, code. Read, reply, open a photo. If the photo fails, note the message on screen and the
   `download:` line in the log. Then ctrl+f for an old word, `u` for folders and the archive.
7. **Local:** a second computer on the same Wi-Fi, `4` on both. Send a photo and a large file; close one side halfway and start it again.
8. **Discord:** `5`, make the bot as shown, paste the token, open the link, add it to a server of your own. Write there from your
   phone; answer from ZetaChat; send a photo; react. Write to the bot directly from your phone; it must appear as a chat.
9. Quit with ctrl+c, start again: no code, no sign-in, chats at once.
10. **Sukuna and Gojo:** ctrl+k, type `gojo`, enter. Type a long message quickly, scroll, switch chats: nothing may lag. Put a picture at
    `C:\Users\YOU\.zetachat\sukuna.png`; it stands there within a few seconds. Settings, Animation: full, reduced, off.
11. **Stickers:** a moving one from Telegram and one from WhatsApp must move three times, and again when chosen.
12. **A full name** with two words in the greeting and on the cards.
13. Delete the old `zetachat.log` once: files from before 2026-12-31 can contain phone numbers.

If something fails, note what the screen says and look in `~/.zetachat/zetachat.log`.
Read the log before sharing it.

## Old checks, speed, Windows (stage 4)

- All that the 38 removed tests checked is checked again, in `tui/carried_test.go` and the older test
  files. This found three faults, now fixed: `r` did nothing on the home screen, a chat without a name
  showed its number twice, and the penguin was missing on two small home screens.
- Idle CPU at 120x35, sample data, 30 s: home 0.8%, chat 0.9%, without the penguin 0.6% of one core.
- CI runs the tests on Windows and Linux for every push to main. The owner runs it on Windows; it was never started on macOS.

## Known gaps

- Seen with a real account (WhatsApp, Windows, by the owner): linking, chat list, history, unread, reactions. Everything else was
  tested with pretend services only; no two computers, real desktop notifications or microphone yet.
- From the original wish list, not built: group member tools, app lock, chat export, link previews,
  update check, several accounts, emoji and @name completion, changing keys inside the app, download packages.

## Next step

All five phases are built. Do the live check above and fix what it shows, Telegram's photos first.

## Checks

    go vet ./... && go test ./...

Pictures of real frames: `ZETA_SHOTS=/some/folder go test ./tui -run Shots`
