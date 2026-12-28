# ZetaChat Complete Implementation Plan

> **For agentic workers:** executed natively with superpowers:executing-plans; every task is test-first and ends in a commit.

**Goal:** Bring ZetaChat to a state a stranger can download and use daily.
**Architecture:** see the spec. Backend adapters gain optional capability interfaces and one event stream; the TUI is rewritten on a cell canvas: one model and one set of screens, with three themes that supply only layout, colours and borders.
**Tech Stack:** Go 1.26, Bubble Tea v1.3, whatsmeow, gotd/td, modernc SQLite, golang.org/x/image.
**Spec:** docs/superpowers/specs/2026-12-28-zetachat-complete-design.md

## Global Constraints
- No log line on stdout/stderr while the TUI runs. No CGO. No secrets in repo or logs.
- Files under `~/.zetachat` are 0600, folders 0700.
- Every frame is exactly width×height at 80x24, 120x35, 150x45.
- Existing behaviour tests are ported, never dropped to go green.
- Anything not exercised on a real account is labelled untested.
- Theme names are exactly `aurora` (default), `ledger`, `frame`; modes `dark`, `light`; penguins `pebble` (default), `ziggy`, `bloc`.
- No theme name is tested outside `theme.go`, `skin_*.go` and settings. Screens ask the skin.
- In the chat view the penguin sits on the composer (T14). It never covers a message or the text being typed.
- Platform colours are for logos and dots. As text they need their own darker shade in light themes: the mock-up shades are too pale (measured 3.2 to 4.4 against 4.5).
- The user approved this plan on 2026-12-28, with the perched pet below.

## Review Focus
- Paste of multi-line text into the composer: inserted, never sent line by line.
- Wide/combining characters and emoji in names: columns stay aligned.
- Outbox item whose attachment copy vanished: fails with a reason, does not block the chat forever.
- Terminal smaller than 40x12: a readable notice, no panic.
- Message text containing escape sequences: rendered inert.
- Switching theme with a half-written message, an open chat scrolled up, or a selected message: all three stay as they were.
- Settings file naming an unknown theme or penguin: falls back to the default, no crash, the other settings survive.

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

## How the three themes share one app

```
model.go  state, keys, messages        knows no theme
screens   build plain view data        homeView, rowView, msgView
kit.go    panel, row, field, button,   reads Look (border kind, padding, colours)
          tabs, list, toast, QR, form
skin      regions, home, chat row,     the only code written three times
          message, message header
```

Settings, search, help, palette, pairing, sign-in, errors and menus are written **once**, from `kit.go`. They look different per theme because `Look` differs. Only four things have a version per theme: where the regions go, home, a chat row, a message.

```go
type Look struct {
	Border  Border // BorderNone (aurora), BorderLine (ledger), BorderRound (frame)
	Rail    bool   // aurora only: logos beside the chat list
	RowH    int    // aurora 3, ledger 2, frame 3
	Colours        // the semantic colours now in Theme
}

type Shape int // Single (<100 columns), Two (100-139), Three (140 and more)

type Regions struct{ Header, Rail, List, Head, Body, Composer, Info, Pet, Footer Rect }

type skin interface {
	regions(w, h, composerLines int, s Shape) Regions
	home(c *Canvas, r Rect, v homeView)
	row(c *Canvas, r Rect, v rowView)
	messageHeight(w int, v msgView) int
	message(c *Canvas, r Rect, v msgView)
}

func newTheme(name, mode, accent string) *Theme // Theme{Name, Mode, Look, skin}
```

The chat penguin has no region: it is drawn last, over free cells above the composer (T14). "Is typing" shows in the chat's header line.

`Regions` with zero size are not shown. Zones (`c.zone`) use the same IDs in every skin, so mouse handling is shared.

### Files

| File in `tui/` (now `tui2/`) | Holds |
|---|---|
| `canvas.go`, `theme.go`, `kit.go`, `art.go` | cells, Look and six palettes, shared widgets, logos and penguins |
| `skin_aurora.go`, `skin_ledger.go`, `skin_frame.go` | one skin each, target under 250 lines |
| `model.go`, `update.go`, `keys.go`, `jobs.go` | state, input, key names, serial database queue |
| `home.go`, `chats.go`, `transcript.go`, `composer.go` | view data and behaviour of the main screens |
| `link.go`, `settings.go`, `search.go`, `palette.go`, `help.go`, `welcome.go`, `media.go`, `group.go` | shared screens |
| `pet.go` | penguin state, frame timing, springs, walking, bubble; same code in every skin |

## Phase 2 — new interface

Every task: write the named tests, run them and see them fail, implement, run `go test ./...` for the packages that build, commit.

