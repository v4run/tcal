package render

import "github.com/charmbracelet/lipgloss"

// HighlightMask is a bitmask of decorations applied to today's date.
type HighlightMask uint8

const (
	HighlightNone    HighlightMask = 0
	HighlightReverse HighlightMask = 1 << 0
	HighlightBracket HighlightMask = 1 << 1
	HighlightColor   HighlightMask = 1 << 2
	HighlightAll                   = HighlightReverse | HighlightColor
)

// accentColor is used when HighlightColor is set. ANSI 3 maps to the
// terminal's themed yellow — gruvbox-yellow, solarized-yellow, etc. — so the
// highlight inherits whatever palette the user has configured. Lipgloss emits
// no escape sequences when NO_COLOR is set or the writer is not a terminal.
var accentColor = lipgloss.Color("3")

// highlightToday is Highlight in opts.TodayColors when they are set: the
// accent is the background (or, colour alone, the text colour) and the
// digits take the second colour.
func highlightToday(text string, opts Options) string {
	c := opts.TodayColors
	if c.Bg == "" {
		return Highlight(text, opts.Highlight)
	}
	mask := opts.Highlight
	if mask&HighlightBracket != 0 {
		text = "[" + text + "]"
	}
	st := lipgloss.NewStyle()
	switch {
	case mask&HighlightReverse != 0 && mask&HighlightColor != 0:
		st = st.Background(lipgloss.Color(c.Bg)).Foreground(lipgloss.Color(or(c.Fg, "0"))).Bold(true)
	case mask&HighlightColor != 0:
		st = st.Foreground(lipgloss.Color(c.Bg))
	case mask&HighlightReverse != 0:
		st = st.Reverse(true).Bold(true)
	default:
		return text
	}
	return st.Render(text)
}

// or returns s, or def when s is empty.
func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// Highlight wraps text (a day number string with no surrounding spaces) with
// the selected decorations and returns the resulting renderable string.
func Highlight(text string, mask HighlightMask) string {
	out := text
	if mask&HighlightBracket != 0 {
		out = "[" + out + "]"
	}
	style := lipgloss.NewStyle()
	if mask&HighlightReverse != 0 {
		style = style.Reverse(true).Bold(true)
	}
	if mask&HighlightColor != 0 {
		style = style.Foreground(accentColor)
	}
	if mask&(HighlightReverse|HighlightColor) != 0 {
		out = style.Render(out)
	}
	return out
}
