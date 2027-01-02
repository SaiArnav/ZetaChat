package config

import (
	"bufio"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Config holds ZetaChat's runtime settings.
type Config struct {
	// AppID / AppHash are Telegram API credentials (from my.telegram.org).
	AppID   int
	AppHash string

	// DiscordToken belongs to a bot, never to a personal account.
	DiscordToken string

	// WhatsAppEnabled can be set to "0"/"false" to skip the WhatsApp
	// adapter. WhatsApp needs no credentials — it links by QR code.
	WhatsAppEnabled bool

	// LocalEnabled: offline LAN mode may be used (LOCAL_ENABLED=0 forbids it).
	// LocalForced: it is on whatever the settings say (LOCAL_ENABLED=1).
	LocalEnabled, LocalForced bool
	// LocalName overrides the Local display name (LOCAL_NAME).
	LocalName string

	// ConfirmSend makes the TUI ask for explicit confirmation before
	// delivering every message (ZETACHAT_CONFIRM_SEND=1). The core
	// GateSend choke point stays available for agent layers regardless.
	ConfirmSend bool

	// DataDir is where the SQLite cache + sessions live.
	DataDir string

	// SessionPath is where the Telegram session file is stored.
	SessionPath string

	// Warning is a setting that was ignored, for the UI to mention.
	Warning string
}

// Default returns a config with sane defaults, creating dirs if needed.
func Default() (*Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dataDir := filepath.Join(home, ".zetachat")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	_ = os.Chmod(dataDir, 0o700) // created world-readable by older versions
	sessionDir := filepath.Join(dataDir, "sessions")
	if err := os.MkdirAll(sessionDir, 0o700); err != nil {
		return nil, err
	}
	return &Config{
		DataDir:     dataDir,
		SessionPath: filepath.Join(sessionDir, "telegram.json"),
	}, nil
}

// The publisher's own Telegram keys, set with -ldflags -X (docs/official.md) and
// never in the source.
var builtinID, builtinHash string

// Load reads .env files (findDotEnv) for TELEGRAM_API_ID / TELEGRAM_API_HASH,
// then falls back to environment variables APP_ID / APP_HASH for
// backward compatibility with the original .env format.
func Load() (*Config, error) {
	cfg, err := Default()
	if err != nil {
		return nil, err
	}

	_ = os.Chmod(filepath.Join(cfg.DataDir, ".env"), 0o600) // it may have been written by hand
	cfg.moveKeys()
	env, passed := findDotEnv()
	mergeEnv(env)
	if _, err := readSealed(cfg.DataDir); err != nil {
		cfg.Warning = "The saved keys for Telegram and Discord cannot be opened: " + err.Error()
	}
	if passed {
		cfg.Warning = "The keys in the file .env of this folder are no longer used, because anybody can put such a file into a folder. If they are yours, move them to " + filepath.Join(cfg.DataDir, ".env")
	}

	appID, err := envInt("TELEGRAM_API_ID", "APP_ID")
	if err != nil {
		cfg.Warning = err.Error() + " is not a number, so Telegram is not set up"
	}
	appHash := envStr("TELEGRAM_API_HASH", "APP_HASH")
	if appID == 0 && appHash == "" { // what a published program was built with
		if appID, _ = strconv.Atoi(builtinID); appID != 0 {
			appHash = builtinHash
		}
	}
	for _, k := range []string{"TELEGRAM_API_HASH", "APP_HASH"} { // programs that ZetaChat starts need not see it
		os.Unsetenv(k)
	}

	switch strings.ToLower(envStr("WHATSAPP_ENABLED")) {
	case "0", "false", "no", "off":
		cfg.WhatsAppEnabled = false
	default:
		cfg.WhatsAppEnabled = true
	}

	switch strings.ToLower(envStr("LOCAL_ENABLED")) {
	case "0", "false", "no", "off":
		cfg.LocalEnabled = false
	case "1", "true", "yes", "on":
		cfg.LocalEnabled, cfg.LocalForced = true, true
	default:
		cfg.LocalEnabled = true
	}
	cfg.LocalName = envStr("LOCAL_NAME")

	switch strings.ToLower(envStr("ZETACHAT_CONFIRM_SEND")) {
	case "1", "true", "yes", "on":
		cfg.ConfirmSend = true
	}

	cfg.DiscordToken = envStr("DISCORD_BOT_TOKEN")
	os.Unsetenv("DISCORD_BOT_TOKEN") // programs that ZetaChat starts need not see it
	cfg.AppID = appID
	cfg.AppHash = appHash
	return cfg, nil
}

// SaveTelegram stores API credentials entered in the app.
func (c *Config) SaveTelegram(id int, hash string) error {
	if err := c.save(map[string]string{"TELEGRAM_API_ID": strconv.Itoa(id), "TELEGRAM_API_HASH": hash}); err != nil {
		return err
	}
	c.AppID, c.AppHash = id, hash
	return nil
}

// SaveDiscord stores the bot's token; "" takes it out.
func (c *Config) SaveDiscord(token string) error {
	if err := c.save(map[string]string{"DISCORD_BOT_TOKEN": token}); err != nil {
		return err
	}
	c.DiscordToken = token
	if env, _ := findDotEnv(); token == "" && env["DISCORD_BOT_TOKEN"] != "" {
		return errors.New("The token also stands in another file named .env, next to ZetaChat. Take the line DISCORD_BOT_TOKEN out of it")
	}
	return nil
}

// CheckDiscord returns a token without what people copy along with it, or
// says what is wrong. It never repeats the token.
func CheckDiscord(s string) (string, error) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "Bot "))
	p := strings.Split(s, ".")
	if len(p) != 3 || len(s) < 50 || strings.ContainsAny(s, " \t\"'=#") {
		return "", errors.New("That is not a bot token. It has three parts with dots between them, and is on the page Bot, under Reset Token")
	}
	return s, nil
}

