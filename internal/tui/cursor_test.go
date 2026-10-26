package tui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/smooth/trees"
)

func press(t *testing.T, m Model, keys ...string) Model {
	t.Helper()
	for _, k := range keys {
		var msg tea.KeyMsg
		if k == "esc" {
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		} else {
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	return m
}

func ymd(t time.Time) string { return t.Format("2006-01-02") }

func TestCursor_Keys(t *testing.T) {
	today := time.Date(2026, 10, 26, 9, 30, 0, 0, time.Local)
	m := newTestModel(today)
	for _, tc := range []struct {
		keys   []string
		sel    string
		anchor string
	}{
		{[]string{"L"}, "2026-10-27", "2026-10-01"},
		{[]string{"H"}, "2026-10-26", "2026-10-01"},
		{[]string{"J"}, "2026-11-02", "2026-11-01"}, // a week on, into November
		{[]string{"K", "K"}, "2026-10-19", "2026-10-01"},
		{[]string{"l"}, "2026-11-19", "2026-11-01"}, // paging carries the cursor
		{[]string{"k"}, "2027-11-19", "2027-11-01"},
		{[]string{"t"}, "2026-10-26", "2026-10-01"},
	} {
		m = press(t, m, tc.keys...)
		if got := ymd(m.state.Selected); got != tc.sel {
			t.Fatalf("after %v: cursor on %s, want %s", tc.keys, got, tc.sel)
		}
		if got := ymd(m.state.Anchor); got != tc.anchor {
			t.Fatalf("after %v: showing %s, want %s", tc.keys, got, tc.anchor)
		}
	}
	m = press(t, m, "esc")
	if !m.state.Selected.IsZero() {
		t.Error("esc should put the cursor away")
	}
	m = press(t, m, "l")
	if !m.state.Selected.IsZero() || ymd(m.state.Anchor) != "2026-11-01" {
		t.Error("without the cursor, l pages the month only")
	}
}

func TestCursor_PagingKeepsTheDayInShortMonths(t *testing.T) {
	m := newTestModel(time.Date(2026, 1, 31, 9, 0, 0, 0, time.Local))
	m = press(t, m, "H", "L", "l") // out on Jan 31, then a month on
	if got := ymd(m.state.Selected); got != "2026-02-28" {
		t.Errorf("Jan 31 + a month: got %s, want 2026-02-28", got)
	}
}

func TestCursor_FirstPressOffTodaysMonthStartsOnThe1st(t *testing.T) {
	m := newTestModel(time.Date(2026, 10, 26, 9, 0, 0, 0, time.Local))
	m = press(t, m, "l", "l", "L") // December, then the cursor
	if got := ymd(m.state.Selected); got != "2026-12-02" {
		t.Errorf("got %s, want 2026-12-02 (the 1st, then a day on)", got)
	}
}

func TestCursor_BackgroundFollows(t *testing.T) {
	now := time.Date(2026, 10, 26, 21, 0, 0, 0, time.Local)
	m := runnerModel(120, 36)
	m.state.Now, m.state.Today, m.state.Anchor = now, now, time.Date(2026, 10, 1, 0, 0, 0, 0, time.Local)
	m = m.WithBackgroundTime(now.Add(-2*time.Hour)).WithBackground("trees", BackgroundOptions{Style: StyleSmooth, Events: true})
	m = press(t, m, "J", "J") // Nov 9, during Diwali
	bgNow := m.state.Now.Add(m.bgOffset)
	if ymd(bgNow) != "2026-11-09" || bgNow.Hour() != 19 {
		t.Fatalf("background sees %v, want Nov 9 at 19:00 (keeping the --bg-time shift)", bgNow)
	}
	if k, ok := m.bg.(*trees.Scene).Event(); !ok || k != events.Diwali {
		t.Errorf("trees should be celebrating Diwali, got %v %v", k, ok)
	}
	m = press(t, m, "esc")
	if m.bgOffset != -2*time.Hour {
		t.Errorf("esc: offset %v, want the --bg-time shift back", m.bgOffset)
	}
	if _, ok := m.bg.(*trees.Scene).Event(); ok {
		t.Error("esc: the background should be back on today, with no event")
	}
}
