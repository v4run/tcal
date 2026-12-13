package tui

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"io"
	"math"
	"math/rand/v2"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/kitty"
	pxeventart "github.com/v4run/tcal/internal/pixel/eventart"
	pxseasons "github.com/v4run/tcal/internal/pixel/seasons"
	pxtrees "github.com/v4run/tcal/internal/pixel/trees"
	"github.com/v4run/tcal/internal/pixels"
	smoothseasons "github.com/v4run/tcal/internal/smooth/seasons"
	smoothtrees "github.com/v4run/tcal/internal/smooth/trees"
	"github.com/v4run/tcal/internal/treesim"
)

// recorder is a GraphicsWriter that keeps a copy of every frame.
type recorder struct{ frames [][]byte }

func (r *recorder) WriteGraphics(p []byte) error {
	r.frames = append(r.frames, bytes.Clone(p))
	return nil
}

func (r *recorder) last() string {
	if len(r.frames) == 0 {
		return ""
	}
	return string(r.frames[len(r.frames)-1])
}

func cell8x16() (w, h float64) { return 8, 16 }

const deleteCmd = "a=d,d=I,i=42"

// pixelModel is a w×h model showing the pixel seasons background on now,
// writing its frames to the returned recorder.
func pixelModel(w, h int, now time.Time, bo BackgroundOptions, o PixelOptions) (Model, *recorder) {
	return pixelModelOf("seasons", w, h, now, bo, o)
}

// pixelModelOf is pixelModel for the named background.
func pixelModelOf(name string, w, h int, now time.Time, bo BackgroundOptions, o PixelOptions) (Model, *recorder) {
	m := runnerModel(w, h)
	m.state.Now, m.state.Today = now, now
	m.state.Anchor = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	bo.Style = StylePixel
	m = m.WithBackground(name, bo)
	if o.CellSize == nil {
		o.CellSize = cell8x16
	}
	rec := &recorder{}
	return m.WithPixel(rec, o), rec
}

func localDay(m time.Month, d int) time.Time { return time.Date(2026, m, d, 12, 0, 0, 0, time.Local) }

// image is a decoded frame: straight RGBA pixels, w×h.
type image struct {
	w, h int
	pix  []byte
}

func (im image) alpha(x, y int) byte { return im.pix[(y*im.w+x)*4+3] }

var sizeRE = regexp.MustCompile(`s=(\d+),v=(\d+)`)

// decodeFrame parses a recorded transmit frame back into its pixels: the APC
// chunks' payloads concatenated, base64-decoded and inflated. A tmux frame
// is unwrapped from its passthrough first.
func decodeFrame(t *testing.T, f string) image {
	t.Helper()
	if rest, ok := strings.CutPrefix(f, "\x1bPtmux;"); ok {
		f = strings.ReplaceAll(strings.TrimSuffix(rest, "\x1b\\"), "\x1b\x1b", "\x1b")
	}
	var im image
	var b64 strings.Builder
	for {
		i := strings.Index(f, "\x1b_G")
		if i < 0 {
			break
		}
		f = f[i+3:]
		j := strings.Index(f, "\x1b\\")
		body := f[:j]
		f = f[j+2:]
		k := strings.IndexByte(body, ';')
		if m := sizeRE.FindStringSubmatch(body[:k]); m != nil {
			im.w, _ = strconv.Atoi(m[1])
			im.h, _ = strconv.Atoi(m[2])
		}
		b64.WriteString(body[k+1:])
	}
	z, err := base64.StdEncoding.DecodeString(b64.String())
	if err != nil {
		t.Fatalf("base64: %v", err)
	}
	r, err := zlib.NewReader(bytes.NewReader(z))
	if err != nil {
		t.Fatalf("zlib: %v", err)
	}
	im.pix, err = io.ReadAll(r)
	if err != nil {
		t.Fatalf("inflate: %v", err)
	}
	if len(im.pix) != im.w*im.h*4 {
		t.Fatalf("got %d bytes for %d×%d", len(im.pix), im.w, im.h)
	}
	return im
}

// cellAlpha returns the highest alpha among the pixels of cell (cx, cy) in
// an image of cols×rows cells.
func cellAlpha(im image, cols, rows, cx, cy int) byte {
	cw, ch := float64(im.w)/float64(cols), float64(im.h)/float64(rows)
	var top byte
	for y := int(float64(cy) * ch); y < int(float64(cy+1)*ch); y++ {
		for x := int(float64(cx) * cw); x < int(float64(cx+1)*cw); x++ {
			top = max(top, im.alpha(x, y))
		}
	}
	return top
}