// saveEnv puts values into ZetaChat's own .env file, "" takes one out.
func (c *Config) saveEnv(set map[string]string) error {
	path := filepath.Join(c.DataDir, ".env")
	var keep []string
	if b, err := os.ReadFile(path); err == nil {
		for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
			k, _, _ := strings.Cut(l, "=")
			if _, ours := set[strings.TrimSpace(k)]; !ours {
				keep = append(keep, l)
			}
		}
	}
	if len(keep) == 0 && !slices.ContainsFunc(slices.Collect(maps.Values(set)), func(v string) bool { return v != "" }) {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil // nothing is left to say in it
	}
	for _, k := range slices.Sorted(maps.Keys(set)) {
		if set[k] != "" {
			keep = append(keep, k+"="+set[k])
		}
	}
	keep = append(keep, "")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(keep, "\n")), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// findDotEnv merges the .env files in ~/.zetachat, next to the executable and
// in the current directory. The first one to set a value wins. The current
// directory can belong to anybody, so a file there sets only harmless values;
// passed is true if it holds keys that are needed and were passed over.
func findDotEnv() (out map[string]string, passed bool) {
	var own []map[string]string
	if home, err := os.UserHomeDir(); err == nil {
		dir := filepath.Join(home, ".zetachat")
		mine := readDotEnv(filepath.Join(dir, ".env"))
		sealed, _ := readSealed(dir)
		for _, k := range sealedNames {
			if mine[k] == "" && sealed[k] != "" {
				mine[k] = sealed[k]
			}
		}
		own = append(own, mine)
	}
	if exe, err := os.Executable(); err == nil {
		own = append(own, readDotEnv(filepath.Join(filepath.Dir(exe), ".env")))
	}
	out = map[string]string{}
	for _, f := range own {
		for k, v := range f {
			if _, ok := out[k]; !ok {
				out[k] = v
			}
		}
	}
	// A half-filled or example file must not hide keys that work.
	works := func(f map[string]string) bool {
		return CheckTelegram(f["TELEGRAM_API_ID"], f["TELEGRAM_API_HASH"]) == nil
	}
	for _, f := range own {
		if works(f) {
			out["TELEGRAM_API_ID"], out["TELEGRAM_API_HASH"] = f["TELEGRAM_API_ID"], f["TELEGRAM_API_HASH"]
			break
		}
	}
	here := readDotEnv(".env")
	for _, k := range harmless {
		if v, ok := here[k]; ok && out[k] == "" {
			out[k] = v
		}
	}
	if _, err := CheckDiscord(here["DISCORD_BOT_TOKEN"]); err == nil && out["DISCORD_BOT_TOKEN"] == "" {
		passed = true
	}
	return out, passed || works(here) && !works(out)
}

// CheckTelegram says what is wrong with API credentials, if anything.
func CheckTelegram(id, hash string) error {
	if n, err := strconv.Atoi(id); err != nil || n <= 0 {
		return errors.New("The API ID has only digits")
	}
	if b, err := hex.DecodeString(hash); err != nil || len(b) != 16 {
		return errors.New("The API hash has 32 characters, only 0 to 9 and a to f")
	}
	return nil
}

func readDotEnv(path string) map[string]string {
	env := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return env
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		env[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return env
}

// ours are the names that a .env file may set: no proxy and no certificate.
var ours = []string{"TELEGRAM_API_ID", "TELEGRAM_API_HASH", "APP_ID", "APP_HASH", "DISCORD_BOT_TOKEN",
	"WHATSAPP_ENABLED", "LOCAL_ENABLED", "LOCAL_NAME", "ZETACHAT_CONFIRM_SEND", "ZETACHAT_GRAPHICS"}

// harmless are those that a file in any folder may set.
var harmless = []string{"WHATSAPP_ENABLED", "LOCAL_NAME", "ZETACHAT_CONFIRM_SEND", "ZETACHAT_GRAPHICS"}

// mergeEnv folds .env values into the real environment only when the real
// environment variable is not already set (dotenv never overrides).
func mergeEnv(fromDotEnv map[string]string) {
	for k, v := range fromDotEnv {
		if !slices.Contains(ours, k) {
			continue
		}
		if _, ok := os.LookupEnv(k); !ok {
			os.Setenv(k, v)
		}
	}
}

func envInt(keys ...string) (int, error) {
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok && v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return 0, fmt.Errorf("%s=%q", k, v)
			}
			return n, nil
		}
	}
	return 0, nil
}

func envStr(keys ...string) string {
	for _, k := range keys {
		if v, ok := os.LookupEnv(k); ok && v != "" {
			return v
		}
	}
	return ""
}
