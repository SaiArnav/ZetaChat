# ZetaChat: complete and deliverable — design

**Why.** A first-time tester should download one archive, open it with one click, link WhatsApp/Telegram, chat, send photos and use Local mode. Nothing may dead-end, corrupt the screen or fail silently. The approved brief is the user's message of 2026-12-28; this file records the decisions made inside it.

**Non-goals.** AI features, new platforms, plugin system, merging to main. **Anti-goals.** Claiming live behaviour that was never tested on a real account; a pet that gets in the way.

## Audit: what was really broken
1. Linked WhatsApp never reconnects after relaunch (`case events.Connected` never matches the pointer whatsmeow dispatches).
2. Attachments are always sent as documents (WhatsApp and Telegram).
3. Pairing clock starts at launch; Telegram login prompt hijacks launch; its `esc` quits; no Telegram retry.
4. Outbox: Telegram items fail permanently when delivered before the chat list is loaded; Local items for an absent peer fail after 8 attempts.
5. Local: claimed peer ID not bound to the public key; message ID used unsanitised in a file name.
6. No receipts/edits/deletes/reactions/typing anywhere; WhatsApp unread counts resurrect.
7. Cards ignore the mouse; `shift+enter` cannot be detected by Bubble Tea v1.
8. Data directory, log and received files are world-readable.

## Approaches
- **UI**: (a) keep lipgloss string-joining — familiar, but clipping, overlap and mouse maths stay hand-made; (b) Bubble Tea v2 + bubbles — new API, still string layout; **(c, picked) a small cell canvas**: every view draws into a w×h grid with clip rectangles, and registers a click zone as it draws. Frames are exactly terminal-sized by construction, overlays are trivial, clicks can't drift from what is drawn, colour fallback happens in one place.
- **Accounts**: (a) an account column everywhere; **(b, picked) the platform key carries the account** (`whatsapp#2`), so cache, outbox, adapters and UI state isolate accounts with no schema change.
- **Live events**: one `core.Event` stream per adapter for edits, deletes, reactions, receipts, typing, presence, connectivity and chat flags, beside the existing message stream. Everything else is an optional interface, as the codebase already does (`core.Reactor`, `core.Editor`, …).

## Decisions
- `Connect` never starts an expiring step. An unlinked adapter reports `NeedsLink`; choosing the platform calls `StartLink`, leaving the screen calls `StopLink`. Codes refresh by themselves while the screen is open.
- All sends go through the outbox, which is durable and ordered.
- `internal/media` decides type from content first, extension second. WhatsApp gets JPEG/MP4/Opus-compatible messages; a file its phone apps cannot play is sent as a document and says so.
- Settings live in `~/.zetachat/settings.json`; a corrupt file is moved aside and defaults are used.
- Theme "Floe": filled planes instead of boxes, cold sea colours, one krill-pink accent. Pet lives in the rail/side panel on its own ice backdrop.
- `--demo` runs the whole app on sample data with no network, for testers and for visual checks.

## Left to the builder
Exact copy, spacing, and internal helper names.

---

# Handoff notes (self-contained; read this instead of the whole repo)

## Design decisions by the user (2026-12-28)

All three concepts ship as themes the user can choose. A theme is layout, colours and borders together. Each has a dark and a light variant, six in total. Renders: `docs/design/`.

| Theme | Was | Character |
|---|---|---|
| **Aurora** (default) | A Floe | filled cards, pink/red accent, logo rail, aurora strip with the penguin |
| **Ledger** | B Ledger | purple/amber, dense rows, timestamp gutter, thin lines; for power users |
| **Frame** | C Igloo | green, bordered cards, message bubbles |

- Switching applies live, without a restart, and is saved. Three ways: Settings, the ctrl+k palette, `/theme`.
- First run asks the user to pick, with a live preview.
- Penguins **Pebble** (default), **Ziggy**, **Bloc**: all selectable in Settings, with on/off and size. In the chat view the penguin is tiny (about 8 cells by 4 rows), **perched on the composer's top border**, feet on it, now and then walking along it, carrying a mail icon when a message arrives. No dome, no panel, only a thin ice-blue outline. It takes no message or composer space. Home keeps the bigger one on the ice strip.
- Inbox and Local logos redrawn: an envelope and a Wi-Fi disc (`docs/design/logos.png`), approved.
- Home, chat, settings, search, help, pairing and errors work in every theme at 80x24, 120x35, 150x45.
- Shared components underneath: one model, one set of screens. A theme only supplies what differs.

