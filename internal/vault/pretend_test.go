//go:build !windows

package vault

import (
	"errors"
	"testing"

	"github.com/zalando/go-keyring"
)

func pretend(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/nowhere")
	keyring.MockInit()
}

func TestNoKeyringIsSaid(t *testing.T) {
	pretend(t)
	keyring.MockInitWithError(errors.New("locked"))
	Start()
	if On() || Problem() == nil {
		t.Fatal("claims to encrypt")
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if bus() {
		t.Fatal("there is no bus")
	}
}
