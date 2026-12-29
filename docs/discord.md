# Discord: what is allowed, and what ZetaChat does

Research note, 2026-12-29. Sources: Discord's developer documentation, read
from its public repository `discord/discord-api-docs` (state of 2026-12-23),
and Discord's support article on automated user accounts. File names below are
paths in that repository's `developers/` folder.

## In short

- **A personal account must not be automated.** The terms include "refraining
  from automating standard user accounts (generally called 'self-bots')
  outside of the OAuth2/bot API" (`topics/oauth2.mdx`). The support article
  says that it can cost the account. ZetaChat has no such mode, takes no user
  tokens and uses no library that does.
- **A bot application is the allowed way.** It is an account of its own with
  its own name. It is not you.
- **A bot sees** the servers it was added to (only channels it has rights in)
  and direct messages written to the bot.
- **A bot never sees** your friends, your own direct messages, your group
  chats, or servers that nobody added it to.
- So Discord in ZetaChat does not replace the phone for personal chats. It is
  useful for servers you run, or where an admin adds your bot.

## What a bot can do

| | Allowed | Note |
|---|---|---|
| Read a channel's past | yes | up to 100 messages per request, before, after or around a message; needs "Read Message History" (`resources/message.mdx`) |
| Send | yes | up to 2000 characters. `enforce_nonce` stops a repeated send from showing twice, for a few minutes |
| Files | yes | 20 MiB each by default, more in boosted servers (`reference.mdx`). Links to files run out, so ZetaChat asks for a fresh one each time |
| React, reply, forward, edit or delete its own messages, "typing" | yes | |
| Search | yes, per server | needs Message Content; a server may answer that its index is not ready yet |
| Write first to a person | only if they share a server | many first messages in a short time can get the bot blocked, so ZetaChat only answers |
| List its direct messages | no | Discord has no list for bots. ZetaChat remembers those it has seen |
| Read marks | no | nobody can tell when a bot's message was read, and unread counts exist only in ZetaChat |
| Pin, mute, archive a chat | no such thing for bots | kept only in ZetaChat |
| Join by invitation link | no | someone with "Manage Server" adds the bot through its own link |

## Permissions that are off at first ("privileged intents")

Switched on by the bot's owner in the Developer Portal, page **Bot**, under
**Privileged Gateway Intents** (`events/gateway.mdx`):

| Switch | Without it |
|---|---|
| Message Content | other people's texts and files arrive empty, except in direct messages and where the bot is mentioned. Search does not work |
| Server Members | no member list |
| Presence | nobody's online state |

A bot that asks for one that is off is thrown out (close code 4014). ZetaChat
first asks Discord which ones are on, asks only for those, and says what is
missing. Below 10,000 people who can see the bot no review is needed; above
that Discord has to approve them
(`gateway/getting-started-with-privileged-intent-review.mdx`).

## Library

`github.com/bwmarrin/discordgo` v0.29.0: BSD 3-clause, the most used Go
library for Discord bots, few dependencies. ZetaChat sends the "enforce nonce"
field and the server search itself, because the library has neither.
