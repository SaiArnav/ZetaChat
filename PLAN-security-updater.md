# Plan: security fixes and auto-updater

Basis: [SECURITY-AUDIT.md](SECURITY-AUDIT.md), approved 2027-01-02. Numbers such as "finding 4" are the ones used there.
**Nothing here is built yet.** All work stays on `feat/security-updater`; `main` is not touched before gate 3.

How it is done: a failing test first, then the fix; one commit per step; `go vet` for Linux and Windows, `go test ./...`
and `govulncheck` before each push. README and HANDOFF change in the commit they belong to. The look stays as it is: the
crab, the logos, the themes, the sidebar and the chat box. New questions use the existing dialogs and settings pages.

Effort is my own working time, with tests and checks: **S** about 10 minutes, **M** about 20, **L** about 40.
**You see it** marks what changes for a user.

## Part 1: Fixes, in this order

### High

| Step | Finding | What changes | You see it | Effort |
|---|---|---|---|---|
| 1 | 1 sticker crash | Check the length before reading. Every picture job catches a crash, writes one line without names to the log and shows "cannot be shown" | no crash | S |
| 2 | 2 wrong ending opened | One function shortens names and keeps the real ending. The ending is checked on the exact file that is handed to the system | no | S |
| 3 | 3 disk filling in Local | Files from somebody you never wrote to wait for a yes. Limits: 4 unfinished files per person, 2 GB waiting in total, at least 1 GB of disk stays free. Unfinished files go after 24 hours, not 7 days, if the sender is unknown | **yes**: "Anna wants to send lease.pdf, 2 MB. Accept / Refuse" | L |

For step 3, older versions of ZetaChat have no "wait for a yes". Their file is refused at first and arrives when it is sent
again after your yes.

### Medium

Ordered by how easily a stranger can use them.

| Step | Finding | What changes | You see it | Effort |
|---|---|---|---|---|
| 4 | 9 old Go, 26 CI | `go 1.26.12` in `go.mod` (scanned: no known holes, Linux and Windows); CI as in Part 4 | builders with an older Go get the newer one downloaded by Go itself | S |
| 5 | 8 huge pictures | Received pictures: at most 40 megapixels and 160 MB once unpacked; JPEGs with more than 100 scans are refused; one large picture at a time. Your own pictures keep today's limit | a very large photo shows "too large to show here"; saving still works | M |
| 6 | 10, 25 downloads | One writer that stops at the limit: 5 MB for automatic WhatsApp downloads, otherwise the announced size plus 1 MB | no | S |
| 7 | 12 foreign `.env` | Your own `~/.zetachat/.env` comes first. A `.env` in the current folder can no longer set tokens, keys or the data folder | **yes**, for anyone who keeps tokens in the project folder: a notice names the new place | S |
| 8 | 4 vanished room messages | Repeats are recognised by sender and ID | no | S |
| 9 | 5 flooding | Text at most 64 KB, quote 1 KB, times at most 5 minutes ahead; a nearby person is listed while nearby and kept only once somebody wrote; at most 200 unknown chats | people who only walked past disappear from the list | M |
| 10 | 7 Local on by itself | Off until you switch it on. First start and the Local page ask; people who already use Local keep it on. The suggested name is "ZetaChat user" plus 4 digits, never the login name | **yes** | M |
| 11 | 6 who is it? | The profile of a Local contact shows a safety code of 60 digits, the same on both screens, with "Mark as checked". New people carry "not checked". The full key is stored and another one is refused | **yes** | M |
| 12 | 11 ffmpeg | Video previews from somebody you never answered wait for a keypress; a switch turns previews off altogether | **yes** | S |
| 13 | 14 log | Also filters short WhatsApp numbers, spaced numbers, e-mail addresses, base64 keys and file names. Settings, Storage: "Save a log for support" shows the cleaned text before it writes the file | **yes** | M |
| 14 | 13 sign-ins on disk, first step | See Part 2 | one line in settings | L |

Finding 16 is Part 3. Finding 15 is yours, Part 6.

### Low

| Step | Findings | What changes | You see it | Effort |
|---|---|---|---|---|
| 15 | 23, 24 | Local: a key for each direction and a counter; addresses counted by /64 network | **versions before and after this cannot talk to each other.** So it must be in the first release, not later | M |
| 16 | 17, 18, 19 | One filter for `--json`, `whoami`, errors, every part of a character and the clipboard | no | S |
| 17 | 20, 21, 22 | The first start asks whether notifications show the text. Mac: text goes by standard input, and saved files get the quarantine mark. Linux: `notify-send` has no such way, so it is documented | **yes**, the question | S |
| 18 | 28 | Remove the PIN and link preview settings that do nothing. The update switch gets its job | no | S |

