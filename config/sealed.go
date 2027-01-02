package config

import (
	"encoding/json"
	"errors"
	"log"
	"maps"
	"path/filepath"

	"github.com/SaiArnav/ZetaChat/internal/vault"
)

// sealedNames are the values that leave the file .env for an encrypted one.
// The ID is no secret, but the pair has to stay together.
var sealedNames = []string{"TELEGRAM_API_ID", "TELEGRAM_API_HASH", "DISCORD_BOT_TOKEN"}

func sealedPath(dataDir string) string { return filepath.Join(dataDir, "keys.sealed") }

func readSealed(dataDir string) (map[string]string, error) {
	out := map[string]string{}
	b, err := vault.Read(sealedPath(dataDir))
	if vault.Missing(err) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(b, &out)
}

// seal puts values into the encrypted file, "" takes one out.
func seal(dataDir string, set map[string]string) error {
	all, err := readSealed(dataDir)
	if err != nil {
		all = map[string]string{} // the old file is kept beside the new one
	}
	maps.Copy(all, set)
	maps.DeleteFunc(all, func(_, v string) bool { return v == "" })
	b, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return vault.Write(sealedPath(dataDir), b)
}

// moveKeys takes the keys out of .env. If that fails they stay there and count.
func (c *Config) moveKeys() {
	env := readDotEnv(filepath.Join(c.DataDir, ".env"))
	set := map[string]string{}
	if CheckTelegram(env["TELEGRAM_API_ID"], env["TELEGRAM_API_HASH"]) == nil {
		set["TELEGRAM_API_ID"], set["TELEGRAM_API_HASH"] = env["TELEGRAM_API_ID"], env["TELEGRAM_API_HASH"]
	}
	if t, err := CheckDiscord(env["DISCORD_BOT_TOKEN"]); err == nil {
		set["DISCORD_BOT_TOKEN"] = t
	}
	if len(set) == 0 || !vault.On() {
		return
	}
	if err := c.save(set); err != nil {
		log.Printf("keys could not be encrypted and stay in .env: %v", err)
	}
}

// save keeps values, encrypted where that is possible. "" takes one out.
func (c *Config) save(set map[string]string) error {
	if !vault.On() {
		return c.saveEnv(set)
	}
	if err := seal(c.DataDir, set); err != nil {
		return err
	}
	got, err := readSealed(c.DataDir)
	if err != nil {
		return err
	}
	gone := map[string]string{}
	for k, v := range set {
		if got[k] != v {
			return errors.New("the encrypted file reads back differently")
		}
		gone[k] = ""
	}
	return c.saveEnv(gone)
}
