# Making a release

For the owner of the repository. Users find what they need in the [README](../README.md).

## Once, before the first release

1. Switch on what Part 6 of [PLAN-security-updater.md](../PLAN-security-updater.md) lists, above all two-factor
   authentication, the environment `release` with yourself as reviewer, and private vulnerability reporting.
2. Make two signing keys on your own computer, in the ZetaChat folder. On Windows, in PowerShell:

   ```powershell
   go run ./cmd/release key "$HOME\zetachat-release.key"
   ```

   ```powershell
   go run ./cmd/release key "$HOME\zetachat-spare.key"
   ```

   Each prints a **public** key. Both public keys go between the braces in `internal/update/keys.go`. They are no secret.
3. On GitHub: Settings, Environments, `release`, Add environment secret. Name `RELEASE_SIGNING_KEY`, value: the one line in
   `zetachat-release.key`.
4. Move both files to a USB stick or a password manager and delete them from the computer. **Never put them in the
   repository, a chat or a mail.** With the first one anybody can sign updates. If it is lost, put the spare in its place;
   if both are lost, everybody has to download once by hand.

## Each release

1. In `CHANGELOG.md` rename `## Next` to the number, such as `## 0.9.0`, and put a new empty `## Next` above it. Fixes raise
   the last number, new features the middle one. A release that changes the database has to keep it readable for the version
   before, because people can go back.
2. Merge to `main` and wait until CI is green.
3. Tag that commit:

   ```bash
   git tag v0.9.0
   ```

   ```bash
   git push origin v0.9.0
   ```

4. GitHub, Actions, "release": tests and builds take a while, then it waits. Press **Review deployments**, approve.
5. GitHub, Releases: a **draft** with six zips, `checksums.txt` and `checksums.txt.sig`. Try the one for your computer.
6. Press **Publish release**. Only now do others see it, and installed copies find it within a day.

If a step is red, nothing was published. Fix it, and use the next number rather than moving a tag.

## Trying the updater on Windows

It needs two releases, for example 0.9.0 and then 0.9.1.

1. Download `zetachat_v0.9.0_windows_amd64.zip`, unpack it to a folder of your own such as `C:\Users\YOU\ZetaChat`, not to
   Program Files. Open Windows Terminal there and start `.\ZetaChat.exe`.
2. Publish 0.9.1. In ZetaChat press `ctrl+y` (or Settings, About, "Look now").
3. Read the notes and choose **Update and restart**. It counts up, checks, and starts again in the same window with
   "Updated to 0.9.1".
4. Look: `.\ZetaChat.exe --version` says 0.9.1. `ZetaChat.exe.old` is gone after the next start. Your chats and sign-ins are
   still there.
5. The way back: after an update close the window with its X within 20 seconds and start again. It asks whether to go back.

Worth noting down: whether Windows or a virus scanner complains, and whether typing, mouse and colours are right after the
restart.
