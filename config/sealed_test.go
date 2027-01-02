package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SaiArnav/ZetaChat/internal/vault"
)

func TestKeysLeaveTheEnvFile(t *testing.T) {
	home := fresh(t)
	t.Setenv("LOCAL_NAME", "")
	hash, token := strings.Repeat("ab", 16), strings.Repeat("x", 30)+".abcdef."+strings.Repeat("y", 30)
	dir := filepath.Join(home, ".zetachat")
	_ = os.MkdirAll(dir, 0o700)
	env := filepath.Join(dir, ".env")
	_ = os.WriteFile(env, []byte("# mine\nTELEGRAM_API_ID=77\nTELEGRAM_API_HASH="+hash+"\nDISCORD_BOT_TOKEN="+token+"\nLOCAL_NAME=Sai\n"), 0o600)
	load := func() *Config {
		t.Helper()
		for _, k := range ours {
			os.Unsetenv(k)
		}
		c, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	right := func(c *Config) {
		t.Helper()
		if c.AppID != 77 || c.AppHash != hash || c.DiscordToken != token || c.LocalName != "Sai" || c.Warning != "" {
			t.Fatalf("%d %v %v %q %q", c.AppID, c.AppHash == hash, c.DiscordToken == token, c.LocalName, c.Warning)
		}
	}
	right(load()) // no keyring: as before
	if b, _ := os.ReadFile(env); !strings.Contains(string(b), token) {
		t.Fatal("moved without a keyring")
	}

	vault.Pretend(t)
	for range 2 {
		right(load())
	}
	b, _ := os.ReadFile(env)
	s, _ := os.ReadFile(sealedPath(dir))
	if all := string(b) + string(s); strings.Contains(all, token) || strings.Contains(all, hash) || !strings.Contains(string(b), "# mine\n") || !strings.Contains(string(b), "LOCAL_NAME=Sai") {
		t.Fatal(string(b))
	}

	c := load()
	if err := c.SaveDiscord(""); err != nil {
		t.Fatal(err)
	}
	if c = load(); c.DiscordToken != "" || c.AppHash != hash {
		t.Fatal("only the token goes")
	}
	// Typed into .env by hand: the newer one counts.
	_ = os.WriteFile(env, []byte("TELEGRAM_API_ID=78\nTELEGRAM_API_HASH="+hash+"\n"), 0o600)
	if c = load(); c.AppID != 78 {
		t.Fatal(c.AppID)
	}
	if c = load(); c.AppID != 78 {
		t.Fatal(c.AppID)
	}

	vault.Forget() // the keyring is away
	if c = load(); c.AppHash != "" || c.Warning == "" {
		t.Fatalf("%q", c.Warning)
	}
}
