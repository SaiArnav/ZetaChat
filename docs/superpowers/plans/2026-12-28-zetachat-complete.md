# ZetaChat Complete Implementation Plan

> **For agentic workers:** executed natively with superpowers:executing-plans; every task is test-first and ends in a commit.

**Goal:** Bring ZetaChat to a state a stranger can download and use daily.
**Architecture:** see the spec. Backend adapters gain optional capability interfaces and one event stream; the TUI is rewritten on a cell canvas.
**Tech Stack:** Go 1.26, Bubble Tea v1.3, whatsmeow, gotd/td, modernc SQLite, golang.org/x/image.
**Spec:** docs/superpowers/specs/2026-12-28-zetachat-complete-design.md

## Global Constraints
- No log line on stdout/stderr while the TUI runs. No CGO. No secrets in repo or logs.
- Files under `~/.zetachat` are 0600, folders 0700.
- Every frame is exactly width×height at 80x24, 120x35, 150x45.
- Existing behaviour tests are ported, never dropped to go green.
- Anything not exercised on a real account is labelled untested.

## Review Focus
- Paste of multi-line text into the composer: inserted, never sent line by line.
- Wide/combining characters and emoji in names: columns stay aligned.
- Outbox item whose attachment copy vanished: fails with a reason, does not block the chat forever.
- Terminal smaller than 40x12: a readable notice, no panic.
- Message text containing escape sequences: rendered inert.

## Phase 1 — correctness
- [x] **T1 core + storage**: `core.Event`, `core.Outgoing`, capability interfaces; message columns `status`, `extra`; chat flags; `drafts`, `state` tables; `Store.UpdateMessage(platform, chatID, id, func(*core.Message))`. Tests: round-trip of every new field, tick status never regresses.
- [x] **T2 media**: `media.Inspect(path) (Info, error)`; `Info{Kind, Mime, Width, Height, Duration, Thumb}`. Tests: PNG named .txt is a photo; mp4/ogg metadata; thumbnail ≤ 100px.
- [x] **T3 outbox**: `core.ErrNotReady`/`core.ErrPeerOffline` never count as attempts; `Store.WakeOutbox(platform, chatID)`. Tests: peer offline 50 times still queued; delivered once.
- [x] **T4 WhatsApp**: Connected fix, link on demand, media, receipts, reactions, edit, revoke, forward, typing, presence, chat flags, groups, download. Tests on `buildMedia`, `onEvent`.
- [x] **T5 Telegram**: link on demand with retry, media, updates, actions, groups, download. Tests on `mediaOption`, update mapping.
- [x] **T6 Local**: ID bound to key, safe file names, private files, events (typing/read/edit/delete/reaction). Tests: forged ID rejected, `../` ID contained.

## State at the pause

Done and tested offline: T1 to T6, config, settings package, log permissions. Not tested live: WhatsApp, Telegram, two-machine Local.
`cmd/zetachat` does not build at this commit: it still calls the old `telegram.New`/`SetPrompter`, and the old `tui` has not been adapted. The new UI replaces both.

## Phase 2 — new UI

- [x] **T7a** `tui2/canvas.go`, `tui2/theme.go` written, vetted, no tests yet
- [ ] **T7b** canvas tests (wide characters, clipping, escape sequences, click zones, 256/no colour); ANSI-to-PNG script
- [ ] **T8** 3 UI concepts and 3 penguins as PNGs, dark and light. Drawn, in `docs/design/`. **STOP: waiting for the user's pick and their yes to this plan**
- [ ] **T9** (after the pick) `adapters/demo`, `Chat(id)` on adapters, `main.go` with `--demo`, `--version`, CLI sign-in on stdin
- [ ] **T10** model, keymap, home, chat list, transcript, composer; port the old UI tests
- [ ] **T11** WhatsApp QR, Telegram setup and sign-in, error/offline/empty states, help, palette
- [ ] **T12** pet in its habitat
- [ ] Gate: look at every screen at 80x24, 120x35, 150x45, dark and light

## Phase 3 — Tier 1

- [ ] **T13** message actions: reply, react, edit, delete, forward, copy
- [ ] **T14** media: open/save, preview, clipboard image, dropped path, voice play/record
- [ ] **T15** drafts, emoji, mentions, typing, presence, ticks
- [ ] **T16** global search with jump; chat management; groups
- [ ] **T17** notifications, quiet hours, title

## Phase 4 — Tier 2

- [ ] **T18** settings screen, key customisation, PIN, clear cache, accounts
- [ ] **T19** update check and self-update with checksum; link previews (timeout, size cap, no private addresses); export; resume state

## Phase 5 — finish

- [ ] **T20** tmux run-throughs: nothing configured, one service, `--demo`; crash and restart with a full outbox
- [ ] **T21** code review by one fresh reviewer plus security review; fix; full checks
- [ ] **T22** README, quick start, launchers, CI, packages, contents check, push, final report
