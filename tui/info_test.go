package tui

import (
	"strings"
	"testing"

	"github.com/SaiArnav/ZetaChat/core"
)

func TestChatSubtitleShowsNumber(t *testing.T) {
	dm := core.Chat{Platform: core.PlatformWhatsApp, Name: "Priya Sharma", Phone: "+919876543210"}
	if got := chatSubtitle(dm); got != "WhatsApp · +919876543210" {
		t.Errorf("dm subtitle = %q, want name's number shown", got)
	}
	// Name already is the number: don't repeat it.
	numOnly := core.Chat{Platform: core.PlatformWhatsApp, Name: "+919876543210", Phone: "+919876543210"}
	if got := chatSubtitle(numOnly); got != "WhatsApp" {
		t.Errorf("number-only subtitle = %q", got)
	}
	group := core.Chat{Platform: core.PlatformWhatsApp, Name: "Family", IsGroup: true}
	if got := chatSubtitle(group); got != "WhatsApp · group" {
		t.Errorf("group subtitle = %q", got)
	}
}

func TestInfoPanelShowsPhoneNumber(t *testing.T) {
	m := goldenModel(160, 45)
	m.chats[0].Platform = core.PlatformWhatsApp
	m.chats[0].Phone = "+919876543210"
	out := m.View()
	for _, want := range []string{"Priya Sharma", "WhatsApp · +919876543210", "+919876543210"} {
		if !strings.Contains(out, want) {
			t.Errorf("160-col view missing %q", want)
		}
	}
	// Narrow: info panel collapses, frame must stay exact-width.
	m = goldenModel(80, 24)
	m.chats[0].Platform = core.PlatformWhatsApp
	m.chats[0].Phone = "+919876543210"
	for i, ln := range strings.Split(m.View(), "\n") {
		if got := displayWidth(ln); got != 80 {
			t.Errorf("80-col line %d width %d, want 80", i, got)
		}
	}
}
