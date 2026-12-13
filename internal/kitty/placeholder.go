package kitty

import (
	"strconv"
	"strings"
)

const placeholder = '\U0010EEEE'

// Placeholders writes n placeholder cells for image row, starting at image
// column col. Cells whose row or column has no diacritic become spaces.
func Placeholders(sb *strings.Builder, row, col, n int) {
	sb.WriteString("\x1b[38;5;" + strconv.Itoa(ImageID) + "m")
	for i := 0; i < n; i++ {
		c := col + i
		switch {
		case row >= len(diacritics) || c >= len(diacritics):
			sb.WriteByte(' ')
		case i == 0:
			sb.WriteRune(placeholder)
			sb.WriteRune(diacritics[row])
			sb.WriteRune(diacritics[c])
		default:
			sb.WriteRune(placeholder)
		}
	}
	sb.WriteString("\x1b[39m")
}
