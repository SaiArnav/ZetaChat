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
		if n := strings.Count(s, "(A;"); n != 2 || !strings.Contains(s, me.User.Sid.String()) && !strings.Contains(s, ";LA)") || !strings.Contains(s, ";SY)") {
			t.Errorf("%s: %s", filepath.Base(p), s)
		}
		if b, err := os.ReadFile(p); p != dir && (err != nil || len(b) != 1) {
			t.Error("we are locked out ourselves", err)
		}
	}
}
