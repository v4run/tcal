package render

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/v4run/tcal/internal/events"
)

// The cursor's block by default: a neutral slate behind near-white digits,
// apart from today's accent.
const (
	cursorBg = "#4a4a52"
	cursorFg = "#f0f0f0"
)

// selectedStyle marks the cursor's day: a solid block behind bold digits,
// in opts.CursorColors or the defaults; underlined when there is no colour.
func selectedStyle(opts Options) lipgloss.Style {
	if !opts.Color {
		return lipgloss.NewStyle().Underline(true).Bold(true)
	}
	bg, fg := or(opts.CursorColors.Bg, cursorBg), or(opts.CursorColors.Fg, cursorFg)
	return lipgloss.NewStyle().Background(lipgloss.Color(bg)).Foreground(lipgloss.Color(fg)).Bold(true)
}

// isSelected reports whether d is the date under the cursor.
func isSelected(d time.Time, opts Options) bool {
	return !opts.selected.IsZero() && sameYMD(d, opts.selected)
}

// selectedLine describes the date under the cursor relative to today, e.g.
// "Sun 8 Nov · in 13 days · Diwali", with the year only when it is not
// today's; "" without a cursor.
func selectedLine(state State, opts Options) string {
	sel := state.Selected
	if sel.IsZero() {
		return ""
	}
	layout := "Mon 2 Jan"
	if state.Today.IsZero() || sel.Year() != state.Today.Year() {
		layout += " 2006"
	}
	parts := []string{sel.Format(layout)}
	if !state.Today.IsZero() {
		parts = append(parts, relDays(dayDiff(state.Today, sel)))
	}
	// An event shows if it is on at any time that day.
	for _, h := range []int{0, 12, 23} {
		at := time.Date(sel.Year(), sel.Month(), sel.Day(), h, 0, 0, 0, sel.Location())
		if occ, ok := events.Active(at, opts.Birthday); ok {
			parts = append(parts, eventName(occ.Kind))
			break
		}
	}
	return strings.Join(parts, " · ")
}

// dayDiff is the number of calendar days from a to b.
func dayDiff(a, b time.Time) int {
	da := time.Date(a.Year(), a.Month(), a.Day(), 12, 0, 0, 0, time.UTC)
	db := time.Date(b.Year(), b.Month(), b.Day(), 12, 0, 0, 0, time.UTC)
	return int(db.Sub(da).Hours() / 24)
}

func relDays(n int) string {
	switch {
	case n == 0:
		return "today"
	case n == 1:
		return "tomorrow"
	case n == -1:
		return "yesterday"
	case n > 0:
		return fmt.Sprintf("in %d days", n)
	default:
		return fmt.Sprintf("%d days ago", -n)
	}
}

// eventName is the event's name for people: "new-year" becomes "New Year".
func eventName(k events.Kind) string {
	words := strings.Split(k.String(), "-")
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

// withFoot adds the selected date's line under block, centred on it.
func withFoot(block, foot string) string {
	if foot == "" {
		return block
	}
	pad := max(0, (lipgloss.Width(block)-lipgloss.Width(foot))/2)
	return block + "\n\n" + strings.Repeat(" ", pad) + foot
}
