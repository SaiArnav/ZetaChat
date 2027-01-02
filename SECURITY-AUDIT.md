# Security audit for the public release

Base: `main` at `8ef06ae`. Audit date: 2027-01-02. This phase only looked; no program code was changed.

How each claim is labelled:

- **Proved**: a throwaway test made it happen here. The tests are not in the repository; each fix gets a permanent one.
- **Code**: read in the code, not made to happen.
- **Not tested live**: nothing in this audit touched a real account, a real phone, a real Wi-Fi or a Windows or Mac computer.

## Scans

| Check | Result |
|---|---|
| `go vet ./...` for Linux and Windows | clean |
| `go test ./...` with Go 1.26.0 | all pass |
| `govulncheck ./...` for Linux and Windows, built with Go 1.27.5 | no vulnerabilities |
| `govulncheck ./...` built with Go 1.26.0, the oldest that `go.mod` allows | **30 reachable, all in Go's own library** (finding 9) |
| Keys, tokens or private keys in all 104 commits (pattern search) | none |
| Same source built twice for Windows (`-trimpath`, no VCS stamp) | identical files |

`vuln.go.dev` is blocked here. The scans used Go's own bucket with the same data, `storage.googleapis.com/go-vulndb`, last changed 2026-12-16.

## Findings

No critical finding: nothing found here runs code without a keypress, or gives away sessions or messages.

### High

| # | Where | Finding and evidence | Exploit in one line | Proposed fix |
|---|---|---|---|---|
| 1 | `internal/media/moving.go:59`, `tui/pics.go:132` | **A tiny damaged moving sticker ends the whole program.** The WebP reader looks at 4 bytes that may not be there, and picture work runs without a safety net. **Proved** with a file of about 500 bytes, on Go 1.26.0 and 1.27.5. | Anyone who can message you sends the sticker; ZetaChat crashes when that chat is shown, and again each time. | Check the length; catch a crash in every picture job so that one bad file only shows as "cannot be shown". |
| 2 | `tui/transfer.go:211`, `tui/media.go:54`, `adapters/local/local.go:888` | **The "only harmless files are opened" rule can be got round in Local.** The ending is checked on a shortened name, but the file under its full name is opened. **Proved** in the code path: checked as `.pdf`, opened as `.appinstaller`. What Windows then does: not tested. | Someone on your Wi-Fi sends a file with a very long name; you press open and Windows gets an installer file. | Check the ending of the file that is really opened; cut names once, in one place. |
| 3 | `adapters/local/file.go:117`, `local.go:810` | **Strangers on the network can fill the disk.** Files up to 1 GB each are taken from anyone, with no question, no total and no limit per person; unfinished ones stay 7 days. **Proved**: 60 unknown senders, all stored. | On café Wi-Fi a script sends files until the disk is full. | Ask before taking a file from someone you never answered; limits per person and in total; keep free space. |

### Medium

