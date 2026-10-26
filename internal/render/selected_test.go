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
		{today, "Mon 26 Oct · today"},
		{today.AddDate(0, 0, 1), "Tue 27 Oct · tomorrow"},
		{today.AddDate(0, 0, -1), "Sun 25 Oct · yesterday"},
		{time.Date(2026, 11, 8, 0, 0, 0, 0, time.Local), "Sun 8 Nov · in 13 days · Diwali"},
		{time.Date(2026, 10, 31, 0, 0, 0, 0, time.Local), "Sat 31 Oct · in 5 days · Halloween"},
		{time.Date(2026, 12, 31, 0, 0, 0, 0, time.Local), "Thu 31 Dec · in 66 days · New Year"},
		{time.Date(2027, 5, 17, 0, 0, 0, 0, time.Local), "Mon 17 May 2027 · in 203 days · Birthday"},
		{time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local), "Thu 1 Jan · 298 days ago · New Year"},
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
	if !strings.Contains(ansi.Strip(got), "Sat 24 Oct · in 3 days") {
		t.Error("classic: missing the selected date's line")
	}
	if !strings.Contains(got, selectedStyle(Options{}).Render("24")) {
		t.Error("classic without colour: the 24th is not underlined")
	}
	classic.Color = true
	if got := Frame(st, classic); !strings.Contains(got, selectedStyle(Options{Color: true}).Render("24")) {
		t.Error("classic: the 24th is not in the cursor colour")
	}

	thin := classic
	thin.Look, thin.Color = LookThin, true
	got = Frame(st, thin)
	if !strings.Contains(ansi.Strip(got), "Sat 24 Oct") {
		t.Error("thin: missing the selected date's line")
	}
	if strings.Contains(got, "┌") {
		t.Error("thin with colour: the cursor should have no brackets")
	}
	if !strings.Contains(got, selectedStyle(Options{Color: true}).Render(" ╺┓ ╻╻ ")) {
		t.Error("thin: the 24th is not in the cursor colour")
	}
	thin.Color = false
	if got := ansi.Strip(Frame(st, thin)); strings.Count(got, "┌") != 2 {
		t.Errorf("thin without colour: want brackets on today and the cursor, got %d", strings.Count(got, "┌"))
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

func TestFrame_CustomColors(t *testing.T) {
	st := horizState(120, 40)
	st.Selected = time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC)
	o := Options{WeekStart: time.Sunday, Highlight: HighlightAll, WithClock: true, Color: true, Look: LookThin,
		TodayColors: Colors{Bg: "#112233", Fg: "#445566"}, CursorColors: Colors{Bg: "#778899"}}
	got := Frame(st, o)
	for _, want := range []string{"48;2;17;34;51", "38;2;68;85;102", "48;2;119;136;153", "38;2;240;240;240"} {
		if !strings.Contains(got, want) {
			t.Errorf("thin: missing %q (today #112233 on #445566, cursor #778899 keeping its default digits)", want)
		}
	}
	o.Look = LookClassic
	if got := Frame(st, o); !strings.Contains(got, "48;2;17;34;51") || !strings.Contains(got, "48;2;119;136;153") {
		t.Error("classic: custom today or cursor colour missing")
	}
}
