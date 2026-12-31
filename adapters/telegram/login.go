package telegram

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"github.com/SaiArnav/ZetaChat/core"
)

func (a *Adapter) authClient() *auth.Client {
	return auth.NewClient(a.raw, nil, a.appID, a.appHash)
}

func (a *Adapter) ask(ctx context.Context, k core.PromptKind, hint, problem string) (string, error) {
	reply := make(chan string, 1)
	select {
	case a.prompts <- core.Prompt{Kind: k, Hint: hint, Error: problem, Reply: reply}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	select {
	case s := <-reply:
		if k == core.PromptPassword {
			return s, nil // spaces may be part of it
		}
		return strings.TrimSpace(s), nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// login asks until it succeeds or ctx ends. A wrong answer repeats the same
// question with the reason; only errors no answer can fix are returned.
func (a *Adapter) login(ctx context.Context, c *auth.Client) error {
	problem := ""
	for {
		phone, err := a.ask(ctx, core.PromptPhone, "International format, for example +15550100", problem)
		if err != nil {
			return err
		}
		sent, err := c.SendCode(ctx, phone, auth.SendCodeOptions{})
		if err != nil {
			if fatal(ctx, err) {
				return err
			}
			problem = plain(err).Error()
			continue
		}
		again, err := a.enterCode(ctx, c, phone, sent)
		if err != nil {
			return err
		}
		if again == "" {
			return nil
		}
		problem = again
	}
}

// enterCode returns a non-empty text when the phone number must be asked again.
func (a *Adapter) enterCode(ctx context.Context, c *auth.Client, phone string, sent tg.AuthSentCodeClass) (string, error) {
	problem := ""
	for {
		code, ok := sent.(*tg.AuthSentCode)
		if !ok { // already authorised by an earlier login token
			return "", nil
		}
		hint := codeHint(code.Type)
		if code.NextType != nil {
			hint += ". Leave empty and press enter to get it another way"
		}
		text, err := a.ask(ctx, core.PromptCode, hint, problem)
		if err != nil {
			return "", err
		}
		if text == "" {
			next, err := c.ResendCode(ctx, phone, code.PhoneCodeHash)
			if err != nil {
				if fatal(ctx, err) {
					return "", err
				}
				problem = plain(err).Error()
				continue
			}
			sent, problem = next, ""
			continue
		}
		_, err = c.SignIn(ctx, phone, strings.NewReplacer(" ", "", "-", "").Replace(text), code.PhoneCodeHash)
		var signUp *auth.SignUpRequired
		switch {
		case err == nil:
			return "", nil
		case errors.Is(err, auth.ErrPasswordAuthNeeded):
			return "", a.enterPassword(ctx, c)
		case errors.As(err, &signUp):
			return "There is no Telegram account for this number. Create one in the Telegram phone app first", nil
		case tgerr.Is(err, "PHONE_CODE_EXPIRED"):
			if sent, err = c.SendCode(ctx, phone, auth.SendCodeOptions{}); err != nil {
				return plain(err).Error(), nil
			}
			problem = "That code had expired. A new one is on its way"
		case fatal(ctx, err):
			return "", err
		default:
			problem = plain(err).Error()
		}
	}
}

func (a *Adapter) enterPassword(ctx context.Context, c *auth.Client) error {
	hint := "Your two-step verification password"
	if p, err := a.raw.AccountGetPassword(ctx); err == nil && p.Hint != "" {
		hint += " (hint: " + p.Hint + ")"
	}
	problem := ""
	for {
		pw, err := a.ask(ctx, core.PromptPassword, hint, problem)
		if err != nil {
			return err
		}
		if _, err = c.Password(ctx, pw); err == nil {
			return nil
		}
		if fatal(ctx, err) {
			return err
		}
		problem = plain(err).Error()
	}
}

func codeHint(t tg.AuthSentCodeTypeClass) string {
	switch t := t.(type) {
	case *tg.AuthSentCodeTypeApp:
		return "Telegram sent the code to the Telegram app on your other devices"
	case *tg.AuthSentCodeTypeSMS, *tg.AuthSentCodeTypeSMSWord, *tg.AuthSentCodeTypeSMSPhrase:
		return "Telegram sent the code by SMS"
	case *tg.AuthSentCodeTypeCall:
		return "Telegram is calling you with the code"
	case *tg.AuthSentCodeTypeEmailCode:
		return "Telegram sent the code to " + t.EmailPattern
	case *tg.AuthSentCodeTypeFragmentSMS:
		return "The code is on fragment.com"
	}
	return "Enter the code Telegram sent you"
}

// fatal reports errors that no other answer would fix.
func fatal(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return true
	}
	_, rpc := tgerr.As(err)
	return !rpc && !errors.Is(err, auth.ErrPasswordInvalid) ||
		tgerr.Is(err, "API_ID_INVALID", "API_ID_PUBLISHED_FLOOD", "UPDATE_APP_TO_LOGIN")
}

var friendly = map[string]string{
	"PHONE_NUMBER_INVALID":        "Telegram does not recognise that number. Include the country code, for example +15550100",
	"PHONE_NUMBER_BANNED":         "Telegram has banned this number",
	"PHONE_NUMBER_FLOOD":          "Too many attempts for this number. Try again tomorrow",
	"PHONE_CODE_INVALID":          "That code is not right. Check it and try again",
	"PHONE_CODE_EMPTY":            "Enter the code",
	"PHONE_PASSWORD_FLOOD":        "Too many attempts. Try again tomorrow",
	"SEND_CODE_UNAVAILABLE":       "Telegram has no other way to send the code right now. Use the one already sent",
	"API_ID_INVALID":              "Telegram rejected the API ID and hash. Check them at my.telegram.org/apps",
	"API_ID_PUBLISHED_FLOOD":      "Telegram blocked this API ID because it was published. Create your own at my.telegram.org/apps",
	"AUTH_KEY_UNREGISTERED":       "This session was signed out from another device. Link Telegram again",
	"SESSION_REVOKED":             "This session was signed out from another device. Link Telegram again",
	"CHAT_WRITE_FORBIDDEN":        "You cannot write in this chat (chat_write_forbidden)",
	"USER_IS_BLOCKED":             "This person has blocked you (user_is_blocked)",
	"YOU_BLOCKED_USER":            "You blocked this person. Unblock them in Telegram first (blocked)",
	"CHAT_ADMIN_REQUIRED":         "Only admins can do that here",
	"MESSAGE_AUTHOR_REQUIRED":     "You can only edit your own messages",
	"MESSAGE_EDIT_TIME_EXPIRED":   "Telegram only allows edits for a limited time",
	"MESSAGE_NOT_MODIFIED":        "Nothing was changed",
	"MESSAGE_DELETE_FORBIDDEN":    "Telegram does not let you delete this message",
	"REACTION_INVALID":            "This chat does not allow that reaction",
	"REACTIONS_TOO_MANY":          "This message already has the maximum number of different reactions",
	"INVITE_HASH_EXPIRED":         "This invite link has expired",
	"INVITE_HASH_INVALID":         "This invite link is not valid",
	"INVITE_REQUEST_SENT":         "Join request sent. An admin has to approve it",
	"USERNAME_OCCUPIED":           "This username is taken",
	"USERNAME_PURCHASE_AVAILABLE": "This username is for sale at fragment.com",
	"FIRSTNAME_INVALID":           "Telegram does not take this name",
	"ABOUT_TOO_LONG":              "This is too long for Telegram",
	"PRIVACY_TOO_LONG":            "There are too many exceptions in this setting. Change it on the phone",
	"FROZEN_METHOD_INVALID":       "Telegram has frozen this account. Look at it on the phone",
	"PHOTO_CROP_SIZE_SMALL":       "This picture is too small for a profile photo",
	"USER_ALREADY_PARTICIPANT":    "You are already in this group",
	"USERNAME_NOT_OCCUPIED":       "Nobody uses that name on Telegram",
	"USERNAME_INVALID":            "That is not a valid Telegram name",
	"CHANNELS_TOO_MUCH":           "You are in too many groups and channels already",
	"PINNED_DIALOGS_TOO_MUCH":     "Telegram allows no more pinned chats",
	"CHAT_FORWARDS_RESTRICTED":    "This chat does not allow forwarding",
}

// plain replaces Telegram's error codes with sentences. The original error
// stays wrapped for classification.
func plain(err error) error {
	if err == nil || errors.Is(err, core.ErrOffline) {
		return err
	}
	if d, ok := tgerr.AsFloodWait(err); ok {
		return plainErr{"Telegram asks to wait " + wait(d) + " before trying again", err}
	}
	if errors.Is(err, auth.ErrPasswordInvalid) {
		return plainErr{"That password is not right. Try again", err}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("%w: Telegram did not answer", core.ErrOffline)
	}
	if e, ok := tgerr.As(err); ok {
		if text, ok := friendly[e.Type]; ok {
			return plainErr{text, err}
		}
		return fmt.Errorf("Telegram: %s", strings.ToLower(strings.ReplaceAll(e.Type, "_", " "))+" ("+strings.ToLower(e.Type)+")")
	}
	return fmt.Errorf("Telegram: %w", err)
}

type plainErr struct {
	text string
	err  error
}

func (e plainErr) Error() string { return e.text }
func (e plainErr) Unwrap() error { return e.err }

func wait(d time.Duration) string {
	switch {
	case d >= 90*time.Minute:
		return fmt.Sprintf("%d hours", int((d+time.Hour-1)/time.Hour))
	case d > time.Minute:
		return fmt.Sprintf("%d minutes", int((d+time.Minute-1)/time.Minute))
	}
	return fmt.Sprintf("%d seconds", int(d/time.Second))
}
