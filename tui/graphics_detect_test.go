package tui

import "testing"

func TestDetectGraphicsMatrix(t *testing.T) {
	cases := []struct {
		name, render string
		env          map[string]string
		ancestors    []string
		want         string
	}{
		{"WT auto", "auto", map[string]string{"WT_SESSION": "x"}, nil, "sixel"},
		{"WT profile only", "auto", map[string]string{"WT_PROFILE_ID": "x"}, nil, "sixel"},
		{"WT stale saved cells", "cells", map[string]string{"WT_SESSION": "x"}, nil, "sixel"},
		{"WT opt out", "auto", map[string]string{"WT_SESSION": "x", "ZETACHAT_RENDER": "cells"}, nil, ""},
		{"kitty", "auto", map[string]string{"KITTY_WINDOW_ID": "1"}, nil, "kitty"},
		{"wezterm", "auto", map[string]string{"TERM_PROGRAM": "WezTerm"}, nil, "sixel"},
		{"forced graphics", "graphics", map[string]string{}, nil, "sixel"},
		{"plain console auto", "auto", map[string]string{}, nil, ""},
		{"plain console cells", "cells", map[string]string{}, nil, ""},
		{"WT ancestor no env", "auto", map[string]string{}, []string{"cmd.exe", "OpenConsole.exe", "WindowsTerminal.exe"}, "sixel"},
		{"WT ancestor stale cells", "cells", map[string]string{}, []string{"powershell.exe", "WindowsTerminal.exe"}, "sixel"},
		{"launcher signal", "auto", map[string]string{"ZETACHAT_IN_WT": "1"}, nil, "sixel"},
		{"conhost ancestor", "auto", map[string]string{}, []string{"cmd.exe", "conhost.exe", "explorer.exe"}, ""},
		{"wezterm ancestor", "auto", map[string]string{}, []string{"wezterm-gui.exe"}, "sixel"},
	}
	for _, tc := range cases {
		proto, reason := detectGraphics(tc.render, func(k string) string { return tc.env[k] }, tc.ancestors)
		if proto != tc.want {
			t.Errorf("%s: proto=%q want %q (reason %q)", tc.name, proto, tc.want, reason)
		}
		if reason == "" {
			t.Errorf("%s: empty reason", tc.name)
		}
	}
}
