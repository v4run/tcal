package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// cellSize returns a function reporting the size of one terminal cell in
// pixels, or (0, 0) when the terminal does not say. It asks afresh on every
// call so a resize or font change is picked up.
func cellSize(f *os.File) func() (float64, float64) {
	return func() (float64, float64) {
		ws, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
		if err != nil || ws.Col == 0 || ws.Row == 0 || ws.Xpixel == 0 || ws.Ypixel == 0 {
			return 0, 0
		}
		return float64(ws.Xpixel) / float64(ws.Col), float64(ws.Ypixel) / float64(ws.Row)
	}
}