**Plan approved on 2026-12-28.** The first interface checkpoint shows the perched penguin at real size. Later design choices not settled here are asked first. Everything else goes ahead without asking. Keep outputs short.

## Audit findings, with status

| Finding | Status |
|---|---|
| Images arrived as generic files (WhatsApp, Telegram) | fixed, fake-server tests only, never sent live |
| Home cards ignored mouse clicks | open, needs new UI |
| WhatsApp QR expired from launch | adapter fixed (`StartLink`), screen open |
| Linked WhatsApp timed out on every relaunch | fixed |
| WhatsApp had no receipts, edits, deletes, reactions; unread came back; some message types vanished | fixed in adapter |
| Telegram queued messages failed for good if sent before chats loaded | fixed |
| Telegram sign-in: no retry, esc quit the app, prompt hijacked launch | adapter fixed (`Prompts()`), screen open |
| Telegram: own short messages shown as the peer's; channels never marked read; empty chats jumped to top | fixed |
| Telegram delete event without a chat could hit a channel message with the same number | fixed in `core.Event` |
| Outbox: peer away burned all 8 attempts; later message could overtake one in backoff | fixed |
| Sent attachment could not be opened after sending | fixed (`media/` folder) |
| Local: peer ID could be forged, file names could escape the folder, static key allowed replay | fixed (ID = hash of key, one-time keys per connection) |
| Local: discovery failure and missing network were silent | adapter reports `EventConn`, screen open |
| Data folder and log readable by other users | fixed |
| No Telegram setup inside the app; bad API ID or no platform stopped the start | config fixed, screen open |
| `.gitignore` pattern `zetachat` also ignored `cmd/zetachat/` | fixed |
| shift+enter cannot be detected in Bubble Tea v1 | open: use alt+enter and ctrl+j |

## Requirements still to build (condensed from the user's request)

**UI**: three themes as decided above, semantic colours, dark + light, optional accent override, truecolor/256/none fallbacks. Pixel-art logos for ZetaChat, Telegram, WhatsApp, Inbox, Local, recognisable at their smallest size; no emoji, no letters in a box. 80x24 single pane with back; 120x35 list + messages; 150x45 adds info panel; clean live resize. Chat rows: avatar tile with initials, name, preview, time, unread badge, mute/pin/archive icons, platform mark, typing/online, two lines. Messages: grouped by sender and day, own vs other, times, ticks, quotes, reactions, media placeholders, links, date separators, unread divider, scroll indicator. Composer: multiline, draft/attachment indicators, reply banner, count/send state, `:shortcode:` completion. Designed screens: splash/first run, QR, Telegram login and API setup, settings, search, palette (ctrl+k), help (?), error/offline, empty. Header/status bar: connection per platform, unread total, key hints. Subtle motion only, no full redraw per key, works over SSH/tmux, Windows Terminal, macOS Terminal/iTerm2, Linux, no Nerd Font needed.

**Home**: four cards always visible with not-set-up hints; mouse, arrows+Enter and number keys all work; counts right, no duplicates. No screen whose only exit is quitting. QR fresh on selection, auto-refresh, retry; 80x24 cannot fit a QR, so offer to open it as a picture.

