package tui

import (
	"context"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/storage"
)

// The computers of the CI are slow at times: what a test sees must not hang on that.
func TestTestsWaitForASlowSend(t *testing.T) {
	a := newApp(t, 120, 35, allPlatforms...)
	a.open(wa, "mum")
	quick := a.m.worker.Send[wa]
	a.m.worker.Send[wa] = func(ctx context.Context, it storage.OutboxItem) error {
		time.Sleep(400 * time.Millisecond)
		return quick(ctx, it)
	}
	a.typeText("hello")
	a.send(tea.KeyMsg{Type: tea.KeyEnter})
	a.settle()
	if m := a.lastMsg(); m.Status != core.StatusSent {
		t.Fatalf("%+v", m)
	}
}
