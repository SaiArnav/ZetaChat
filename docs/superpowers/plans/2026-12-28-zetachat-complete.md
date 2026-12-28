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
- [ ] **T1 core + storage**: `core.Event`, `core.Outgoing`, capability interfaces; message columns `status`, `extra`; chat flags; `drafts`, `state` tables; `Store.UpdateMessage(platform, chatID, id, func(*core.Message))`. Tests: round-trip of every new field, tick status never regresses.
- [ ] **T2 media**: `media.Inspect(path) (Info, error)`; `Info{Kind, Mime, Width, Height, Duration, Thumb}`. Tests: PNG named .txt is a photo; mp4/ogg metadata; thumbnail ≤ 100px.
- [ ] **T3 outbox**: `core.ErrNotReady`/`core.ErrPeerOffline` never count as attempts; `Store.WakeOutbox(platform, chatID)`. Tests: peer offline 50 times still queued; delivered once.
- [ ] **T4 WhatsApp**: Connected fix, link on demand, media, receipts, reactions, edit, revoke, forward, typing, presence, chat flags, groups, download. Tests on `buildMedia`, `onEvent`.
- [ ] **T5 Telegram**: link on demand with retry, media, updates, actions, groups, download. Tests on `mediaOption`, update mapping.
- [ ] **T6 Local**: ID bound to key, safe file names, private files, events (typing/read/edit/delete/reaction). Tests: forged ID rejected, `../` ID contained.

## Phase 2 — new UI
- [ ] **T7** canvas, theme, art, editor. **T8** concepts: 3 UI, 3 pets, rendered and scored in docs/design. **T9** home, chat, info, overlays, pairing, settings, lock. **T10** pet.

## Phase 3 — Tier 1 wiring: notifications, message actions, media open/preview/clipboard/voice, drafts, emoji, mentions, global search with jump, chat management, groups.

## Phase 4 — Tier 2: settings persistence, keybinds, update check, resume state, link previews, copy/export, PIN, clear cache, accounts.

## Phase 5 — verification, review, packages for windows/darwin/linux, report.