| # | Where | Finding and evidence | Exploit in one line | Proposed fix |
|---|---|---|---|---|
| 4 | `local.go:829`, `local.go:852` | **Room messages can be suppressed.** Repeats are recognised by message ID alone, not by sender. **Proved**: the receiver saw the forger's text, the real message vanished, and its sender was told "delivered". | A room member reuses the ID of a message before it reaches the others. | Recognise repeats by sender and ID. |
| 5 | `local.go:810`, `local.go:1313` | **Flooding in Local.** No limit on text length, dates or remembered chats. **Proved**: a 20 MB text and the year 2058 accepted; 3,000 forged announcements left 3,000 chats in the list. | One device freezes the chat list, or stays on top of it for ever. | Limit text, quote and date; list strangers only once they write; cap them. |
| 6 | `local.go:376`, `tui` | **No way to check who a Local contact is.** Chats are tied to a key, but the key is never shown, a name is free to choose, and the ID is only 64 bits of the key's hash. **Code.** `SECURITY.md` admits the name part. | A stranger calls themselves "Anna" and you answer in their new chat. | Show a safety code to compare; mark new people as "not checked"; store the whole key and refuse another. |
| 7 | `local.go:269`, `local.go:351`, `config/config.go` | **Local is on from the first start**, listens on every network and announces the computer's user or host name every 3 seconds. **Code.** | Anyone on a public Wi-Fi learns your login name and that ZetaChat runs. | Ask at the first start, off until then; a neutral default name. |
| 8 | `internal/media/media.go:33`, `:84`, `:244` | **Small pictures, huge work.** **Proved**: an 815 KB PNG took 800 MB of memory; a 143 KB JPEG kept a processor core busy for 25 seconds. Each picture queue works on two at once and has no time limit. | A few such photos in a group slow down or end ZetaChat. | Lower the pixel limit for received files, count bytes and not pixels, one large picture at a time, limit the scans of a JPEG. |
| 9 | `go.mod:3`, `build-windows.bat` | **An old Go builds a vulnerable program.** `go.mod` accepts Go 1.26.0. **Proved** by the scan above (`net/http`, `crypto/tls`, `crypto/x509` and others; fixed by 1.26.12). | A user with that Go builds from source and gets the known holes. | Require the newest patch version in `go.mod`; build releases with it; run `govulncheck` in CI. |
| 10 | `adapters/whatsapp/content.go:509`, `:515` | **The 5 MB limit for automatic WhatsApp downloads trusts the sender.** The size comes from the message; what arrives is not counted. **Code**; WhatsApp's servers may have their own limit. | A "20 KB photo" downloads gigabytes as soon as the chat is open. | Stop writing at the limit, and compare with the announced size. |
| 11 | `tui/preview.go:160`, `internal/media/ffmpeg.go` | **Received video goes to ffmpeg with the user's full rights.** Format, protocol and time (10 to 15 s) are limited; memory and file access are not. Only if ffmpeg is installed. **Code.** | A video that uses a hole in an old ffmpeg runs code when its chat is shown. | ffmpeg only after a keypress for people you never answered, or a switch; limit memory where the system can. A real sandbox differs per system and is not proposed now. |
| 12 | `config/config.go:190` | **A `.env` in the current folder beats the user's own.** **Proved**: the Discord token of a foreign folder was used. | You start ZetaChat inside a downloaded project; you then write through a bot that someone else controls. | The user's own file first; read keys and tokens only from `~/.zetachat`. |
| 13 | `adapters/telegram/adapter.go:177`, `link.go:67`, `storage/sqlite.go:115`, `config.go:179` | **Sign-ins, tokens and chats are not encrypted on disk.** Files are 0600 and folders 0700 on Linux and Mac; on Windows nothing is set, the user folder's own rights count. **Code**; Windows rights not tested. | Malware, a backup or a stolen unencrypted disk gives the WhatsApp and Telegram session. | See "Keychain" below. Now: set the rights on Windows too, and say it plainly in the README. |
| 14 | `internal/applog/applog.go:64`, `tui/transfer.go:306` | **The log is not safe to share as it is.** **Proved**: short numbers (`1234567@s.whatsapp.net`), numbers written with spaces but no `+`, e-mail addresses, base64 keys and received file names pass the filter. No key or message text was seen being logged. | A user attaches the log to a public issue and names a contact. | Filter these too, keep file names out, and add "Save a log for support" that shows the cleaned text first. |
| 15 | `SECURITY.md:3` | **The way to report holes does not work.** It names "Report a vulnerability", but GitHub says this is switched off. **Proved** with GitHub's API. | A finder has only a public issue. | You switch on "Private vulnerability reporting" in the repository's settings. |
| 16 | repository | **No releases, no checksums, no signatures.** Everyone builds by hand. **Code.** | A copy from elsewhere cannot be told from the real one. | The release work of Phase 2. |

### Low

