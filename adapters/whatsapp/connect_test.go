package whatsapp

import (
	"testing"

	"go.mau.fi/whatsmeow/types/events"
)

// whatsmeow dispatches a pointer. Matching the value type meant an
// already-linked session never became ready after a relaunch.
func TestConnectedEventMarksReady(t *testing.T) {
	a := New(t.TempDir() + "/wa.db")
	a.onEvent(&events.Connected{})
	select {
	case <-a.Ready():
	default:
		t.Fatal("adapter not ready after *events.Connected")
	}
	if err := a.AuthErr(); err != nil {
		t.Fatal(err)
	}
}