## Part 2: Sign-ins on disk (finding 13)

### Now: Telegram session and tokens

Covers the Telegram session, the Telegram API hash, the Discord token and the key of your Local identity.

| System | How | Notes |
|---|---|---|
| Windows | DPAPI encrypts the files for your Windows account | through `golang.org/x/sys`, already used |
| Mac | A random key lies in the Keychain; the files are encrypted with it (AES-GCM) | `github.com/zalando/go-keyring` v0.2.9 uses Apple's own `security` program. So updates should not cause new questions, unlike the audit said. Other programs of your account can ask that program too |
| Linux | The same, with Secret Service (GNOME, KWallet) | where there is none, as on servers and WSL, it stays as today: a 0600 file. Settings say so |

- One new dependency: `go-keyring`, which brings `godbus/dbus` and `wincred`.
- **Moving over:** write encrypted, read back, compare, and only then delete the old file. If anything fails, the old file
  stays and is used. A solid-state disk may still hold traces of the old file; only a new link removes that risk.
- **If the key is lost** (new computer, reset Keychain), you link Telegram again and enter the token again. No chat is lost.
- Tokens given as environment variables keep working.
- Windows also gets file rights for your account only, for the whole data folder, WhatsApp included.
- It protects against a stolen disk, backups and other users. **It does not stop malware that runs as you.**

### Later: WhatsApp session and saved chats

WhatsApp's session is a SQLite database that its library reads and writes all the time.

| | |
|---|---|
| Way | `github.com/ncruces/go-sqlite3` can encrypt a whole database (its `adiantum` and `xts` parts). The WhatsApp library accepts a ready database (`sqlstore.NewWithDB`), so it needs no change |
| Cost | L for the session, L more for the saved chats. A second SQLite in the program, or a change of both databases at once. No money |
| Risk | A mistake loses the link to your phone, and you scan again. Speed and size of the program have to be measured first |
| Needs | your test with a real account before it goes to anyone |
| Until then | the README says plainly that this file is not encrypted, and recommends BitLocker, FileVault or LUKS |

Proposal: after the first release, as a job of its own.

## Part 3: Auto-updater and releases (finding 16)

### What the user sees

1. ZetaChat starts as always. In the background it asks GitHub for the newest release, at most once a day.
2. A newer one exists: one line, "ZetaChat 1.2.0 is ready. Press ctrl+y to see it", and a mark in Settings, About.
3. `ctrl+y` opens a dialog with version, size and notes: **Update and restart / Later / Skip this version**.
4. After **Update and restart**: progress, check, swap, restart. Drafts and waiting messages are already saved on disk.
5. The first start afterwards says "Updated to 1.2.0".

**Nothing is downloaded or installed without that keypress.** `ctrl+y` is free today; the dialog also opens from ctrl+k.

Settings, About: "Look for updates" on/off (the existing `check_updates`, on by default) and "Look now".

### What goes over the network

One request to `api.github.com/repos/SaiArnav/ZetaChat/releases/latest`, with `ZetaChat/<version>` as its name and nothing
about you, your computer or your accounts. GitHub sees your IP address, as with any visit. No server of ours. PRIVACY.md
says "no update check" today and is changed in the same commit.

No check at all: with the switch off, in the demo, in the command line, and in copies built from source (version `dev`).
Those show where the releases are instead.

### Download and check

| Step | Rule |
|---|---|
| Find the file | exact name for the system: `zetachat_v1.2.0_windows_amd64.zip` |
| Where from | HTTPS only, and only GitHub's own hosts, after every redirect too |
| Version | must be higher than the running one; drafts and pre-releases are ignored |
| Size | at most 100 MB, and not more than GitHub announced (a program is about 33 MB today) |
| Signature | `checksums.txt.sig` must fit `checksums.txt`, with the public key built into ZetaChat |
| Checksum | the SHA-256 of the zip must be the one in `checksums.txt` |
| Unpack | takes one file, the program, by its exact name; no paths from the zip |
| Trial | the new program must answer `--version` with the expected version within 10 seconds |

If any check fails, the download is deleted, the running version stays, and the message says which check it was.

### Swap, restart, way back

