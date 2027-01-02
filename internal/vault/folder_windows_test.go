package vault

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestFolderIsOnlyForThisAccount(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.txt")
	if err := os.WriteFile(old, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Folder(dir); err != nil {
			t.Fatal(err)
		}
	}
	fresh := filepath.Join(dir, "fresh.txt")
	if err := os.WriteFile(fresh, []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	me, _ := windows.GetCurrentProcessToken().GetTokenUser()
	for _, p := range []string{dir, old, fresh} {
		sd, err := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		s := sd.String()
		// Windows may write one entry as two, so what counts is who is named.
		mine, system := false, false
		for _, e := range strings.Split(s, "(")[1:] {
			who := strings.TrimSuffix(e[strings.LastIndex(e, ";")+1:], ")")
			switch {
			case !strings.HasPrefix(e, "A;"):
				t.Errorf("%s: %s", filepath.Base(p), s)
			case who == me.User.Sid.String() || who == "LA" && strings.HasSuffix(me.User.Sid.String(), "-500"):
				mine = true
			case who == "SY":
				system = true
			default:
				t.Errorf("%s: %s may read it: %s", filepath.Base(p), who, s)
			}
		}
		if !mine || !system {
			t.Errorf("%s: %s", filepath.Base(p), s)
		}
		if b, err := os.ReadFile(p); p != dir && (err != nil || len(b) != 1) {
			t.Error("we are locked out ourselves", err)
		}
	}
}
