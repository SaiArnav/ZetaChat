package tui

import "testing"

func TestDetectGraphicsMatrix(t *testing.T) {
	cases := []struct {
		name, goos, render string
		env                map[string]string
		ancestors          []string
		want               string
	}{		{"WT auto normal cells", "windows", "auto", map[string]string{"WT_SESSION": "x"}, nil, ""},
		{"WT profile normal cells", "windows", "auto", map[string]string{"WT_PROFILE_ID": "x"}, nil, ""},
		{"WT graphics setting still normal", "windows", "graphics", map[string]string{"WT_SESSION": "x"}, nil, ""},
		{"WT sixel opt-in", "windows", "auto", map[string]string{"WT_SESSION": "x", "ZETACHAT_RENDER": "sixel"}, nil, "sixel"},
		{"WT opt out", "windows", "auto", map[string]string{"WT_SESSION": "x", "ZETACHAT_RENDER": "cells"}, nil, ""},
		{"kitty", "linux", "auto", map[string]string{"KITTY_WINDOW_ID": "1"}, nil, "kitty"},
		{"ghostty", "darwin", "auto", map[string]string{"TERM_PROGRAM": "ghostty"}, nil, "kitty"},
		{"kitty saved cells", "linux", "cells", map[string]string{"KITTY_WINDOW_ID": "1"}, nil, ""},
		{"wezterm normal cells", "linux", "auto", map[string]string{"TERM_PROGRAM": "WezTerm"}, nil, ""},
		{"wezterm graphics opt-in", "linux", "graphics", map[string]string{"TERM_PROGRAM": "WezTerm"}, nil, "sixel"},
		{"sixel env opt-in linux", "linux", "auto", map[string]string{"ZETACHAT_RENDER": "sixel"}, nil, "sixel"},
		{"plain console auto", "linux", "auto", map[string]string{}, nil, ""},
		{"windows no signals", "windows", "auto", map[string]string{}, nil, ""},
		{"windows conhost", "windows", "auto", map[string]string{}, []string{"cmd.exe", "conhost.exe"}, ""},
	}
	for _, tc := range cases {
		proto, reason := detectGraphics(tc.goos, tc.render, func(k string) string { return tc.env[k] }, tc.ancestors)
		if proto != tc.want {
			t.Errorf("%s: proto=%q want %q (reason %q)", tc.name, proto, tc.want, reason)
		}
		if reason == "" {
			t.Errorf("%s: empty reason", tc.name)
		}
	}
}
