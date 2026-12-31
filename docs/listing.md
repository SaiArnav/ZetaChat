# Texts for applications and app pages

Ready to paste. Keep the sentences about "unofficial" and the Telegram API: Telegram asks for them.

**Name:** ZetaChat

**Category:** Communication / Messaging (Meta: "Messaging")

**One line (80 characters):** Your chats in one terminal window. Unofficial, open source, no server.

**Short description:**
ZetaChat is a free, open-source chat program for the terminal on Windows, macOS and Linux. It shows Telegram, WhatsApp, a
Discord bot and encrypted chat on the local network in one window. ZetaChat has no server: messages go only between your
computer and the service. ZetaChat is an unofficial app that uses the Telegram API and is part of the Telegram ecosystem.
It is not affiliated with or endorsed by Telegram, WhatsApp, Meta or Discord.

**Links:** privacy policy https://github.com/SaiArnav/ZetaChat/blob/main/PRIVACY.md, terms
https://github.com/SaiArnav/ZetaChat/blob/main/TERMS.md, source https://github.com/SaiArnav/ZetaChat, support
https://github.com/SaiArnav/ZetaChat/issues

**Icon:** `docs/images/logo.png` (own drawing; no service's logo in it). Meta wants 1024 x 1024; scale the picture up.

## Statement on data

> ZetaChat runs only on the user's computer. The developer operates no server and has no access to messages, contacts, tokens
> or usage data. Data from the platform is used only to show and send the user's own messages, is stored only in the
> user's home folder with access for that user alone, is never sold, shared or used to train AI, and is deleted when the
> user unlinks the service with its chats or uses "Delete all chats and files kept here". Transport uses the platform's own encryption.

For a **hosted** business version (WhatsApp Tech Provider) this statement would no longer be true, because WhatsApp
delivers messages to a server. It then needs a new one: where the server is, who can read what, how long it is kept.

## Discord: why each privileged intent

- **Message Content:** the bot's owner reads and answers their servers' messages in the program. Without it texts arrive
  empty. Texts stay on the owner's computer.
- **Server Members:** shows the list of members and their names beside a channel.
- **Presence:** shows who is online, only to the bot's owner. If a reviewer refuses it, ZetaChat works without.

## Pictures to have ready

Take them with `zetachat --demo`, so that no real person is in them.

1. Home screen, dark (`docs/images/home.png`) and light
2. A chat with a photo (`docs/images/chat.png`)
3. The linking page with "uses the Telegram API"
4. Settings, Privacy
5. The search
6. The themes (`docs/images/themes.png`). Leave Sukuna and Gojo (`domains.png`) out of applications: their names belong to the owners
   of a comic series
7. For Meta's review: two screen recordings, one that sends a message from the app to a WhatsApp number and one that
   creates a message template. Both need the business version, which does not exist yet
