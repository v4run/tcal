package kitty

import (
	"os/exec"
	"strings"
)

// Support describes whether kitty graphics can be shown and whether the
// output must be wrapped for tmux passthrough.
type Support struct{ OK, Tmux bool }

func isKittyTerm(s string) bool { return s == "xterm-kitty" || s == "xterm-ghostty" }

// Detect reports whether kitty graphics can be shown. tmux runs a tmux
// subcommand and returns its stdout; it is only called when TMUX is set.
// Inside tmux the attached outer clients decide, not the environment.
func Detect(getenv func(string) string, tmux func(args ...string) (string, error)) Support {
	if getenv("TMUX") == "" {
		ok := isKittyTerm(getenv("TERM")) || getenv("TERM_PROGRAM") == "ghostty" || getenv("KITTY_WINDOW_ID") != ""
		return Support{OK: ok}
	}
	s := Support{Tmux: true}
	out, err := tmux("list-clients", "-F", "#{client_termname}")
	if err != nil {
		return s
	}
	clients := strings.Fields(out)
	if len(clients) == 0 {
		return s
	}
	for _, c := range clients {
		if !isKittyTerm(c) {
			return s
		}
	}
	pass, err := tmux("show", "-gv", "allow-passthrough")
	if err != nil {
		return s
	}
	switch strings.TrimSpace(pass) {
	case "on", "all":
		s.OK = true
	}
	return s
}

// RunTmux runs a tmux subcommand and returns its stdout.
func RunTmux(args ...string) (string, error) {
	out, err := exec.Command("tmux", args...).Output()
	return string(out), err
}
