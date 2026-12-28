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
