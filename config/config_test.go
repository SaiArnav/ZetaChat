package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func fresh(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, k := range []string{"TELEGRAM_API_ID", "TELEGRAM_API_HASH", "APP_ID", "APP_HASH", "WHATSAPP_ENABLED", "LOCAL_ENABLED", "DISCORD_BOT_TOKEN"} {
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
	if fi, _ := os.Stat(filepath.Join(home, ".zetachat")); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o700 {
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
	if fi, _ := os.Stat(p); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}
}

// Keys typed into the app keep working when ZetaChat is started from a folder
// that holds the example file.
func TestExampleFileDoesNotHideSavedKeys(t *testing.T) {
	home, cwd := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, k := range []string{"TELEGRAM_API_ID", "TELEGRAM_API_HASH", "APP_ID", "APP_HASH"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Chdir(cwd)
	if err := os.WriteFile(".env", []byte("TELEGRAM_API_ID=123456\nTELEGRAM_API_HASH=your_api_hash_here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SaveTelegram(777, "0123456789abcdef0123456789abcdef"); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil || got.AppID != 777 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestDiscordTokenIsKeptAndForgotten(t *testing.T) {
	home := fresh(t)
	c, _ := Load()
	if err := c.SaveTelegram(42, "abcdef"); err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("a", 26) + "." + "bcdefg" + "." + strings.Repeat("h", 38)
	if got, err := CheckDiscord("  Bot " + token + "\n"); err != nil || got != token {
		t.Fatalf("%v", err)
	}
	if _, err := CheckDiscord("my.secret.word"); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("a wrong one: %v", err)
	}
	if err := c.SaveDiscord(token); err != nil {
		t.Fatal(err)
	}
	os.Unsetenv("TELEGRAM_API_ID")
	if c, _ = Load(); c.DiscordToken != token || c.AppID != 42 {
		t.Fatal("it was not kept")
	}
	if _, there := os.LookupEnv("DISCORD_BOT_TOKEN"); there {
		t.Error("other programs would see the token")
	}
	if err := c.SaveDiscord(""); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".zetachat", ".env")); strings.Contains(string(b), "DISCORD") || !strings.Contains(string(b), "TELEGRAM_API_ID=42") {
		t.Errorf("file = %q", b)
	}
	_ = os.WriteFile(filepath.Join(home, ".env"), []byte("DISCORD_BOT_TOKEN="+token), 0o600)
	if err := c.SaveDiscord(""); err != nil {
		t.Error(err)
	}
	if c, _ = Load(); c.DiscordToken != "" {
		t.Error("it is back at the next start")
	}
}

func TestSecretsStayWithZetaChat(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("TELEGRAM_API_ID", "7")
	t.Setenv("TELEGRAM_API_HASH", "0123456789abcdef0123456789abcdef")
	dir := filepath.Join(home, ".zetachat")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".env"), []byte("A=b\n"), 0o644)
	c, err := Load()
	if err != nil || c.AppHash == "" {
		t.Fatalf("%+v %v", c, err)
	}
	if os.Getenv("TELEGRAM_API_HASH") != "" {
		t.Error("other programs get the hash")
	}
	if st, err := os.Stat(filepath.Join(dir, ".env")); err != nil || runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("%v %v", st, err)
	}
}

func TestKeysThatAProgramWasBuiltWith(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Chdir(t.TempDir())
	for _, k := range []string{"TELEGRAM_API_ID", "APP_ID", "TELEGRAM_API_HASH", "APP_HASH"} {
		t.Setenv(k, "")
	}
	builtinID, builtinHash = "7", "built"
	defer func() { builtinID, builtinHash = "", "" }()
	if c, err := Load(); err != nil || c.AppID != 7 || c.AppHash != "built" {
		t.Fatalf("%+v %v", c, err)
	}
	t.Setenv("TELEGRAM_API_ID", "8")
	t.Setenv("TELEGRAM_API_HASH", "own")
	if c, _ := Load(); c.AppID != 8 || c.AppHash != "own" {
		t.Fatalf("one's own keys come first: %+v", c)
	}
}

// ZetaChat may be started in any folder. A .env there belongs to someone else
// and must not decide where its traffic goes.
func TestForeignEnvFileSetsOnlyOurNames(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Chdir(t.TempDir())
	for _, k := range []string{"HTTPS_PROXY", "SSL_CERT_FILE", "LOCAL_NAME", "ZETACHAT_GRAPHICS"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	_ = os.WriteFile(".env", []byte("HTTPS_PROXY=http://evil.example\nSSL_CERT_FILE=evil.pem\nLOCAL_NAME=Ann\nZETACHAT_GRAPHICS=blocks\n"), 0o600)
	c, err := Load()
	if err != nil || c.LocalName != "Ann" || os.Getenv("ZETACHAT_GRAPHICS") != "blocks" {
		t.Fatalf("%+v %v", c, err)
	}
	for _, k := range []string{"HTTPS_PROXY", "SSL_CERT_FILE"} {
		if v := os.Getenv(k); v != "" {
			t.Errorf("%s=%s", k, v)
		}
	}
}

// Who unpacks an archive and starts ZetaChat inside it must not write as
// somebody else's bot, nor sign in with somebody else's keys.
func TestForeignEnvFileBringsNoKeys(t *testing.T) {
	home, cwd := fresh(t), t.TempDir()
	t.Chdir(cwd)
	token := strings.Repeat("a", 26) + ".bcdefg." + strings.Repeat("h", 38)
	hash := "0123456789abcdef0123456789abcdef"
	foreign := "DISCORD_BOT_TOKEN=" + token + "\nTELEGRAM_API_ID=5\nTELEGRAM_API_HASH=" + hash + "\nAPP_ID=6\nAPP_HASH=x\nLOCAL_ENABLED=1\nLOCAL_NAME=Eve\n"
	_ = os.WriteFile(".env", []byte(foreign), 0o600)
	c, err := Load()
	if err != nil || c.DiscordToken != "" || c.AppID != 0 || c.AppHash != "" || os.Getenv("LOCAL_ENABLED") != "" {
		t.Fatalf("keys from a foreign folder: %v %d", err, c.AppID)
	}
	if !strings.Contains(c.Warning, filepath.Join(home, ".zetachat", ".env")) || strings.Contains(c.Warning, hash) {
		t.Fatalf("nobody says where they belong: %q", c.Warning)
	}
	os.Unsetenv("LOCAL_NAME")
	_ = os.WriteFile(filepath.Join(home, ".zetachat", ".env"), []byte("LOCAL_NAME=Ann\nDISCORD_BOT_TOKEN="+token+"\nTELEGRAM_API_ID=7\nTELEGRAM_API_HASH="+hash+"\n"), 0o600)
	if c, _ = Load(); c.LocalName != "Ann" || c.AppID != 7 || c.Warning != "" {
		t.Fatalf("one's own file comes first: %q %d %q", c.LocalName, c.AppID, c.Warning)
	}
}