| # | Where | Finding and evidence | Proposed fix |
|---|---|---|---|
| 17 | `cmd/zetachat/main.go:308` | `--json` lets through the one-character form of ESC `[` and marks that turn text round. **Proved.** Some terminals obey it. `whoami` and errors are not cleaned either (**Code**). | Escape them in JSON; clean the other two. |
| 18 | `tui/canvas.go:302` | After a few rare letters, one broken byte (`0x9b`) reaches the terminal. **Proved.** Matters only on terminals that are not UTF-8. All other attempts (clipboard, title, link and cursor commands) were blocked. | Check every part of a character. |
| 19 | `tui/actions.go:126` | "Copy the text" copies control characters and line ends of a message. **Code.** Pasted into a shell, the last line may run. | Take control characters out. |
| 20 | `settings/settings.go:87` | Notifications show message text from the start, also on a locked screen if the system allows it. A switch exists. **Code.** | Ask at the first start, or show only the name. |
| 21 | `internal/notify/notify.go:55`, `:62` | On Mac and Linux the text is an argument of another program for a moment; other users of the computer could read it. **Code.** | Pass it by standard input or D-Bus; otherwise document it. |
| 22 | `tui/media.go` (`markForeign`) | Saved files get the "from the internet" mark on Windows only. **Code.** | Set `com.apple.quarantine` on the Mac. |
| 23 | `local.go:613` | Inside one Local connection both directions use one key and frames have no number, so someone who controls the network can repeat or drop them. Not read, not changed, and not in another connection. Documented. **Code.** | A key for each direction and a counter. |
| 24 | `local.go:48` | The limit of connections counts addresses; one device can have many IPv6 addresses. **Code.** | Count by /64 network. |
| 25 | `adapters/discord/actions.go:578` | A Discord download is not counted while it arrives. **Code**; the address comes from Discord. | The same writer with a limit as in 10. |
| 26 | `.github/workflows/ci.yml` | Actions are pinned to a tag and not to a commit, and the workflow does not say that it needs to read only. **Code.** | Pin to commits; `permissions: contents: read`. |
| 27 | GitHub settings | `main` is unprotected; secret scanning and push protection are off. **Proved** with the API. | You switch them on. |
| 28 | `settings/settings.go` | A PIN, link previews and an update switch are in the settings but do nothing. **Code.** | The updater uses the switch; remove the other two. |

## Checked and found in order

- **Logs:** go to a file only, 0600, at most 5 MB and one older file. WhatsApp's library logs warnings only, Telegram's nothing. No QR or pairing code is logged. (Code)
- **Commands in messages and names:** everything in the interface passes one filter; clipboard (OSC 52), title and link commands were all blocked. No links are made from message text. (Proved, except 18)
- **Paths:** `../`, `\`, reserved Windows names and `:` are taken out of names; saving never overwrites and does not follow links; saved files cannot be executed on Linux and Mac. (Code, existing tests pass)
- **Starting programs:** never through a shell with text from others. (Code)
- **Link previews:** not built, so nothing can reach `localhost` or your network that way. WhatsApp downloads go only to hosts that WhatsApp names, not to an address in the message. (Code)
- **TLS:** no place switches off the check of certificates, in our code or in the WhatsApp, Telegram or Discord library. The Telegram library uses its own encryption (MTProto). (Code)
- **Local encryption:** new keys for each connection, tied to both identities; a forged ID, an impostor at a known address and a replay in a new connection are refused. Only the author can edit or delete. (Existing tests pass)
- **Telemetry and crash reports:** none. A crash prints to the terminal only. (Code)
- **Moving pictures, Lottie, unpacking:** limits for frames, size, depth and time are in place and are not to be weakened. (Existing tests pass, except 1 and 8)
- **Deleted chats:** overwritten in the database. (Existing tests pass)

## Keychain: what is possible

| System | How | Catch |
|---|---|---|
| Windows | DPAPI, in `golang.org/x/sys` already used here | protects against a stolen disk and other users, not against malware running as you |
| Mac | Keychain | without a paid Apple signature it asks again after every update |
| Linux | Secret Service | missing on servers, WSL and small desktops; needs a fallback |

The Telegram session and the tokens are small: easy. WhatsApp's session is a whole SQLite database that its library reads itself; encrypting it needs another SQLite driver. So a first step would cover the Telegram session and the tokens, and WhatsApp would stay as it is. Proposal: decide in Phase 2.

## Not covered

Real accounts, pairing, Windows Terminal, Windows file rights, Mac, a real second computer on Wi-Fi, ffmpeg's own holes, and the source of the libraries beyond the places named above.
