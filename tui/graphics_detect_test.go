package tui

import "testing"

func TestDetectGraphicsMatrix(t *testing.T) {
	cases := []struct {
		name, goos, render string
		env                map[string]string
		ancestors          []string
		want               string
	}{
		{"WT auto", "windows", "auto", map[string]string{"WT_SESSION": "x"}, nil, "sixel"},
		{"WT profile only", "windows", "auto", map[string]string{"WT_PROFILE_ID": "x"}, nil, "sixel"},
		{"WT stale saved cells", "windows", "cells", map[string]string{"WT_SESSION": "x"}, nil, "sixel"},
		{"WT opt out", "windows", "auto", map[string]string{"WT_SESSION": "x", "ZETACHAT_RENDER": "cells"}, nil, ""},
		{"kitty", "linux", "auto", map[string]string{"KITTY_WINDOW_ID": "1"}, nil, "kitty"},
		{"wezterm", "linux", "auto", map[string]string{"TERM_PROGRAM": "WezTerm"}, nil, "sixel"},
		{"forced graphics", "linux", "graphics", map[string]string{}, nil, "sixel"},
		{"plain console auto", "linux", "auto", map[string]string{}, nil, ""},
		{"plain console cells", "linux", "cells", map[string]string{}, nil, ""},
		{"WT ancestor no env", "windows", "auto", map[string]string{}, []string{"cmd.exe", "OpenConsole.exe", "WindowsTerminal.exe"}, "sixel"},
		{"WT ancestor stale cells", "windows", "cells", map[string]string{}, []string{"powershell.exe", "WindowsTerminal.exe"}, "sixel"},
		{"launcher signal", "windows", "auto", map[string]string{"ZETACHAT_IN_WT": "1"}, nil, "sixel"},
		{"conhost ancestor", "windows", "auto", map[string]string{}, []string{"cmd.exe", "conhost.exe", "explorer.exe"}, ""},
		{"wezterm ancestor", "linux", "auto", map[string]string{}, []string{"wezterm-gui.exe"}, "sixel"},
		{"windows no signals auto", "windows", "auto", map[string]string{}, nil, "sixel"},
		{"windows no signals stale cells", "windows", "cells", map[string]string{}, nil, "sixel"},
		{"windows explorer ancestor", "windows", "auto", map[string]string{}, []string{"cmd.exe", "explorer.exe"}, "sixel"},
		{"windows conhost only", "windows", "auto", map[string]string{}, []string{"cmd.exe", "conhost.exe", "explorer.exe"}, ""},
		{"windows conhost plus WT", "windows", "auto", map[string]string{}, []string{"cmd.exe", "conhost.exe", "OpenConsole.exe", "WindowsTerminal.exe"}, "sixel"},
		{"windows opt out", "windows", "auto", map[string]string{"ZETACHAT_RENDER": "cells"}, nil, ""},
		{"linux no signals", "linux", "auto", map[string]string{}, nil, ""},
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
