package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"testing"
	"time"

	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/kitty"
	"github.com/v4run/tcal/internal/palette"
	"github.com/v4run/tcal/internal/render"
	"github.com/v4run/tcal/internal/tui"
)

func TestParseBgTime(t *testing.T) {
	now := time.Date(2026, 10, 19, 9, 15, 42, 0, time.UTC)
	cases := []struct {
		in   string
		want time.Time
	}{
		{"", now},
		{"22:30", time.Date(2026, 10, 19, 22, 30, 0, 0, time.UTC)},
		{"2024-04-23", time.Date(2024, 4, 23, 9, 15, 42, 0, time.UTC)},
		{"2024-04-23T22:30", time.Date(2024, 4, 23, 22, 30, 0, 0, time.UTC)},
	}
	for _, tc := range cases {
		got, err := parseBgTime(tc.in, now)
		if err != nil {
			t.Fatalf("%q: %v", tc.in, err)
		}
		if !got.Equal(tc.want) {
			t.Errorf("%q: got %v, want %v", tc.in, got, tc.want)
		}
	}
	for _, bad := range []string{"25:00", "noon", "2024-13-01", "2024-04-23 22:30"} {
		if _, err := parseBgTime(bad, now); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

func writeCfg(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func emptyXDG(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

var cfgNow = time.Date(2026, 10, 19, 9, 15, 0, 0, time.UTC)

func TestConfigure_NoHomeIsNoFile(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	rc, err := configure(nil, io.Discard, cfgNow)
	if err != nil {
		t.Fatal(err)
	}
	if rc.bg != "" || !rc.bgOpts.Events || rc.bgOpts.Birthday != nil || rc.bgOpts.RandomPool != nil {
		t.Errorf("defaults changed: %+v", rc)
	}
}

func TestConfigure_NoFileUnchanged(t *testing.T) {
	emptyXDG(t)
	rc, err := configure(nil, io.Discard, cfgNow)
	if err != nil {
		t.Fatal(err)
	}
	if rc.state.Layout != render.LayoutHorizontal || rc.opts.WeekStart != time.Sunday ||
		rc.opts.Highlight != render.HighlightAll || rc.opts.ClockStyle != render.ClockBlock ||
		rc.opts.WithClock || rc.print || rc.bg != "" || rc.bgTime != nil || rc.bgMono ||
		!rc.bgOpts.Events || rc.bgOpts.Birthday != nil || rc.bgOpts.RandomPool != nil {
		t.Errorf("defaults changed: %+v", rc)
	}
}

func TestConfigure_ConfigSetsDefault(t *testing.T) {
	p := writeCfg(t, "layout = \"grid\"\nwith-clock = true\nbg = \"rain\"\nbg-color = false\n")
	rc, err := configure([]string{"--config", p}, io.Discard, cfgNow)
	if err != nil {
		t.Fatal(err)
	}
	if rc.state.Layout != render.LayoutGrid || !rc.opts.WithClock || rc.bg != "rain" || !rc.bgMono {
		t.Errorf("got %+v", rc)
	}
}

func TestConfigure_FlagBeatsConfig(t *testing.T) {
	p := writeCfg(t, "layout = \"grid\"\n")
	rc, err := configure([]string{"--config", p, "--layout", "horizontal"}, io.Discard, cfgNow)
	if err != nil {
		t.Fatal(err)
	}
	if rc.state.Layout != render.LayoutHorizontal {
		t.Errorf("layout = %v", rc.state.Layout)
	}
}

func TestConfigure_InvalidValueNamesFile(t *testing.T) {
	p := writeCfg(t, "layout = \"vertical\"\n")
	_, err := configure([]string{"--config", p}, io.Discard, cfgNow)
	if err == nil {
		t.Fatal("expected error")
	}
	for _, s := range []string{p, "layout", "vertical"} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("error %q missing %q", err, s)
		}
	}
}

func TestConfigure_InvalidTypeNamesFile(t *testing.T) {
	p := writeCfg(t, "months = \"six\"\n")
	_, err := configure([]string{"--config", p}, io.Discard, cfgNow)
	if err == nil || !strings.Contains(err.Error(), "months") {
		t.Fatalf("got %v", err)
	}
}

func TestConfigure_ForbiddenKey(t *testing.T) {
	p := writeCfg(t, "bg-time = \"22:00\"\n")
	if _, err := configure([]string{"--config", p}, io.Discard, cfgNow); err == nil {
		t.Fatal("expected error")
	}
}

func TestConfigure_Birthday(t *testing.T) {
	p := writeCfg(t, "birthday = \"05-17\"\n")
	rc, err := configure([]string{"--config", p}, io.Discard, cfgNow)
	if err != nil {
		t.Fatal(err)
	}
	if rc.bgOpts.Birthday == nil || *rc.bgOpts.Birthday != (events.MonthDay{Month: time.May, Day: 17}) {
		t.Errorf("birthday = %v", rc.bgOpts.Birthday)
	}
	p = writeCfg(t, "birthday = \"13-45\"\n")
	if _, err := configure([]string{"--config", p}, io.Discard, cfgNow); err == nil || !strings.Contains(err.Error(), p) {
		t.Errorf("got %v", err)
	}
}

func TestConfigure_RandomPool(t *testing.T) {
	p := writeCfg(t, "[random]\nbackgrounds = [\"rain\", \"life\"]\n")
	rc, err := configure([]string{"--config", p}, io.Discard, cfgNow)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rc.bgOpts.RandomPool, []string{"rain", "life"}) {
		t.Errorf("pool = %v", rc.bgOpts.RandomPool)
	}
}

func TestConfigure_RandomPoolUnknownName(t *testing.T) {
	for _, body := range []string{
		"[random]\nbackgrounds = [\"rain\", \"nope\"]\n",
		"[random]\nbackgrounds = [\"random\"]\n",
		"[random]\nbackgrounds = []\n",
	} {
		p := writeCfg(t, body)
		_, err := configure([]string{"--config", p}, io.Discard, cfgNow)
		if err == nil || !strings.Contains(err.Error(), p) {
			t.Errorf("%q: got %v", body, err)
		}
	}
}

func TestConfigure_EventsFalseFromConfig(t *testing.T) {
	p := writeCfg(t, "events = false\n")
	rc, err := configure([]string{"--config", p}, io.Discard, cfgNow)
	if err != nil {
		t.Fatal(err)
	}
	if rc.bgOpts.Events {
		t.Error("events should be false")
	}
	rc, err = configure([]string{"--config", p, "--events"}, io.Discard, cfgNow)
	if err != nil || !rc.bgOpts.Events {
		t.Errorf("flag should beat config: %v %v", rc.bgOpts.Events, err)
	}
}

func TestConfigure_ExplicitConfigFlag(t *testing.T) {
	emptyXDG(t)
	missing := filepath.Join(t.TempDir(), "missing.toml")
	if _, err := configure([]string{"--config", missing}, io.Discard, cfgNow); err == nil {
		t.Error("explicit missing config should error")
	}
	// A default-location file is read when --config is absent.
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	os.MkdirAll(filepath.Join(dir, "tcal"), 0o755)
	os.WriteFile(filepath.Join(dir, "tcal", "config.toml"), []byte("layout = \"grid\"\n"), 0o644)
	rc, err := configure(nil, io.Discard, cfgNow)
	if err != nil || rc.state.Layout != render.LayoutGrid {
		t.Errorf("default file not used: %v %v", rc.state.Layout, err)
	}
}

func TestConfigure_BgTime(t *testing.T) {
	emptyXDG(t)
	rc, err := configure([]string{"--bg-time", "22:30"}, io.Discard, cfgNow)
	if err != nil || rc.bgTime == nil || rc.bgTime.Hour() != 22 {
		t.Errorf("got %v %v", rc.bgTime, err)
	}
}

func TestConfigure_OverriddenValueStillValidated(t *testing.T) {
	p := writeCfg(t, "layout = \"gird\"\n")
	_, err := configure([]string{"--config", p, "--layout", "grid"}, io.Discard, cfgNow)
	if err == nil || !strings.Contains(err.Error(), "gird") {
		t.Fatalf("got %v, want error naming the bad config value", err)
	}
}

func TestConfigure_RandomPoolCaseInsensitive(t *testing.T) {
	p := writeCfg(t, "[random]\nbackgrounds = [\"Sky\"]\n")
	rc, err := configure([]string{"--config", p}, io.Discard, cfgNow)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rc.bgOpts.RandomPool, []string{"sky"}) {
		t.Errorf("pool = %v", rc.bgOpts.RandomPool)
	}
}

