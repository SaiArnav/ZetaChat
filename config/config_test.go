package config

import (
	"os"
	"path/filepath"
	"testing"
)

func fresh(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, k := range []string{"TELEGRAM_API_ID", "TELEGRAM_API_HASH", "APP_ID", "APP_HASH", "WHATSAPP_ENABLED", "LOCAL_ENABLED"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Chdir(home)
	return home
}

func TestNothingConfiguredStillStarts(t *testing.T) {
	home := fresh(t)
	t.Setenv("WHATSAPP_ENABLED", "0")
	t.Setenv("LOCAL_ENABLED", "0")
	c, err := Load()
	if err != nil || c.AppID != 0 {
		t.Fatalf("%+v %v", c, err)
	}
	if fi, _ := os.Stat(filepath.Join(home, ".zetachat")); fi.Mode().Perm() != 0o700 {
		t.Fatalf("data folder is readable by others: %v", fi.Mode())
	}
}

func TestBadAPIIDIsAWarningNotACrash(t *testing.T) {
	fresh(t)
	t.Setenv("TELEGRAM_API_ID", "abc")
	c, err := Load()
	if err != nil || c.Warning == "" || c.AppID != 0 {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestSaveTelegramKeepsOtherLines(t *testing.T) {
	home := fresh(t)
	p := filepath.Join(home, ".zetachat", ".env")
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	_ = os.WriteFile(p, []byte("LOCAL_NAME=Sai\nTELEGRAM_API_ID=1\n"), 0o644)
	c, _ := Load()
	if err := c.SaveTelegram(42, "abcdef"); err != nil {
		t.Fatal(err)
	}
	os.Unsetenv("TELEGRAM_API_ID")
	os.Unsetenv("LOCAL_NAME")
	c, err := Load()
	if err != nil || c.AppID != 42 || c.AppHash != "abcdef" || c.LocalName != "Sai" {
		t.Fatalf("%+v %v", c, err)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
}