func tickN(m Model, n int) Model {
	m, _ = stepModel(m, m.state.Now, n)
	return m
}

func TestStyles_IncludesPixel(t *testing.T) {
	if got, want := Styles(), []string{StyleClassic, StyleSmooth, StylePixel}; !reflect.DeepEqual(got, want) {
		t.Errorf("Styles() = %v, want %v", got, want)
	}
}

func TestNewScene_PixelSeasonsIsPixelScene(t *testing.T) {
	sc := newScene("seasons", 80, 24, BackgroundOptions{Style: StylePixel}, localDay(time.April, 1))
	if _, ok := sc.(pixels.Scene); !ok {
		t.Fatalf("got %T, want a pixels.Scene", sc)
	}
}

func TestNewScene_PixelFallsBackToSmooth(t *testing.T) {
	now := localDay(time.April, 1)
	for name, style := range map[string]string{"rain": StyleSmooth, "life": StyleClassic} {
		got := newScene(name, 80, 24, BackgroundOptions{Style: StylePixel}, now)
		want := newScene(name, 80, 24, BackgroundOptions{Style: style}, now)
		if reflect.TypeOf(got) != reflect.TypeOf(want) {
			t.Errorf("%s: pixel gave %T, want %T as in %s", name, got, want, style)
		}
	}
}

func TestWithPixel_NoOpForGlyphScene(t *testing.T) {
	m := runnerModel(80, 24).WithBackground("rain", BackgroundOptions{Style: StylePixel})
	if m = m.WithPixel(&recorder{}, PixelOptions{PPC: 4}); m.px != nil {
		t.Error("WithPixel enabled pixels for a glyph scene")
	}
}

func TestPixel_SendsOneFramePerStep(t *testing.T) {
	m, rec := pixelModel(80, 24, localDay(time.November, 20), BackgroundOptions{}, PixelOptions{PPC: 4})
	tickN(m, 3)
	if len(rec.frames) != 3 {
		t.Fatalf("got %d frames, want 3", len(rec.frames))
	}
	for i, f := range rec.frames {
		if !bytes.HasPrefix(f, []byte("\x1b[?2026h\x1b7\x1b[H\x1b_Ga=T")) {
			t.Errorf("frame %d starts %q", i, f[:min(len(f), 40)])
		}
	}
}

func TestPixel_TmuxFramesArePassthrough(t *testing.T) {
	const w, h = 80, 24
	m, rec := pixelModel(w, h, localDay(time.November, 20), BackgroundOptions{}, PixelOptions{PPC: 4, Tmux: true})
	m = tickN(m, 3)
	if len(rec.frames) != 3 {
		t.Fatalf("got %d frames, want 3", len(rec.frames))
	}
	for i, f := range rec.frames {
		if !bytes.HasPrefix(f, []byte("\x1bPtmux;")) {
			t.Errorf("frame %d starts %q", i, f[:min(len(f), 40)])
		}
	}
	b := calendarBox(strings.Split(m.calendarFrame(), "\n"), w)
	lines := strings.Split(m.View(), "\n")
	if len(lines) != h {
		t.Fatalf("got %d lines, want %d", len(lines), h)
	}
	for y, ln := range lines {
		if got := lipgloss.Width(ln); got != w {
			t.Errorf("line %d is %d wide, want %d", y, got, w)
		}
		if (y < b.Y0 || y > b.Y1) && !strings.Contains(ln, "\U0010EEEE") {
			t.Errorf("line %d is outside the box but has no placeholders: %q", y, ln)
		}
	}
}

func TestPixel_TmuxViewKeepsCalendar(t *testing.T) {
	const w, h = 80, 24
	m, _ := pixelModel(w, h, localDay(time.November, 20), BackgroundOptions{}, PixelOptions{PPC: 4, Tmux: true})
	m = tickN(m, 2)
	frame := strings.Split(m.calendarFrame(), "\n")
	b := calendarBox(frame, w)
	view := strings.Split(m.View(), "\n")
	for y := max(b.Y0, 0); y <= min(b.Y1, h-1); y++ {
		want := ansi.Strip(ansi.Cut(frame[y], b.X0, b.X1))
		if got := ansi.Strip(ansi.Cut(view[y], b.X0, b.X1)); got != want {
			t.Errorf("row %d interior = %q, want %q", y, got, want)
		}
		if !strings.Contains(view[y], frame[y][b.X0:len(frame[y])-(w-b.X1)]) {
			t.Errorf("row %d: the calendar's bytes were changed", y)
		}
	}
}

