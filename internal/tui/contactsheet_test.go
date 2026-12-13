package tui

import (
	"bytes"
	stdimage "image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/v4run/tcal/internal/events"
	pxseasons "github.com/v4run/tcal/internal/pixel/seasons"
	pxtrees "github.com/v4run/tcal/internal/pixel/trees"
	"github.com/v4run/tcal/internal/pixels"
	"github.com/v4run/tcal/internal/scene"
)

// sheetScene is the part of a pixel background the contact sheet drives.
type sheetScene interface {
	Step(dt time.Duration)
	Resize(w, h int)
	Paint(c *pixels.Canvas, b scene.Box)
}

// sheetPNG renders bg at w×h cells with calendar box b on now, after 3 s of
// frames, composited over #1e1e2e with the box outlined. With events off the
// day is shown without its holiday.
func sheetPNG(bg string, w, h int, b scene.Box, now time.Time, withEvents bool, steps int) []byte {
	rng := rand.New(rand.NewPCG(7, 11))
	var s sheetScene
	switch bg {
	case "seasons":
		sc := pxseasons.New(w, h, rng)
		if withEvents {
			sc.EnableEvents(&holidayBirthday)
		}
		s = sc
	case "trees":
		sc := pxtrees.New(w, h, rng)
		if withEvents {
			sc.EnableEvents(&holidayBirthday)
		}
		s = sc
	default:
		bo := BackgroundOptions{Events: withEvents, Birthday: &holidayBirthday}
		sc, ok := pixelBackgrounds[bg](w, h, rng, bo).(sheetScene)
		if !ok {
			panic(bg + " is not a sheetScene")
		}
		s = sc
	}
	if cs, ok := s.(scene.Clocked); ok {
		cs.SetTime(now, now)
	}
	var c pixels.Canvas
	c.Reset(w, h, 8, 16)
	for range steps {
		s.Step(33 * time.Millisecond)
	}
	s.Paint(&c, b)
	pix := c.Export(nil, pixels.Mask{})
	pw, ph := c.Size()

	img := stdimage.NewRGBA(stdimage.Rect(0, 0, pw, ph))
	bgc := [3]float64{0x1e, 0x1e, 0x2e}
	for i := 0; i < pw*ph; i++ {
		a := float64(pix[i*4+3]) / 255
		var o [3]uint8
		for k := range 3 {
			o[k] = uint8(float64(pix[i*4+k])*a + bgc[k]*(1-a) + 0.5)
		}
		img.SetRGBA(i%pw, i/pw, color.RGBA{o[0], o[1], o[2], 255})
	}
	edge := color.RGBA{0x88, 0x88, 0x99, 255}
	x0, x1, y0, y1 := b.X0*8, b.X1*8-1, b.Y0*16, (b.Y1+1)*16-1
	for x := x0; x <= x1; x++ {
		img.SetRGBA(x, y0, edge)
		img.SetRGBA(x, y1, edge)
	}
	for y := y0; y <= y1; y++ {
		img.SetRGBA(x0, y, edge)
		img.SetRGBA(x1, y, edge)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// TestContactSheet writes one PNG per background and holiday (and per season
// on an ordinary day) into $TCAL_CONTACT_SHEET.
func TestContactSheet(t *testing.T) {
	dir := os.Getenv("TCAL_CONTACT_SHEET")
	if dir == "" {
		t.Skip("set TCAL_CONTACT_SHEET=<dir> to write the contact sheet")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) {
		if err := os.WriteFile(filepath.Join(dir, name+".png"), data, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Log("wrote", name)
	}
	box := scene.Box{X0: 35, X1: 65, Y0: 4, Y1: 20}
	wideBox := scene.Box{X0: 65, X1: 95, Y0: 10, Y1: 26}
	for _, bg := range []string{"seasons", "trees"} {
		for _, k := range holidayKinds(bg) {
			now := holidayTime(t, k)
			data := sheetPNG(bg, 100, 30, box, now, true, 91)
			name := bg + "-" + k.String()
			// Art that touches the box hides; show it again on a wider screen.
			if bg == "seasons" && bytes.Equal(data, sheetPNG(bg, 100, 30, box, now, false, 91)) {
				data = sheetPNG(bg, 160, 40, wideBox, now, true, 91)
				name += "-wide"
			}
			write(name, data)
		}
		for _, d := range []struct {
			name string
			at   time.Time
		}{
			{"winter", localDay(time.January, 20)},
			{"spring", localDay(time.April, 20)},
			{"summer", localDay(time.July, 10)},
			{"autumn", localDay(time.October, 10)},
		} {
			if o, ok := events.Active(d.at, &holidayBirthday); ok {
				t.Fatalf("%s: %v is active on the ordinary day", d.name, o.Kind)
			}
			write(bg+"-season-"+d.name, sheetPNG(bg, 100, 30, box, d.at, true, 91))
		}
	}
	// The other scenes. Strip scenes (train, container, harbor) run until
	// their vehicle is on screen.
	at := func(h, m int) time.Time { return time.Date(2026, time.March, 14, h, m, 0, 0, time.Local) }
	for _, e := range []struct {
		name  string
		bg    string
		now   time.Time
		steps int
	}{
		{"rain", "rain", at(12, 0), 91},
		{"starfield", "starfield", at(12, 0), 91},
		{"sky-dawn", "sky", at(6, 30), 91},
		{"sky-noon", "sky", at(12, 0), 91},
		{"sky-dusk", "sky", at(17, 30), 91},
		{"sky-night", "sky", at(23, 0), 91},
		{"flow", "flow", at(12, 0), 91},
		{"lava", "lava", at(12, 0), 91},
		{"hourglass-early", "hourglass", at(12, 0), 91},
		{"hourglass-late", "hourglass", at(12, 59), 91},
		{"aquarium", "aquarium", at(12, 0), 91},
		{"harbor", "harbor", at(12, 0), harborSteps},
		{"train", "train", at(12, 0), trainSteps},
		{"container", "container", at(12, 0), containerSteps},
		{"coast", "coast", at(12, 0), 91},
		{"coast-newyear", "coast", time.Date(2026, time.January, 1, 0, 30, 0, 0, time.Local), 91},
	} {
		write(e.name, sheetPNG(e.bg, 100, 30, box, e.now, true, e.steps))
	}
}

// Step counts at which the strip scenes' vehicles are on screen (seed 7, 11).
const (
	harborSteps    = 400
	trainSteps     = 150
	containerSteps = 91
)
