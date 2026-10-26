package render

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/v4run/tcal/internal/events"
)

func TestSelectedLine(t *testing.T) {
	today := time.Date(2026, 10, 26, 0, 0, 0, 0, time.Local)
	bday := &events.MonthDay{Month: time.May, Day: 17}
	for _, tc := range []struct {
		sel  time.Time
		want string
	}{
		{today, "Mon 26 Oct 2026 · today · week 44"},
		{today.AddDate(0, 0, 1), "Tue 27 Oct 2026 · tomorrow · week 44"},
		{today.AddDate(0, 0, -1), "Sun 25 Oct 2026 · yesterday · week 43"},
		{time.Date(2026, 11, 8, 0, 0, 0, 0, time.Local), "Sun 8 Nov 2026 · in 13 days · week 45 · Diwali"},
		{time.Date(2026, 10, 31, 0, 0, 0, 0, time.Local), "Sat 31 Oct 2026 · in 5 days · week 44 · Halloween"},
		{time.Date(2026, 12, 31, 0, 0, 0, 0, time.Local), "Thu 31 Dec 2026 · in 66 days · week 53 · New Year"},
		{time.Date(2027, 5, 17, 0, 0, 0, 0, time.Local), "Mon 17 May 2027 · in 203 days · week 20 · Birthday"},
		{time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local), "Thu 1 Jan 2026 · 298 days ago · week 1 · New Year"},
	} {
		got := selectedLine(State{Today: today, Selected: tc.sel}, Options{Birthday: bday})
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.sel.Format("2006-01-02"), got, tc.want)
		}
	}
	if got := selectedLine(State{Today: today}, Options{}); got != "" {
		t.Errorf("no cursor: got %q, want nothing", got)
	}
}

func TestFrame_ShowsTheCursor(t *testing.T) {
	st := horizState(120, 40)
	st.Selected = time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC)
	classic := Options{WeekStart: time.Sunday, Highlight: HighlightAll, WithClock: true}
	got := Frame(st, classic)
	if !strings.Contains(ansi.Strip(got), "Sat 24 Oct 2026 · in 3 days · week 43") {
		t.Error("classic: missing the selected date's line")
	}
	if !strings.Contains(got, selectedStyle.Render("24")) {
		t.Error("classic: the 24th is not underlined")
	}

	thin := classic
	thin.Look, thin.Color = LookThin, true
	got = ansi.Strip(Frame(st, thin))
	if !strings.Contains(got, "Sat 24 Oct 2026") {
		t.Error("thin: missing the selected date's line")
	}
	if strings.Count(got, "┌") != 1 {
		t.Errorf("thin: want one bracketed cell (the cursor), got %d", strings.Count(got, "┌"))
	}
}

func TestFrame_CursorLineCountsTowardFitting(t *testing.T) {
	st := horizState(80, 25) // one thin month fits only without the line
	o := Options{WeekStart: time.Sunday, Highlight: HighlightAll, WithClock: true, Look: LookThin}
	if !shapeOf(Frame(st, o)).thinDays {
		t.Fatal("setup: thin October should fit 80x25")
	}
	st.Selected = time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC)
	got := Frame(st, o)
	if shapeOf(got).thinDays {
		t.Error("with the line the thin month no longer fits; want classic")
	}
	if n := len(strings.Split(got, "\n")); n != 25 {
		t.Errorf("frame is %d lines, want 25", n)
	}
}
