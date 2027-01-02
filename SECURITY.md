# Security

Found a weakness? Please use **Report a vulnerability** on https://github.com/SaiArnav/ZetaChat/security instead of a public
issue, and leave out real messages, numbers and tokens. The newest state of `main` is the one that gets fixes.

What ZetaChat does:

- Sign-ins, tokens and chats are in `~/.zetachat`, readable only by your user account, never in the repository.
  The Telegram session, the keys and tokens and the Local identity are also encrypted: by Windows for your account, on a
  Mac and on Linux with a key in the system's keyring. Without a keyring (servers, WSL) they are not, and the settings say
  so. **The WhatsApp session and the saved chats are not encrypted yet**: use BitLocker, FileVault or LUKS. None of this
  stops a program that runs as you. Programs that ZetaChat starts do not get the Telegram keys or the Discord token.
- A file that someone sends is opened only if it is a picture, sound, video, PDF or plain text. Everything else is only
  saved. On Windows and Mac saved files carry the system's mark for files from
  the internet.
- The first start asks whether notifications may show names and texts. On Linux the program `notify-send` shows them, and for
  a moment other users of the same computer can read its arguments; on Windows and Mac they cannot. Turn off "Message text in
  them" on a computer that you share.
- Names and messages cannot send commands to the terminal: control characters and marks that turn text around are dropped
  before anything is drawn, also in the command line's output.
- Local is off until the user switches it on, and suggests a name that says nothing about them.
- Local: every connection has new keys (ECDH P-256) tied to the long-term identity of both sides, and AES-GCM,
  with a key for each direction. Frames are numbered, so a repeated, missing or moved one ends the connection.
  A chat belongs to a key, so nobody can write in somebody else's. The name is only what the other side calls
  itself: a stranger on your network can use any name, in a chat of their own, until you compare the safety code. The whole
  key of everybody you wrote with is kept, and another one is refused. Someone who controls the network can
  cut a connection, but not read or change what goes over it.
- Updates: nothing is downloaded before you choose it. A new version is taken only from GitHub's own addresses, only with the
  signature of ZetaChat's makers (Ed25519, the public key is in the program) on a list of checksums, only if it is newer, and
  only if it starts. Whoever takes over the owner's GitHub account could still release something bad; a release needs an
  approval there and two-factor login. The programs have no signature of Windows or Apple yet.
- What is deleted or has run out is overwritten in the database, not only marked as free.
- A `.env` file in the folder where ZetaChat is started sets only harmless values: no key, no token, no proxy and no
  certificate. Those count in `~/.zetachat/.env`, which comes first.
- Pictures and stickers from strangers have limits for size, depth and time.
- Damaged files are put aside and do not stop the start.
- The log passes a filter that takes out telephone numbers, tokens and the addresses of files.
