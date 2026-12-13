package main

import (
	"errors"
	"testing"
)

func TestTmuxCellSize(t *testing.T) {
	calls := 0
	run := func(args ...string) (string, error) {
		calls++
		return "15 38\n", nil
	}
	f := tmuxCellSize(run)
	for range 3 {
		if w, h := f(); w != 15 || h != 38 {
			t.Fatalf("got %vx%v, want 15x38", w, h)
		}
	}
	if calls != 1 {
		t.Errorf("tmux ran %d times, want 1 (cached)", calls)
	}
}

func TestTmuxCellSizeUnknown(t *testing.T) {
	for _, tc := range []struct {
		out string
		err error
	}{
		{"", errors.New("no server")},
		{"0 0\n", nil},
		{"\n", nil},
		{"x y", nil},
	} {
		f := tmuxCellSize(func(...string) (string, error) { return tc.out, tc.err })
		if w, h := f(); w != 0 || h != 0 {
			t.Errorf("%q, %v: got %vx%v, want 0x0", tc.out, tc.err, w, h)
		}
	}
}
