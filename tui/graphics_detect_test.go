package tui

import "testing"

func TestDetectGraphicsMatrix(t *testing.T) {
	cases := []struct {
		name, render string
		env          map[string]string
		want         string
	}{
		{"WT auto", "auto", map[string]string{"WT_SESSION": "x"}, "sixel"},
		{"WT profile only", "auto", map[string]string{"WT_PROFILE_ID": "x"}, "sixel"},
		{"WT stale saved cells", "cells", map[string]string{"WT_SESSION": "x"}, "sixel"},
		{"WT opt out", "auto", map[string]string{"WT_SESSION": "x", "ZETACHAT_RENDER": "cells"}, ""},
		{"kitty", "auto", map[string]string{"KITTY_WINDOW_ID": "1"}, "kitty"},
		{"wezterm", "auto", map[string]string{"TERM_PROGRAM": "WezTerm"}, "sixel"},
		{"forced graphics", "graphics", map[string]string{}, "sixel"},
		{"plain console auto", "auto", map[string]string{}, ""},
		{"plain console cells", "cells", map[string]string{}, ""},
	}
	for _, tc := range cases {
		proto, reason := detectGraphics(tc.render, func(k string) string { return tc.env[k] })
		if proto != tc.want {
			t.Errorf("%s: proto=%q want %q (reason %q)", tc.name, proto, tc.want, reason)
		}
		if reason == "" {
			t.Errorf("%s: empty reason", tc.name)
		}
	}
}