func TestPixel_MaskClearsBox(t *testing.T) {
	const w, h = 80, 24
	m, rec := pixelModel(w, h, localDay(time.January, 20), BackgroundOptions{}, PixelOptions{PPC: 4})
	m = tickN(m, 3)
	im := decodeFrame(t, rec.last())
	b := calendarBox(strings.Split(m.calendarFrame(), "\n"), w)
	outside := 0
	for cy := range h {
		for cx := range w {
			a := cellAlpha(im, w, h, cx, cy)
			in := cy >= b.Y0 && cy <= b.Y1 && cx >= b.X0 && cx < b.X1
			if in && a != 0 {
				t.Fatalf("box cell (%d,%d) has alpha %d", cx, cy, a)
			}
			if !in && a > 0 {
				outside++
			}
		}
	}
	if outside == 0 {
		t.Fatal("nothing lit outside the box; the test proves nothing")
	}
}

func TestPixel_BehindOnlyBlankCells(t *testing.T) {
	const w, h = 80, 24
	m, rec := pixelModel(w, h, localDay(time.January, 20), BackgroundOptions{}, PixelOptions{PPC: 4})
	m = m.WithBackgroundBehind(50)
	m = tickN(m, 3)
	im := decodeFrame(t, rec.last())
	frame := strings.Split(m.calendarFrame(), "\n")
	b := calendarBox(frame, w)
	plain := runeGrid(m.calendarFrame())
	limit := byte(math.Round(255 * pixels.MaxAlpha * 0.5))
	digits, litBlank := 0, 0
	for cy := max(b.Y0, 0); cy <= min(b.Y1, h-1); cy++ {
		for cx := b.X0; cx < b.X1; cx++ {
			a := cellAlpha(im, w, h, cx, cy)
			if unicode.IsDigit(plain[cy][cx]) {
				digits++
				if a != 0 {
					t.Errorf("digit cell (%d,%d) has alpha %d", cx, cy, a)
				}
				continue
			}
			if a > limit {
				t.Errorf("box cell (%d,%d) has alpha %d, want ≤ %d", cx, cy, a, limit)
			}
			if a > 0 {
				litBlank++
			}
		}
	}
	if digits == 0 || litBlank == 0 {
		t.Fatalf("digits %d, lit blank cells %d; the test proves nothing", digits, litBlank)
	}
}

func TestPixel_ZeroSizeSendsNothing(t *testing.T) {
	m, rec := pixelModel(80, 24, localDay(time.January, 20), BackgroundOptions{}, PixelOptions{PPC: 4})
	m.state.Width, m.state.Height = 0, 0
	tickN(m, 2)
	if len(rec.frames) != 0 {
		t.Errorf("got %d frames at 0×0", len(rec.frames))
	}
}

// handoff2026 makes Diwali's pixel art unavailable, so pixel seasons hands
// off to smooth there, and returns a moment inside Diwali 2026 and its kind.
func handoff2026(t *testing.T) (time.Time, events.Kind) {
	t.Helper()
	old := pxeventart.New
	t.Cleanup(pxseasons.SetArtForTest(func(k events.Kind, r *rand.Rand) pxeventart.Art {
		if k == events.Diwali {
			return nil
		}
		return old(k, r)
	}))
	for _, o := range events.Occurrences(2026, nil) {
		if o.Kind != events.Diwali {
			continue
		}
		now := o.Start.Add(12 * time.Hour)
		if a, ok := events.Active(now, nil); ok && a.Kind == o.Kind {
			return now, o.Kind
		}
	}
	t.Fatal("no Diwali in 2026")
	return time.Time{}, 0
}

func isBraille(r rune) bool { return r > 0x2800 && r <= 0x28FF }