1. Write the new program beside the old one, in the same folder, and flush it to disk.
2. Rename the running program to `ZetaChat.exe.old`. Windows allows renaming a running program, but not overwriting it.
3. Rename the new one into place. If that fails, rename the old one back at once.
4. Close all connections and databases, leave the screen in order, and start the new one. On Linux and Mac it takes the
   place of the old process; on Windows the old one waits for it, so that the window stays.
5. After 20 seconds of running, the new version counts as good. `.old` is deleted at the next start.
6. If it ended before that, the next start offers **Go back to 1.1.0**.

Honest limit: a new version that cannot start at all cannot offer anything. The trial run before the swap is meant to catch
that; otherwise you rename `.old` by hand, and the README says how. Databases are not rolled back, so a release that changes
them must keep them readable for the version before. That becomes a line in the release steps.

| Situation | What happens |
|---|---|
| No internet, GitHub down or its limit reached | silence at start, a log line; "Look now" says it |
| Download breaks off | deleted; you can try again |
| Disk full | message, nothing changed |
| Folder not writable, for example `C:\Program Files` | says so and shows the release page; never asks for administrator rights |
| ZetaChat open twice | the swap works; the other window keeps the old version until it is closed |
| Power cut between the two renames | the program's name is missing; `.old` is beside it. The README says what to do |

### Signing: two different things

**A. Our signature on the checksums. Costs nothing; I recommend it from the first release.** A checksum from the same
page only protects against broken downloads: whoever can swap the zip can swap the checksum too. So `checksums.txt` is
signed with an Ed25519 key, from Go's standard library.

- You make the key once on your own computer with a small tool from this repository. It writes the private key to a file
  and prints only the public one. The public key goes into the code.
- **The private key never comes into this chat, the repository or a log.** You put it into GitHub as a secret of the
  environment `release`, which asks for your approval at each release, and keep a copy offline.
- If the key is lost, installed copies cannot update any more and everyone downloads once by hand. So two public keys are
  built in, the second for an offline spare.
- Limit: someone who takes over your GitHub account can approve a release. Signing on your own computer would stop that,
  but adds a manual step to each release.

**B. Windows' and Apple's signature, against "Windows protected your PC".** Independent of the updater; can come later.

| Way | Cost | Needs |
|---|---|---|
| Azure Artifact Signing | $9.99 a month | proof of identity; **whether private persons in your country are accepted is not confirmed** |
| SignPath Foundation | free for open source | an application, two-step login, a signing policy in the repository, a yes for each release. Windows shows SignPath Foundation as the publisher. They may say no |
| Apple Developer Program | $99 a year | an Apple account; includes the Developer ID and Apple's check |
| None | 0 | Windows: More info, Run anyway. Mac: allow it in Privacy & Security. Once per download by hand |

Proposal: start with A and none of B, then apply to SignPath. An unsigned program that replaces itself may also be stopped
by a virus scanner; only a test on your Windows computer shows that.

### Release workflow

`.github/workflows/release.yml`, started only by a tag `v*`:

1. Refuse unless the tag has the form `v1.2.3` and its commit is on `main`.
2. `go vet`, all tests on Linux and Windows, `govulncheck`. Anything red ends it.
3. Build for Windows, Mac and Linux, each amd64 and arm64, without CGO, with `-trimpath` and the version built in. (All six
   were built here as a trial and compile; only Linux amd64 was ever run here.)
4. Build a second time and compare, so that anyone can repeat it.
5. Zip each with LICENSE and a short README; write `checksums.txt`.
6. Wait for your approval, sign, and make a **draft** release with all files and GitHub's proof of origin.
7. You look at it and press Publish. Only then do users see it.

Rights: read only, except for the last job, which may write releases. Actions are pinned to commits.

The programs contain **no Telegram keys**: each user enters their own, as today. Building yours in is possible
([docs/official.md](docs/official.md)), but everyone could dig them out.

### A new version

1. Move the entries in the new `CHANGELOG.md` under the new number. Fixes raise the last number, new features the middle one.
2. Merge to `main`, wait for green.
3. Tag and push the tag; approve; look at the draft; publish.

There is no version number in the code to forget: it comes from the tag. The first release would be `v1.0.0` or, with regard
to everything not yet tested live, `v0.9.0`. I recommend `v0.9.0`.

People who have a copy today download once more, by hand. From then on ZetaChat does it.

### Steps

| Step | What | Effort |
|---|---|---|
| 19 | `internal/update`: look, compare, download, check, with a pretend GitHub | L |
| 20 | Swap, restart, way back, for Linux, Mac and Windows | L |
| 21 | Notice, dialog, settings, `--version`, PRIVACY.md | M |
| 22 | Release workflow, key tool, CHANGELOG | M |
| 23 | README (install, update, security, reporting), HANDOFF, final report | M |