// fakeEnv replaces getenv for one test.
func fakeEnv(t *testing.T, env map[string]string) {
	t.Helper()
	orig := getenv
	getenv = func(k string) string { return env[k] }
	t.Cleanup(func() { getenv = orig })
}

func TestConfigure_BgStyleDefault(t *testing.T) {
	emptyXDG(t)
	rc, err := configure(nil, io.Discard, cfgNow)
	if err != nil || rc.bgStyle != tui.StyleClassic || rc.bgOpts.Style != tui.StyleClassic {
		t.Errorf("got %q / %q, %v; want classic", rc.bgStyle, rc.bgOpts.Style, err)
	}
}

func TestConfigure_BgStyleFlagAndConfig(t *testing.T) {
	p := writeCfg(t, "bg-style = \"smooth\"\n")
	rc, err := configure([]string{"--config", p}, io.Discard, cfgNow)
	if err != nil || rc.bgStyle != tui.StyleSmooth || rc.bgOpts.Style != tui.StyleSmooth {
		t.Errorf("config: got %q / %q, %v", rc.bgStyle, rc.bgOpts.Style, err)
	}
	rc, err = configure([]string{"--config", p, "--bg-style", "classic"}, io.Discard, cfgNow)
	if err != nil || rc.bgStyle != tui.StyleClassic || rc.bgOpts.Style != tui.StyleClassic {
		t.Errorf("flag: got %q / %q, %v", rc.bgStyle, rc.bgOpts.Style, err)
	}
}

