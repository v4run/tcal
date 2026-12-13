package kitty

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

const (
	sgrOn  = "\x1b[38;5;42m"
	sgrOff = "\x1b[39m"
)

func TestPlaceholders_Run(t *testing.T) {
	var sb strings.Builder
	Placeholders(&sb, 2, 3, 4)
	want := sgrOn + "\U0010EEEE" + string(diacritics[2]) + string(diacritics[3]) + "\U0010EEEE\U0010EEEE\U0010EEEE" + sgrOff
	if sb.String() != want {
		t.Fatalf("got %q", sb.String())
	}
	if w := lipgloss.Width(sb.String()); w != 4 {
		t.Fatalf("width %d", w)
	}
}

func TestPlaceholders_BeyondTableAreBlank(t *testing.T) {
	var sb strings.Builder
	Placeholders(&sb, 297, 0, 4)
	if sb.String() != sgrOn+"    "+sgrOff {
		t.Fatalf("got %q", sb.String())
	}
	sb.Reset()
	Placeholders(&sb, 0, 295, 4)
	want := sgrOn + "\U0010EEEE" + string(diacritics[0]) + string(diacritics[295]) + "\U0010EEEE  " + sgrOff
	if sb.String() != want {
		t.Fatalf("got %q", sb.String())
	}
}

func TestDiacritics_Table(t *testing.T) {
	if len(diacritics) != 297 || diacritics[0] != 0x0305 || diacritics[1] != 0x030D {
		t.Fatalf("len=%d", len(diacritics))
	}
}