## Part 4: CI

In step 4, before anything else that is medium:

- Runs on `main`, `claude/**` and **`feat/**`**, and on pull requests. It starts working with the first push that has it.
- A job of its own: `govulncheck` v1.11.0 for Linux and Windows, on each push and, once it is on `main`, every Monday. A new
  hole in a library turns this job red even if nobody changed anything; that is the point.
- The Go version comes from `go.mod`, so there is one place to change it.
- Actions pinned to commits; the workflow may only read.
- After step 20 the Windows job also runs the real swap of a running `.exe`.

## Part 5: Tests

### Hostile input

| Steps | Test |
|---|---|
| 1, 5 | the crashing sticker at many lengths; damaged PNG, JPEG, WebP, GIF, Lottie; `go test -fuzz` for each reader, a short time in CI; the 815 KB and 143 KB bombs stay under fixed limits for memory and time |
| 2 | long names, double endings, `.pdf` plus a hidden ending, reserved Windows names, `..`, letters that turn text round |
| 3, 9 | 60 unknown senders, files that never finish, a full disk, 20 MB of text, the year 2058, 3,000 announcements |
| 6 | a server that sends more than it announced, or never stops |
| 8, 11, 15 | the same ID from two people; another key under a known ID; repeated, dropped, swapped and mirrored frames |
| 7 | a foreign `.env` with token, keys and data folder |
| 13 | a list of made-up numbers, addresses, keys and names; none may be in the log |
| 14 | moving over, cut off at each step; no keychain; wrong key; damaged file |
| 16 | clipboard, title, link and cursor commands in text, names, file names, JSON and errors |

All data in them is made up. No real number, token or session.

### Updater, with a pretend release server

Must be refused, with the running program unchanged: wrong checksum; missing checksum; wrong or missing signature; signature
of another key; older or equal version; wrong system; too large; cut off; redirect to another host or to plain HTTP; zip with
`../`; program that fails its trial. Must work: the normal case, old one restored after a failed rename, way back after an
early end, switch off means no request, no request in demo and source copies, no download before the keypress.

### Only you can test these

Windows Terminal: update and restart, "Windows protected your PC", virus scanner. DPAPI with your real Telegram session.
Mac: Keychain and first start. Two computers on Wi-Fi: file question and safety code. Until you have done so, HANDOFF lists
them as **untested live**.

## Part 6: Your checklist on GitHub

I cannot switch these from here. All are free for a public repository. Menu names may differ a little.

**Now, two minutes (finding 15 first):**

- [ ] Settings, Advanced Security: **Private vulnerability reporting**, Enable
- [ ] Same page: **Dependabot alerts**, Enable
- [ ] Same page: **Secret scanning** and **Push protection**, Enable
- [ ] Your account, Settings, Password and authentication: **two-factor authentication** is on. Whoever has your account
      has the updates of every user

**Before merging to `main` (finding 27):**

- [ ] Settings, Rules, Rulesets, New branch ruleset: name `main`, Active, target the default branch. Tick **Restrict
      deletions** and **Block force pushes**
- [ ] Optional: **Require status checks**, the CI jobs. Then nobody, you included, can push to `main` before the checks are
      green on a branch
- [ ] Settings, Actions, General, Workflow permissions: **Read repository contents**

**Before the first release:**

- [ ] New tag ruleset: target `v*`, Restrict updates, Restrict deletions, Block force pushes
- [ ] Settings, General, Releases: **Enable release immutability**
- [ ] Settings, Environments, New environment `release`: yourself as required reviewer, limited to tags `v*`
- [ ] Make the signing key on your computer and add it there as a secret. I give you the exact commands in step 22

## Order and time

High (steps 1 to 3), medium (4 to 14), low (15 to 18), updater and releases (19 to 23). About 7 hours of my working time
altogether. After each step: tests, push, and the SHA. Then the final report and gate 3.

Low comes before the updater because step 15 must be in the first release.

## Your decisions

If you only say "approved", the proposals count.

| # | Question | Proposal |
|---|---|---|
| A | Local off until switched on (step 10)? | yes |
| B | Break with older Local versions now (step 15)? | yes, there is no release yet |
| C | Signing the checksums, and where? | yes, in GitHub with your approval for each release |
| D | Windows and Apple signature? | not now; apply to SignPath after the first release |
| E | First version number | `v0.9.0` |
| F | WhatsApp session encrypted | later, as a job of its own |