### T7 Canvas and six palettes
- [x] Tests in `canvas_test.go`: wide character cut at the clip edge leaves no half cell; `"\x1b[31mhi"` draws `hi` only; `hit` returns the topmost zone; encoding for 256 and no colour contains no 24-bit sequence.
- [x] Tests in `theme_test.go`, for all six: `Text` on every plane has contrast of at least 4.5, `Muted` at least 4.5 on `Bg`, `Surface` and `Sel`, platform text at least 4.5 on `Bg` and `Surface`, `Accent` on `Bg` at least 3; accent override changes `Accent` only.
- [x] Rework `theme.go` to `newTheme(name, mode, accent)` with `Look`. Colours come from the tables in `docs/design/generator/ui.py`.
- [x] `settings`: `Theme` (`aurora|ledger|frame`), new `Mode` (`dark|light`), `Accent` gains `auto` (default: the theme's own), `Pet.Kind` (`pebble|ziggy|bloc`), `Welcomed bool`. Test `TestUnknownThemeKeepsOtherSettings`; update the four old tests that use `dark`/`light` as the theme to use `Mode`.

### T8 Art
- [x] Port logos and the large home penguins from `docs/design/generator/lib.py`, and and new 8x8 pixel sprites for the perched penguin, to `art.go`. The Aurora rail becomes 14 columns so the Local logo has a margin.
- [x] Tests: every row of a sprite has equal width; every penguin has every state; penguin pixels never equal the sky colour next to them, both modes.
- [ ] `shots_test.go` in the package (runs only with `ZETA_SHOTS=<folder>`): writes any screen as a PNG for checking and for the README. Delete `docs/design/generator` afterwards.

### T9 Demo platform and program start
- [x] `Chat(id string) (core.Chat, bool)` on the three adapters, with tests; unread totals come from here.
- [x] `adapters/demo`: implements `LiveMessenger`, `Deliverer`, `Reactor`, `Editor`, `Deleter`, `TypingSender`; fixed sample data, replies after a delay. Marked DEMO in the header.
- [ ] `cmd/zetachat/main.go`: `--demo`, `--version`; commands `chats/open/search/send/whoami` link and answer prompts on stdin. Test `TestVersionFlag`. The whole repo builds again after T10.

### T10 Model, kit and first skin (Aurora)
- [x] `model.go`, `update.go`, `jobs.go`, `kit.go`, home, chat list, transcript, composer with the Aurora skin; remove old `tui/`, rename `tui2` to `tui`.
- [ ] (old tests: `git show 5cbc409:tui/<file>_test.go`) Port the 38 old interface tests; where a test named the old layout, keep what it proves.
- [x] Tests: home cards open by click, by 1 to 4 and by arrows with enter; four cards with nothing set up, each with a hint; pasted lines are inserted, not sent; 30x8 shows a notice; draft survives leaving a chat.

### T11 Ledger and Frame skins
- [x] `skin_ledger.go`, `skin_frame.go` after `docs/design/ui-2-ledger.png`, `ui-3-frame.png`.
- [x] `TestEverySkin` (runs all 6 variants x 3 sizes x every screen): frame is exactly w x h; one title per card; the set of zone IDs equals Aurora's; regions never overlap; no text runs into a border.
- [x] `TestMessageHeightMatchesDrawing` for every skin and message kind.

### T12 Choosing a theme
- [ ] `(m *Model) setTheme(name, mode string)`: applies at once, keeps open chat, scroll, selection and draft, saves settings. Test `TestSwitchKeepsPlace`.
- [ ] Palette entries `Theme: Aurora dark` and so on (6), `Penguin: Pebble` and so on (3). Commands `/theme`, `/theme ledger`, `/theme ledger light`; `/theme` alone opens the picker; an unknown name lists the valid ones and sends nothing.
- [ ] `welcome.go`: first run shows a picker over the real home screen drawn with sample data. Left/right changes theme, `d` switches dark/light, enter keeps it, esc keeps Aurora. Starting mode follows the terminal background. Shown once (`Welcomed`). At 80x24 the picker is a strip at the bottom.

### T13 Linking, errors, help, palette
- [ ] WhatsApp QR: starts on opening the screen, renews itself, `r` retries, `o` opens it as a picture when the window is too small, esc goes back. Telegram: API ID and hash, then phone, code, password, each error shown in place.
- [ ] Offline, error and empty states with a next step; help overlay from `keys.go`; ctrl+k palette.
- [ ] Tests: no screen without a working esc; expired QR shows retry; wrong code allows another try.

### T14 Penguin, perched on the composer
The user's words: "tiny, perched ON TOP of the chatbox top edge, feet on the border, walking along it, sometimes carrying a little mail icon". About 8 cells wide and 4 rows tall. No dome, no panel. Built together with T10, so the first checkpoint shows its real size.

- [x] `pet.go`: `event(e petEvent, now time.Time)`, `next(now time.Time) time.Duration` (0 = no timer), `drawPerched(c *Canvas, border Rect, t *Theme)`, `drawHome(c *Canvas, r Rect, t *Theme)`.
- [x] Feet on the composer's top border. Around the body only a thin ice-blue outline.
- [x] It takes no rows from messages or composer. It stands only on **free cells**: it looks at the rows above the border and picks the free stretch nearest the right end. A message arriving there makes it walk aside. With no room for the whole body it peeks over the border (head only); with no room for that it waits out of sight.
- [x] Motion: `github.com/charmbracelet/harmonica` springs for hop, bob and walking.

| State | When | Moves | Frames a second | Bubble |
|---|---|---|---|---|
| idle | default | bob, blink, now and then a short walk | 2, 8 while walking | none |
| typing | a key in the composer, until 1.5 s later | waddles on the spot | 6 | none |
| message | new message arrives | hop, carries a mail icon, 3 s | 12 | "3 new" |
| peer | someone appears nearby | excited hops, 2 s | 12 | "Leo is nearby" |
| sent | a queued message goes out | belly slide along the border, 1.5 s | 12 | "sent to Leo!" |
| offline | the open chat's platform is offline | shivers | 6 for 3 s, then 1 | "offline", once |
| poke | click, `/pet`, `/pet feed` | squeak hop, 1 s | 12 | "squeak!" / "yum!" |
| asleep | nothing for 3 minutes | slumped on the border, Zzz | 1 | none |

- [x] A stronger event interrupts a weaker one: poke, sent, message, peer, typing, offline, asleep, idle. The bubble is tiny, above or beside the penguin, on free cells only; 4 s, at most one every 20 s; a poke always answers.
- [x] No timer while unfocused, off or covered. Reduced motion: one still pose per state. No colour or ASCII icons: a text penguin.
- [ ] Settings: penguin, on/off, size (`auto`/`small` 8x4, `large` 12x6 when the window has 45 rows or more), bubbles. Home keeps the big one on the ice strip.
- [x] Hidden when the window is a single pane under 30 rows high.
- [x] Clicks use the canvas zones. They do for free-form cells what bubblezone does for strings, so bubblezone is not added.
- [x] Tests: `TestPetNeverCoversText` (all skins, sizes, states: every non-blank cell without the pet is the same with it), `TestPetTakesNoSpace`, `TestPetPriority`, `TestPetStopsWithoutFocus`, `TestPetReducedMotionHasNoTimer`, `TestBubbleRateLimit`, `TestPetClickPokes`.
- [ ] Measure CPU with the pet idle and typing in tmux; target under 1% idle. Report the number.
- [x] **Look** at every screen in all 6 variants x 3 sizes and fix until clean. Send the user a set of the results; go on without waiting.

## Phase 3 — daily features (each in all three skins through shared code)

### T15 Message actions
- [ ] Reply, react, edit, delete for me or everyone, forward, copy; actions a platform lacks are not offered. Tests drive each with the demo platform.

### T16 Media
- [ ] Save and open with one key, half-block preview, viewer, clipboard image, dropped path, file browser, voice play and record (uses the system's player and recorder; says so plainly if none is found).
- [ ] Tests: file names cannot leave the download folder; an existing file is not overwritten.

### T17 Composer and presence
- [ ] `:shortcode:` list, @mention list, typing both ways, last seen, ticks. Tests: completion keys, mention offsets after emoji.

### T18 Search, chat management, groups
- [ ] Global text search with jump in context; pin, archive, mute, unread, clear; members, admins, leave, join. Test: jump to a message older than the loaded page.

### T19 Notifications
- [ ] `internal/notify` for Windows, macOS, Linux; mute, quiet hours, hidden preview; unread in the title. Tests: quiet hours, no message text when preview is off, message text cannot inject commands.

## Phase 4 — trust and polish

### T20 Settings screen, PIN, accounts
- [ ] Theme with live preview, mode, accent, penguin, keys, notifications, privacy, downloads, clear cache with its warning, accounts (`whatsapp#2`). PIN at start. Tests: key conflict refused; five wrong PINs add a delay.

### T21 Updates, links, export, resume
- [ ] `internal/update`: release check, SHA-256 verified, brew/scoop/winget installs get the command instead. `internal/linkpreview`: 5 s, 512 KB, no private addresses, also after redirects and DNS. Export to text. Reopen last chat, scroll and drafts.

## Phase 5 — finish

- [ ] **T22** Run in tmux: first run, one service, demo; kill with a full outbox, restart, nothing lost or sent twice; resize while each theme is open.
- [ ] **T23** One fresh reviewer for the whole branch, then a security review; fix what matters; `go vet`, `go test -race ./...`, all builds.
- [ ] **T24** README, quick start, launchers, CI, archives with contents check, final renders, push, final report.
