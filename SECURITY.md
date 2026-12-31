# Security

Found a weakness? Please use **Report a vulnerability** on https://github.com/SaiArnav/ZetaChat/security instead of a public
issue, and leave out real messages, numbers and tokens. The newest state of `main` is the one that gets fixes.

What ZetaChat does:

- Sign-ins, tokens and chats are in `~/.zetachat`, readable only by your user account, never in the repository. They are not
  encrypted beyond that. Programs that ZetaChat starts do not get the Telegram keys or the Discord token.
- A file that someone sends is opened only if it is a picture, sound, video, PDF or plain text. Everything else is only
  saved. Saved files carry Windows' mark for files from the internet.
- Names and messages cannot send commands to the terminal: control characters and marks that turn text around are dropped
  before anything is drawn, also in the command line's output.
- Local: every connection has new keys (ECDH P-256) tied to the long-term identity of both sides, and AES-GCM.
  A chat belongs to a key, so nobody can write in somebody else's. The name is only what the other side calls
  itself: a stranger on your network can use any name, in a chat of their own.
- Damaged files are put aside and do not stop the start.
- The log passes a filter that takes out telephone numbers, tokens and the addresses of files.
