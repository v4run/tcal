package main

import (
	"os"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/sys/unix"
)

// cellSize returns a function reporting the size of one terminal cell in
// pixels, or (0, 0) when the terminal does not say. It asks afresh on every
// call so a resize or font change is picked up. When the terminal reports no
// pixel size (a tmux popup does not), it asks fallback, if given.
func cellSize(f *os.File, fallback func() (float64, float64)) func() (float64, float64) {
	return func() (float64, float64) {
		ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
		if err != nil || ws.Col == 0 || ws.Row == 0 || ws.Xpixel == 0 || ws.Ypixel == 0 {
			if fallback != nil {
				return fallback()
			}
			return 0, 0
		}
		return float64(ws.Xpixel) / float64(ws.Col), float64(ws.Ypixel) / float64(ws.Row)
	}
}

// tmuxCellSize returns a function reporting the tmux client's cell size in
// pixels, or (0, 0) when tmux does not know it. tmux is asked once, on the
// first call, since this runs on every frame.
func tmuxCellSize(run func(args ...string) (string, error)) func() (float64, float64) {
	var once sync.Once
	var w, h float64
	return func() (float64, float64) {
		once.Do(func() {
			out, err := run("display", "-p", "#{client_cell_width} #{client_cell_height}")
			if err != nil {
				return
			}
			f := strings.Fields(out)
			if len(f) != 2 {
				return
			}
			cw, err1 := strconv.ParseFloat(f[0], 64)
			ch, err2 := strconv.ParseFloat(f[1], 64)
			if err1 == nil && err2 == nil && cw > 0 && ch > 0 {
				w, h = cw, ch
			}
		})
		return w, h
	}
}