func TestConfigure_BgStyleInvalid(t *testing.T) {
	emptyXDG(t)
	_, err := configure([]string{"--bg-style", "fancy"}, io.Discard, cfgNow)
	if err == nil || !strings.Contains(err.Error(), "fancy") {
		t.Errorf("flag: got %v, want error naming the value", err)
	}
	p := writeCfg(t, "bg-style = \"fancy\"\n")
	_, err = configure([]string{"--config", p}, io.Discard, cfgNow)
	if err == nil || !strings.Contains(err.Error(), "fancy") || !strings.Contains(err.Error(), p) {
		t.Errorf("config: got %v, want error naming the value and file", err)
	}
}

func TestConfigure_BgPalette(t *testing.T) {
	emptyXDG(t)
	fakeEnv(t, map[string]string{})
	rc, err := configure(nil, io.Discard, cfgNow)
	if err != nil || rc.bgPalette != palette.ANSI {
		t.Errorf("auto, no COLORTERM: got %v, %v; want ANSI", rc.bgPalette, err)
	}
	fakeEnv(t, map[string]string{"COLORTERM": "truecolor"})
	rc, err = configure([]string{"--bg-palette", "auto"}, io.Discard, cfgNow)
	if err != nil || rc.bgPalette != palette.TrueColor {
		t.Errorf("auto, COLORTERM=truecolor: got %v, %v; want TrueColor", rc.bgPalette, err)
	}
	fakeEnv(t, map[string]string{})
	rc, err = configure([]string{"--bg-palette", "truecolor"}, io.Discard, cfgNow)
	if err != nil || rc.bgPalette != palette.TrueColor {
		t.Errorf("truecolor: got %v, %v", rc.bgPalette, err)
	}
	fakeEnv(t, map[string]string{"COLORTERM": "truecolor"})
	p := writeCfg(t, "bg-palette = \"ansi\"\n")
	rc, err = configure([]string{"--config", p}, io.Discard, cfgNow)
	if err != nil || rc.bgPalette != palette.ANSI {
		t.Errorf("config ansi: got %v, %v", rc.bgPalette, err)
	}
	if _, err := configure([]string{"--bg-palette", "sepia"}, io.Discard, cfgNow); err == nil || !strings.Contains(err.Error(), "sepia") {
		t.Errorf("invalid flag: got %v", err)
	}
	p = writeCfg(t, "bg-palette = \"sepia\"\n")
	if _, err := configure([]string{"--config", p}, io.Discard, cfgNow); err == nil || !strings.Contains(err.Error(), "sepia") {
		t.Errorf("invalid config: got %v", err)
	}
}

