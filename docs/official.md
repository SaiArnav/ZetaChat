# Becoming official: what exists, what is done, what you do

State of 2026-12-31. The services' own pages could not be opened from the computer where this was written; the facts come
from search results limited to those pages. **Open each link before you pay for or sign anything.** This is no legal advice.

## The short answer

| | Can ZetaChat be official? | When | What it needs from you |
|---|---|---|---|
| **Telegram** | **Yes, first.** Third-party apps for personal accounts are allowed. There is no certificate or badge; an app that keeps the terms is a legitimate one | now; about an hour | a Telegram account, no fee, no company |
| **Discord** | As a **bot**, yes, now. A client for personal accounts: never | now; verification only when one bot is in about 100 servers | your identity document, only then |
| **WhatsApp** | **Not for personal chats, on no route.** As a business inbox: yes, after a rebuild | 1 to 3 months after a business exists, mostly building | a registered business, a server, two recordings |

So: Telegram first. WhatsApp linking through "Linked devices" stays unofficial and can cost the account.

## Telegram

What the terms ask (https://core.telegram.org/api/terms) and where ZetaChat stands:

| Rule | State |
|---|---|
| An `api_id` of its own; the sample one from open source code is not for users | **done in code**: everyone enters their own, or you build yours in (below) |
| "Telegram" not in the name unless "Unofficial" stands before it; not the official logo | done: ZetaChat, own round sign |
| Users must be told that the app uses the Telegram API and is part of the Telegram ecosystem, prominently and in the introduction | done: linking page, About, README, terms |
| Sponsored messages in channels must be shown, not tampered with (3.3). Telegram says that apps without them get disconnected (https://core.telegram.org/api/sponsored-messages) | **done now** (`adapters/telegram/ads.go`), tested with fakes |
| Self-destructing content must disappear | **done now**: one-time media are never shown or saved, disappearing messages and their files are deleted |
| Read marks, online state and "is typing" must be right, no "ghost mode" | **done now**: the switch for typing no longer applies to Telegram |
| Basic functions must work, also for people on the official apps | done, except calls, stories and secret chats, which ZetaChat does not have |
| Nothing in the user's name without their knowledge | done |
| No scraping or training of AI with the data (https://telegram.org/tos/content-licensing) | done: nothing leaves the computer |
| Telegram writes to the owner of the `api_id` about a breach; 10 days to fix it | **you**: read messages from Telegram |

**Your steps**

1. Sign in at https://my.telegram.org/apps with the account that shall be responsible. Turn on two-step verification there first.
2. Create the application: title `ZetaChat`, short name `zetachat`, platform Desktop, URL of the repository, the short
   description from [listing.md](listing.md).
3. For your own use, enter the two values in ZetaChat. **Never put them in the repository.**
4. To give programs to others who need no keys of their own, build with yours inside. The hash can be dug out of such a
   program, which is so for every Telegram app; if someone misuses it, it is your `api_id` that Telegram blocks:

   ```bash
   go build -ldflags "-X github.com/SaiArnav/ZetaChat/config.builtinID=ID -X github.com/SaiArnav/ZetaChat/config.builtinHash=HASH" ./cmd/zetachat
   ```
5. Being listed: https://telegram.org/apps shows Telegram's own apps. No form for others was found. Do not pay anybody who
   offers a listing.

## Discord

- Personal accounts outside Discord's own app are forbidden (https://support.discord.com/hc/articles/115002192352). The
  Social SDK is for games. So "official Discord client" does not exist as a goal.
- ZetaChat lets every user make a **bot of their own**. Such a bot needs no approval while it is small. Nobody
  has to verify "ZetaChat" itself.

| When one bot | Then |
|---|---|
| is new | switch on the three intents on its page Bot. No review |
| is in more than about 75 servers | the page App Verification shows a list and "Verify App". The team's owner proves their identity through Stripe (https://support-dev.discord.com/hc/en-us/articles/23926564536471). No fee was found |
| would pass 100 servers | verification was needed for more. Since June 2026 the review of intents no longer counts servers; whether the limit of 100 still holds for verification is unclear in Discord's pages, so look at the portal |
| is seen by 10,000 people | Discord writes to you; apply for the intents **within 90 days** or lose them; again every year (https://support-dev.discord.com/hc/en-us/articles/40281523410967) |

**Your steps:** nothing now. Turn on two-step login for your Discord account. If a bot of yours grows: put it in a team, fill in description, privacy
policy and terms (links in [listing.md](listing.md)), verify, and use the reasons for the intents given there.

One shared "ZetaChat bot" for everybody would need a server that holds its token and sees everyone's messages. That would
break the promise "no server", so it is not planned.

## WhatsApp

**Not possible:** an approved third-party app for personal accounts. No programme offers it, and WhatsApp says that
unofficial apps break its terms (https://faq.whatsapp.com/1217634902127718). ZetaChat uses the same way as "Linked
devices" through an unofficial library. No paper or fee changes that.

| Route | What you get | Who may | Cost | Fits ZetaChat? |
|---|---|---|---|---|
| **Cloud API** for your own number | officially send and receive for a **business** number | anyone with a Meta business account; more after verification | per message by country. Since 2026-10-01 answers cost too, after 1,000 free a month and number (https://developers.facebook.com/documentation/business-messaging/whatsapp/pricing) | as an extra "WhatsApp Business" service, not in place of your personal chats. Needs a server that receives the messages |
| **Coexistence** | the number stays in the WhatsApp **Business app** on the phone and also works through the API, with 6 months of single chats | businesses, through a Tech Provider or Solution Partner | as above | **the closest official thing to ZetaChat.** No groups; disappearing and view-once messages are switched off (https://developers.facebook.com/documentation/business-messaging/whatsapp/embedded-signup/onboarding-business-app-users/) |
| **Tech Provider** | permission to connect other businesses' numbers in your app | a verified business with a reviewed app | no fee found; your customers pay Meta for messages | only with the two above |
| **Tech Partner** | the badge "Meta Business Partner" | Tech Providers with 10 active accounts, 2,500 messages a day over 7 days, few bad days, training done (https://developers.facebook.com/documentation/business-messaging/whatsapp/solution-providers/upgrade-to-tech-partner/) | none found | far away |
| **Interoperability in Europe** (Digital Markets Act) | users of **your own chat service** write with WhatsApp users | a messaging service with users in the EU that signs Meta's agreement and keeps the same level of encryption; Meta must deliver within 3 months of a reasonable request (https://developers.facebook.com/m/messaging-interoperability, https://digital-markets-act.ec.europa.eu) | none found; lawyers and servers cost | **no.** It does not open WhatsApp accounts in other apps. ZetaChat would first have to become a service with accounts of its own |

**Your steps to Tech Provider** (https://developers.facebook.com/documentation/business-messaging/whatsapp/solution-providers/get-started-for-tech-providers)

1. Decide whether you want a business product at all. If you only want your own chats: stop here.
2. Register a business. A sole proprietorship can be enough, but Meta wants an official document with exactly the
   name and address that you enter: registration, licence or tax document with seal. Your own bank statement or a form
   that you filled in yourself is refused (https://www.facebook.com/business/help/193400874040813). Fees depend on your country.
3. Get a domain and a website with that name, and an e-mail address there. Put the privacy policy and the terms on it.
4. https://business.facebook.com: make a business portfolio, turn on two-step login, Security Centre, start verification.
   Usually 2 to 5 working days.
5. https://developers.facebook.com: create a **new** app of the type Business, add WhatsApp. Never use a number whose
   personal WhatsApp you want to keep.
6. Have the business version built (server for webhooks, Cloud API adapter, Embedded Signup). **This does not exist yet.**
7. App Review for `whatsapp_business_messaging` and `whatsapp_business_management`: icon, privacy policy, category, data
   questions, two recordings.
8. Access Verification was dropped in October 2026
   (https://developers.facebook.com/blog/post/2026/10/09/retiring-access-verification-for-tech-provider-apps/). At first you may connect 10 businesses a week.
9. **An official application and the unofficial linking do not go together.** Before you apply, publish the business version as
   a separate program without whatsmeow, or Meta has a reason to refuse it.

## Done in this repository, and not

Done: the Telegram rules above, [PRIVACY.md](../PRIVACY.md), [TERMS.md](../TERMS.md), [SECURITY.md](../SECURITY.md), texts, statement on
data, reasons for intents and the list of pictures in [listing.md](listing.md), the names and wording in the app.

One click for you: on GitHub, Settings, Advanced Security, turn on "Private vulnerability reporting"; the security page
promises it.

Not done, on purpose: a Cloud API adapter and its server. They need a verified business to be tried even once.
