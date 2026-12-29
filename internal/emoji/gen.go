//go:build ignore

// gen writes emoji.tsv from the npm package emojibase-data (MIT licence):
//
//	npm pack emojibase-data@18.0.0 && tar xzf emojibase-data-18.0.0.tgz
//	go run gen.go package > emoji.tsv
//
// Columns: emoji, group, name, short codes, five skin tones, keywords.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func read(name string, to any) {
	b, err := os.ReadFile(filepath.Join(os.Args[1], "en", name))
	if err == nil {
		err = json.Unmarshal(b, to)
	}
	if err != nil {
		panic(err)
	}
}

// list reads "a" and ["a", "b"].
func list(r json.RawMessage) (out []string) {
	var one string
	if json.Unmarshal(r, &one) == nil {
		return []string{one}
	}
	_ = json.Unmarshal(r, &out)
	return out
}

func main() {
	var all []struct {
		Emoji, Label, Hexcode string
		Group                 *int
		Order                 int
		Tags                  []string
		Skins                 []struct {
			Emoji string
			Tone  json.RawMessage
		}
	}
	read("data.json", &all)
	var github, own map[string]json.RawMessage
	read("shortcodes/github.json", &github)
	read("shortcodes/emojibase.json", &own)
	for _, e := range all {
		if e.Group == nil || *e.Group == 2 { // letters of flags, and the skin tones alone
			continue
		}
		codes := list(github[e.Hexcode])
		for _, c := range list(own[e.Hexcode]) {
			if !slices.Contains(codes, c) {
				codes = append(codes, c)
			}
		}
		tones := make([]string, 5)
		for _, s := range e.Skins {
			var n int
			if json.Unmarshal(s.Tone, &n) == nil && n > 0 {
				tones[n-1] = s.Emoji
			}
		}
		fmt.Printf("%s\t%d\t%s\t%s\t%s\t%s\n", e.Emoji, *e.Group, e.Label, strings.Join(codes, " "),
			strings.TrimSpace(strings.Join(tones, " ")), strings.Join(e.Tags, " "))
	}
}