func TestConfigure_NoColorBeatsPalette(t *testing.T) {
	emptyXDG(t)
	fakeEnv(t, map[string]string{})
	rc, err := configure([]string{"--bg-palette", "truecolor", "--no-color"}, io.Discard, cfgNow)
	if err != nil || rc.opts.Color {
		t.Errorf("--no-color: color = %v, %v", rc.opts.Color, err)
	}
	fakeEnv(t, map[string]string{"NO_COLOR": "1", "COLORTERM": "truecolor"})
	rc, err = configure([]string{"--bg-palette", "truecolor"}, io.Discard, cfgNow)
	if err != nil || rc.opts.Color {
		t.Errorf("NO_COLOR: color = %v, %v", rc.opts.Color, err)
	}
}

func TestParseColors(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want render.Colors
		ok   bool
	}{
		{"#4a4a52,#f0f0f0", render.Colors{Bg: "#4a4a52", Fg: "#f0f0f0"}, true},
		{"3", render.Colors{Bg: "3"}, true},
		{"3, 0", render.Colors{Bg: "3", Fg: "0"}, true},
		{"#ABCDEF", render.Colors{Bg: "#ABCDEF"}, true},
		{"#zzz", render.Colors{}, false},
		{"256", render.Colors{}, false},
		{"1,2,3", render.Colors{}, false},
		{"", render.Colors{}, false},
	} {
		got, err := parseColors(tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("parseColors(%q) = %+v, %v; want %+v, ok=%v", tc.in, got, err, tc.want, tc.ok)
		}
	}
}

// fakeKitty replaces detectKitty for one test.
func fakeKitty(t *testing.T, s kitty.Support) {
	t.Helper()
	orig := detectKitty
	detectKitty = func() kitty.Support { return s }
	t.Cleanup(func() { detectKitty = orig })
}

func TestConfigure_BgPPCDefault(t *testing.T) {
	emptyXDG(t)
	rc, err := configure(nil, io.Discard, cfgNow)
	if err != nil || rc.bgPPC != 8 {
		t.Errorf("got %d, %v; want 8", rc.bgPPC, err)
	}
}