func TestPixel_HandoffDeletesThenResumes(t *testing.T) {
	const w, h = 80, 24
	now := localDay(time.December, 13)
	m, rec := pixelModel(w, h, now, BackgroundOptions{Events: true}, PixelOptions{PPC: 4})
	m = tickN(m, 1)
	if !strings.Contains(rec.last(), "a=T") {
		t.Fatalf("Christmas: last frame %q, want a transmit", rec.last()[:min(len(rec.last()), 40)])
	}

	day, k := handoff2026(t)
	m = m.selectDate(day)
	m = tickN(m, 30)
	if !strings.Contains(rec.last(), deleteCmd) {
		t.Fatalf("%v: last frame %q, want a delete", k, rec.last())
	}
	if !strings.ContainsFunc(ansi.Strip(m.View()), isBraille) {
		t.Errorf("%v: view has no braille; the smooth scene is not drawing", k)
	}

	n := len(rec.frames)
	m = m.selectDate(now)
	tickN(m, 1)
	if len(rec.frames) != n+1 || !strings.Contains(rec.last(), "a=T") {
		t.Errorf("back on Dec 13: %d new frames, last %q; want one transmit", len(rec.frames)-n, rec.last()[:min(len(rec.last()), 40)])
	}
}

func TestPixel_TooLargeFallsBackToSmooth(t *testing.T) {
	// A really oversized frame needs a ~9600×6400 image, which costs
	// seconds and a gigabyte; reject every transmit instead.
	t.Cleanup(func() { frameFn = kitty.Frame })
	frameFn = func(cmds []byte, tmux bool) ([]byte, error) {
		if bytes.Contains(cmds, []byte("a=T")) {
			return nil, kitty.ErrTooLarge
		}
		return kitty.Frame(cmds, tmux)
	}
	m, rec := pixelModel(80, 24, localDay(time.January, 20), BackgroundOptions{}, PixelOptions{PPC: 8, Tmux: true})
	want := m.bg.(pixels.Fallbacker).Smooth()
	for range 30 {
		m = tickN(m, 1)
		if m.px == nil {
			break
		}
	}
	if m.bg != want {
		t.Errorf("fallback bg %p is not the scene Smooth() returned (%p)", m.bg, want)
	}
	if _, ok := m.bg.(*smoothseasons.Scene); !ok {
		t.Fatalf("after 30 oversized frames bg is %T, want smooth seasons", m.bg)
	}
	if !strings.Contains(rec.last(), deleteCmd) {
		t.Fatalf("last frame %q, want a delete", rec.last())
	}
	n := len(rec.frames)
	m = tickN(m, 3)
	if len(rec.frames) != n {
		t.Errorf("%d frames sent after falling back", len(rec.frames)-n)
	}
	if !strings.ContainsFunc(ansi.Strip(m.View()), isBraille) {
		t.Error("the smooth fallback draws nothing")
	}
}

func TestPixel_QuitDeletesImage(t *testing.T) {
	for _, k := range []tea.KeyMsg{key('q'), {Type: tea.KeyCtrlC}} {
		m, rec := pixelModel(80, 24, localDay(time.January, 20), BackgroundOptions{}, PixelOptions{PPC: 4})
		m = tickN(m, 1)
		if len(rec.frames) != 1 {
			t.Fatalf("%s: got %d frames, want 1", k, len(rec.frames))
		}
		next, cmd := m.Update(k)
		if cmd == nil {
			t.Fatalf("%s: no quit command", k)
		}
		if !strings.Contains(rec.last(), deleteCmd) {
			t.Errorf("%s: last frame %q, want a delete", k, rec.last()[:min(len(rec.last()), 40)])
		}
		// The quit command runs asynchronously: a tick can arrive before
		// the program stops, and must not put the image back.
		n := len(rec.frames)
		tickN(next.(Model), 2)
		if len(rec.frames) != n {
			t.Errorf("%s: %d frames sent after quitting", k, len(rec.frames)-n)
		}
	}
}

func TestPixel_FrameCost(t *testing.T) {
	if testing.Short() {
		t.Skip("timing test")
	}
	if raceEnabled {
		t.Skip("timing budget does not hold under the race detector")
	}
	const frames = 30
	m, rec := pixelModel(200, 60, localDay(time.January, 20), BackgroundOptions{}, PixelOptions{PPC: 8})
	m = tickN(m, 1) // size the canvas and mask
	start := time.Now()
	tickN(m, frames)
	avg := time.Since(start) / frames
	t.Logf("%v per frame, %d bytes in the last", avg, len(rec.last()))
	if avg > 25*time.Millisecond {
		t.Errorf("%v per frame, want < 25ms", avg)
	}
}

func TestNewScene_PixelTreesIsPixelScene(t *testing.T) {
	sc := newScene("trees", 80, 24, BackgroundOptions{Style: StylePixel, Events: true}, localDay(time.April, 1))
	if _, ok := sc.(pixels.Scene); !ok {
		t.Fatalf("got %T, want a pixels.Scene", sc)
	}
	if _, ok := sc.(pixels.Fallbacker); !ok {
		t.Fatalf("got %T, want a pixels.Fallbacker", sc)
	}
}

