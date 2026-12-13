package kitty

import (
	"errors"
	"testing"
)

func TestDetect(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		clients string
		pass    string
		err     error
		want    Support
	}{
		{"kitty term", map[string]string{"TERM": "xterm-kitty"}, "", "", nil, Support{true, false}},
		{"ghostty term", map[string]string{"TERM": "xterm-ghostty"}, "", "", nil, Support{true, false}},
		{"ghostty program", map[string]string{"TERM_PROGRAM": "ghostty"}, "", "", nil, Support{true, false}},
		{"kitty window id", map[string]string{"KITTY_WINDOW_ID": "3"}, "", "", nil, Support{true, false}},
		{"plain xterm", map[string]string{"TERM": "xterm-256color"}, "", "", nil, Support{false, false}},
		{"tmux on", map[string]string{"TMUX": "x"}, "xterm-ghostty\n", "on\n", nil, Support{true, true}},
		{"tmux all", map[string]string{"TMUX": "x"}, "xterm-ghostty\n", "all", nil, Support{true, true}},
		{"tmux passthrough off", map[string]string{"TMUX": "x"}, "xterm-ghostty\n", "off", nil, Support{false, true}},
		{"tmux mixed clients", map[string]string{"TMUX": "x"}, "xterm-ghostty\nxterm-256color\n", "on", nil, Support{false, true}},
		{"tmux no clients", map[string]string{"TMUX": "x"}, "", "on", nil, Support{false, true}},
		{"tmux error", map[string]string{"TMUX": "x"}, "", "", errors.New("boom"), Support{false, true}},
		{"tmux outer clients decide", map[string]string{"TMUX": "x", "TERM": "xterm-kitty"}, "screen-256color", "on", nil, Support{false, true}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			getenv := func(k string) string { return tc.env[k] }
			tmux := func(args ...string) (string, error) {
				if tc.err != nil {
					return "", tc.err
				}
				if len(args) > 0 && args[0] == "list-clients" {
					return tc.clients, nil
				}
				return tc.pass, nil
			}
			if got := Detect(getenv, tmux); got != tc.want {
				t.Errorf("Detect = %+v, want %+v", got, tc.want)
			}
		})
	}
}