func TestConfigure_BgPPCRange(t *testing.T) {
	emptyXDG(t)
	for _, bad := range []string{"1", "33"} {
		_, err := configure([]string{"--bg-ppc", bad}, io.Discard, cfgNow)
		if err == nil || !strings.Contains(err.Error(), `--bg-ppc "`+bad+`"`) {
			t.Errorf("%s: got %v, want range error", bad, err)
		}
	}
	for _, ok := range []string{"2", "32"} {
		if _, err := configure([]string{"--bg-ppc", ok}, io.Discard, cfgNow); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
}

func TestConfigure_BgPPCFromConfig(t *testing.T) {
	p := writeCfg(t, "bg-ppc = 12\n")
	rc, err := configure([]string{"--config", p}, io.Discard, cfgNow)
	if err != nil || rc.bgPPC != 12 {
		t.Errorf("config: got %d, %v; want 12", rc.bgPPC, err)
	}
	rc, err = configure([]string{"--config", p, "--bg-ppc", "6"}, io.Discard, cfgNow)
	if err != nil || rc.bgPPC != 6 {
		t.Errorf("flag: got %d, %v; want 6", rc.bgPPC, err)
	}
	bad := writeCfg(t, "bg-ppc = 40\n")
	if _, err := configure([]string{"--config", bad}, io.Discard, cfgNow); err == nil || !strings.Contains(err.Error(), bad) {
		t.Errorf("bad config: got %v", err)
	}
}

func TestConfigure_PixelKeptWhenSupported(t *testing.T) {
	emptyXDG(t)
	fakeEnv(t, map[string]string{})
	fakeKitty(t, kitty.Support{OK: true})
	rc, err := configure([]string{"--bg", "seasons", "--bg-style", "pixel"}, io.Discard, cfgNow)
	if err != nil {
		t.Fatal(err)
	}
	if rc.bgStyle != tui.StylePixel || rc.bgOpts.Style != tui.StylePixel {
		t.Errorf("style %q / %q, want pixel", rc.bgStyle, rc.bgOpts.Style)
	}
	if rc.bgPalette != palette.TrueColor {
		t.Errorf("palette %v, want TrueColor", rc.bgPalette)
	}
	if rc.pixel.PPC != 8 || rc.pixel.Tmux {
		t.Errorf("pixel %+v", rc.pixel)
	}
}

func TestConfigure_PixelFallsBack(t *testing.T) {
	cases := []struct {
		name string
		args []string
		env  map[string]string
		sup  kitty.Support
	}{
		{"unsupported", nil, nil, kitty.Support{}},
		{"no-color flag", []string{"--no-color"}, nil, kitty.Support{OK: true}},
		{"NO_COLOR", nil, map[string]string{"NO_COLOR": "1"}, kitty.Support{OK: true}},
		{"bg-color false", []string{"--bg-color=false"}, nil, kitty.Support{OK: true}},
		{"explicit ansi", []string{"--bg-palette", "ansi"}, nil, kitty.Support{OK: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			emptyXDG(t)
			env := tc.env
			if env == nil {
				env = map[string]string{}
			}
			fakeEnv(t, env)
			fakeKitty(t, tc.sup)
			base := append([]string{"--bg", "seasons"}, tc.args...)
			rc, err := configure(append(base, "--bg-style", "pixel"), io.Discard, cfgNow)
			if err != nil {
				t.Fatal(err)
			}
			want, err := configure(append(base, "--bg-style", "smooth"), io.Discard, cfgNow)
			if err != nil {
				t.Fatal(err)
			}
			if rc.bgStyle != tui.StyleSmooth || rc.bgOpts.Style != tui.StyleSmooth {
				t.Errorf("style %q / %q, want smooth", rc.bgStyle, rc.bgOpts.Style)
			}
			if rc.bgPalette != want.bgPalette {
				t.Errorf("palette %v, want %v", rc.bgPalette, want.bgPalette)
			}
			if rc.pixel.PPC != 0 {
				t.Errorf("pixel options set while off: %+v", rc.pixel)
			}
		})
	}
}

func TestConfigure_PixelTmuxFlag(t *testing.T) {
	emptyXDG(t)
	fakeEnv(t, map[string]string{})
	fakeKitty(t, kitty.Support{OK: true, Tmux: true})
	rc, err := configure([]string{"--bg-style", "pixel"}, io.Discard, cfgNow)
	if err != nil || !rc.pixel.Tmux {
		t.Errorf("got %+v, %v; want Tmux", rc.pixel, err)
	}
}

func TestConfigure_DetectOnlyForPixel(t *testing.T) {
	emptyXDG(t)
	orig := detectKitty
	detectKitty = func() kitty.Support { t.Error("detectKitty called"); return kitty.Support{} }
	t.Cleanup(func() { detectKitty = orig })
	for _, s := range []string{"classic", "smooth"} {
		if _, err := configure([]string{"--bg-style", s}, io.Discard, cfgNow); err != nil {
			t.Fatal(err)
		}
	}
}

func TestConfigure_BgStyleListsPixel(t *testing.T) {
	emptyXDG(t)
	_, err := configure([]string{"--bg-style", "nope"}, io.Discard, cfgNow)
	if err == nil || !strings.Contains(err.Error(), "classic|smooth|pixel") {
		t.Errorf("got %v", err)
	}
}