**Pet**: original blocky penguin (not Claude's mascot, not Tux): blue-black back, white belly, orange beak and feet, flippers, scarf in accent. Always on its own ice-blue/teal habitat with snow dots, ground shadow, thin accent outline; check both themes at smallest size. States: idle, faster while typing, hop + wave on new message, excited on Local peer, Zzz, shiver offline, slide when a queued message sends, squeak on poke. Rate-limited bubbles that never cover messages. Settings on/off, size, bubbles. Mini or hidden at 80x24. Pause on focus loss; respect reduced motion and no colour. `/pet`.

**Tier 1**: OS notifications with mute, quiet hours, hidden preview; unread in status bar and title; reply, react, edit, delete (me/everyone), forward; one-key download/open, in-terminal image preview, clipboard image, dropped paths, voice play/record; ticks, typing, last seen; drafts per chat, emoji picker, @mentions; global text search with jump; pin/archive/mute/unread/clear history; group members, info, admins, join/leave.

**Tier 2**: settings screen, corrupt file safe; update check + one-key update, install docs for winget/Homebrew/Scoop/direct, `--version`; resume last chat, drafts, scroll; start-on-boot docs; crash recovery; safe link previews; copy text; export chat; PIN; clear cache; several accounts per platform (both libraries support it, keys like `whatsapp#2`).

**Verify**: render and look at every changed screen at 80x24, 120x35, 150x45; tests for frame size, one title per card, hints, counts; port the old UI tests. `go vet`, `go test`, builds pass; never weaken tests.

**Package**: Windows (exe + CRLF .bat), macOS (arm64 + amd64 + .command picking the arch), Linux; README + quick start in each (SmartScreen, right-click Open, firewall, local network permission, linking, Local limits, log path per OS, test checklist). Rebuild after the last change and verify contents.

**Rules**: no secrets or personal data in repo or logs; small commits; own branch only, no merge to main, no PR; no Tier 3/AI; say plainly what was not tested live. Skills by name: systematic-debugging on failures, requesting-code-review + security review, verification-before-completion at the end; frontend-design for home polish. `tui-design`, `impeccable`, `security-guidance`, `pr-review-toolkit` are not installed.

**Final report**: 1) broken/fixed + commits; 2) status table (Verified how / Untested live / Broken); 3) 3 themes + 3 penguins, final renders of home, chat, pairing, settings, search, palette at 3 sizes, both themes, pet idle and new-message; 4) test/build results, packages, first-run steps; 5) phone/second machine checklist; 6) branch pushed, main untouched (`a39b8a2`).

## Interfaces the UI builds on

- `core/actions.go`, `core/event.go`, `core/messenger.go`: capabilities found by type assertion. `Linker`, `PromptStreamer` (Telegram questions: `Prompt{Kind,Hint,Error,Reply}`), `QRStreamer`, `EventStreamer`, `Deliverer`, `Editor`, `Deleter`, `Reactor`, `Forwarder`, `Downloader`, `TypingSender`, `PresenceWatcher`, `ChatManager`, `GroupManager`, `Reconnector`, `Refresher`.
- `EventConn`: On = connected; Err nil = reconnecting; `core.ErrNeedsLink` = not linked; other Err = show it with retry.
- Constructors: `telegram.New(id, hash, sessionPath)`, `whatsapp.New(dbPath)`, `local.New(Options)`; Telegram and WhatsApp have `SetAccount`. WhatsApp/Telegram `SetActive(bool)` follows terminal focus. WhatsApp/Local `SetReadReceipts(bool)`; Telegram has none.
- `storage`: `RecentMessages`, `CountFrom` (jump), `ApplyEvent`, `HideMessage`, `ClearChat`, `ClearCache`, `DropPlatform`, `SaveDraft/Drafts`, `SetState/State`, `SetAttachmentPath`, `MediaDir`, `WakeOutbox`. `outbox.AdapterSender(a, savedFn)`: save only messages with an ID.
- `settings.Load(path)`: theme, accent, icons, motion, notify, privacy, pet, downloads, updates, keys, accounts, PIN. `config.SaveTelegram(id, hash)`, `config.Warning`.
- `internal/media`: `Inspect`, `Decode`, `Scale`, `JPEG`, `CleanPath`, `VideoThumb`.

## Planned UI mechanics

- `tui2/` is the start of the new UI (canvas + theme); it replaces `tui/` and takes its name once it covers it. The canvas registers click zones while drawing, strips escape sequences from message text, and pins columns after emoji.
- Database work runs on one serial queue; views re-read the store after each change. Unread counts come from the adapter as absolute values; add `Chat(id) (core.Chat, bool)` to each adapter for this.
- `--demo` with sample data for testers, screenshots and tmux runs, labelled DEMO.
- Link previews default to "ask": automatic fetching tells a stranger's site your IP address. Clearing the cache must warn that WhatsApp and Local history cannot be fetched again.