func TestPixel_TreesTooLargeContinuesSim(t *testing.T) {
	t.Cleanup(func() { frameFn = kitty.Frame })
	frameFn = func(cmds []byte, tmux bool) ([]byte, error) {
		if bytes.Contains(cmds, []byte("a=T")) {
			return nil, kitty.ErrTooLarge
		}
		return kitty.Frame(cmds, tmux)
	}
	m, _ := pixelModelOf("trees", 200, 60, localDay(time.July, 10), BackgroundOptions{Events: true}, PixelOptions{PPC: 8, Tmux: true})
	ps, ok := m.bg.(*pxtrees.Scene)
	if !ok {
		t.Fatalf("bg is %T, want pixel trees", m.bg)
	}
	sim := ps.Sim()
	m = tickN(m, 1) // fits the trees to the calendar's box
	var seeds []int
	for _, tr := range sim.Trees() {
		seeds = append(seeds, tr.Seed)
	}
	for range 30 {
		m = tickN(m, 1)
		if m.px == nil {
			break
		}
	}
	sm, ok := m.bg.(*smoothtrees.Scene)
	if !ok {
		t.Fatalf("after 30 oversized frames bg is %T, want smooth trees", m.bg)
	}
	if sm.Sim() != sim {
		t.Error("the smooth trees do not continue the pixel scene's simulation")
	}
	got := sm.Sim().Trees()
	if len(got) != len(seeds) || len(got) == 0 {
		t.Fatalf("%d trees after the fallback, want %d", len(got), len(seeds))
	}
	for i, tr := range got {
		if tr.Seed != seeds[i] {
			t.Errorf("tree %d: seed %d, was %d", i, tr.Seed, seeds[i])
		}
	}
}

func TestPixel_TreesFrameCost(t *testing.T) {
	if testing.Short() {
		t.Skip("timing test")
	}
	if raceEnabled {
		t.Skip("timing budget does not hold under the race detector")
	}
	const frames = 30
	m, rec := pixelModelOf("trees", 200, 60, localDay(time.December, 13), BackgroundOptions{Events: true}, PixelOptions{PPC: 8})
	m = tickN(m, 1) // size the canvas and mask
	start := time.Now()
	tickN(m, frames)
	avg := time.Since(start) / frames
	t.Logf("%v per frame, %d bytes in the last", avg, len(rec.last()))
	if avg > 25*time.Millisecond {
		t.Errorf("%v per frame, want < 25ms", avg)
	}
}

// holidayKinds returns the holidays background bg celebrates in pixels.
func holidayKinds(bg string) []events.Kind {
	if bg == "seasons" {
		return pxeventart.Kinds()
	}
	var ks []events.Kind
	for k := events.NewYear; k <= events.Birthday; k++ {
		if treesim.Celebrates(k) {
			ks = append(ks, k)
		}
	}
	return ks
}

// holidayBirthday is the birthday the holiday tests celebrate.
var holidayBirthday = events.MonthDay{Month: time.June, Day: 1}

// holidayTime returns a time inside k's 2026 occurrence.
func holidayTime(t *testing.T, k events.Kind) time.Time {
	t.Helper()
	for _, o := range events.Occurrences(2026, &holidayBirthday) {
		if o.Kind == k {
			return o.Start.Add(6 * time.Hour)
		}
	}
	t.Fatalf("no %v in 2026", k)
	return time.Time{}
}

func TestPixel_HolidayFrameCost(t *testing.T) {
	if testing.Short() {
		t.Skip("timing test")
	}
	if raceEnabled {
		t.Skip("timing budget does not hold under the race detector")
	}
	const frames = 30
	for _, bg := range []string{"seasons", "trees"} {
		for _, k := range holidayKinds(bg) {
			t.Run(bg+"/"+k.String(), func(t *testing.T) {
				bo := BackgroundOptions{Events: true, Birthday: &holidayBirthday}
				m, rec := pixelModelOf(bg, 200, 60, holidayTime(t, k), bo, PixelOptions{PPC: 8})
				m = tickN(m, 1) // size the canvas and mask
				start := time.Now()
				tickN(m, frames)
				avg := time.Since(start) / frames
				t.Logf("%s %s: %v per frame, %d bytes in the last", bg, k, avg, len(rec.last()))
				if avg > 25*time.Millisecond {
					t.Errorf("%v per frame, want < 25ms", avg)
				}
			})
		}
	}
}
