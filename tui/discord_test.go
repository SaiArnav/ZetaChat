package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SaiArnav/ZetaChat/config"
	"github.com/SaiArnav/ZetaChat/core"
)

type fakeBot struct {
	*unlinked
	token string
}

func (f *fakeBot) Guide() (string, string) {
	return "This is a bot, not your own account.", "https://discord.com/oauth2/authorize?client_id=900"
}

func (f *fakeBot) Chats() ([]core.Chat, error) { return nil, nil }

func TestSettingUpADiscordBot(t *testing.T) {
	a := linkable(t, 80, 24)
	var bot *fakeBot
	a.m.opt.NewDiscord = func(token string) core.LiveMessenger {
		bot = &fakeBot{newUnlinked(core.PlatformDiscord, func() time.Time { return a.clock }), token}
		return bot
	}
	tell := func(ev core.Event) {
		a.run(a.m.onEvent(core.PlatformDiscord, ev))
		a.settle()
	}
	a.mustShow("Discord", "Not set up. Needs a", "bot")
	a.keys("5")
	a.mustShow("Set up a Discord bot", "never your friends", "Reset Token", "Bot token")

	a.type1("not a token")
	a.keys("enter")
	a.mustShow("That is not a bot token")
	if bot != nil {
		t.Fatal("it was tried anyway")
	}
	a.keys("ctrl+u")
	token := strings.Repeat("a", 26) + ".bcdefg." + strings.Repeat("h", 38)
	a.type1(token)
	if strings.Contains(a.screen(), "aaaa") {
		t.Error("the token can be read on the screen")
	}
	a.keys("enter")
	if bot == nil || bot.token != token {
		t.Fatal("the bot was not started with the token")
	}
	b, _ := os.ReadFile(filepath.Join(a.m.opt.Config.DataDir, ".env"))
	if !strings.Contains(string(b), "DISCORD_BOT_TOKEN="+token) {
		t.Error("the token was not kept")
	}

	// Discord says no: back to the field, with the reason.
	tell(core.Event{Kind: core.EventConn, Err: refusedToken{}})
	a.mustShow("Discord does not accept this token", "Bot token")

	a.type1(token)
	a.keys("enter")
	tell(core.Event{Kind: core.EventConn, On: true})
	a.mustShow("The bot is in no server yet", "client_id=900")

	a.keys("ctrl+k")
	a.type1("bot can see")
	a.mustShow("What the Discord bot can see")
	a.keys("enter")
	a.mustShow("not your own account", "Copy the link that adds the bot")
}

type refusedToken struct{}

func (refusedToken) Error() string { return "Discord does not accept this token" }
func (refusedToken) Unwrap() error { return core.ErrNeedsLink }

func TestDiscordStateWithoutAWayToSetItUp(t *testing.T) {
	a := newApp(t, 80, 24, core.PlatformLocal)
	a.m.opt.Config = &config.Config{DataDir: t.TempDir()}
	a.keys("5")
	a.mustShow("Discord is not set up", "without --demo")
}

// All five services fit on the smallest screens in every theme.
func TestHomeHasRoomForAllServices(t *testing.T) {
	for _, l := range looks() {
		for _, size := range [][2]int{{80, 24}, {100, 30}, {120, 26}, {145, 42}} {
			a := newApp(t, size[0], size[1], allPlatforms...)
			a.m.setTheme(l.theme, l.mode)
			a.mustShow("Inbox", "Telegram", "WhatsApp", "Local", "Discord")
			a.clickZone("card", 4)
			if a.m.plat != core.PlatformDiscord {
				t.Errorf("%v %v: the fifth card does not open Discord", l, size)
			}
		}
	}
}
