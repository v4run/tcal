package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"

	"github.com/v4run/tcal/internal/config"
	"github.com/v4run/tcal/internal/events"
	"github.com/v4run/tcal/internal/kitty"
	"github.com/v4run/tcal/internal/palette"
	"github.com/v4run/tcal/internal/printout"
	"github.com/v4run/tcal/internal/render"
	"github.com/v4run/tcal/internal/tui"
)

// fallbackVersion is reported only when build info is unavailable
// (which shouldn't happen for Go ≥ 1.18 binaries). `go install` users
// get the actual module version from runtime/debug.ReadBuildInfo.
const fallbackVersion = "v0.1.0"

func versionString() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			return v
		}
	}
	return fallbackVersion
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		if errors.Is(err, errVersion) || errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "tcal:", err)
		os.Exit(2)
	}
}

var errVersion = errors.New("--version")

// runConfig is everything run needs after flags and config are resolved.
type runConfig struct {
	state  render.State
	opts   render.Options
	print  bool
	width  int
	bg     string
	bgOpts tui.BackgroundOptions
	bgMono bool
	// bgBehind is the background's opacity behind the calendar, 0 to 100.
	bgBehind int
	bgTime   *time.Time // nil when --bg-time is unset
	// bgStyle is the resolved style (also in bgOpts.Style): a requested
	// pixel style that cannot be drawn has already become smooth.
	bgStyle string
	// bgPalette is the colour depth for true-colour backgrounds.
	bgPalette palette.Mode
	// bgPPC is pixels per cell column for the pixel style.
	bgPPC int
	// pixel is set (PPC > 0) only when the pixel style is active.
	pixel tui.PixelOptions
}

// detectKitty reports whether the terminal draws kitty graphics; tests
// replace it. It is consulted only for --bg-style pixel.
var detectKitty = func() kitty.Support { return kitty.Detect(getenv, kitty.RunTmux) }

// getenv reads the environment; tests replace it.
var getenv = os.Getenv

// configForbidden lists flags the config file may never set.
var configForbidden = []string{"date", "year", "print", "bg-time", "version", "config", "init-config"}

func run(args []string, stdout, stderr *os.File) error {
	rc, err := configure(args, stderr, time.Now())
	if err != nil {
		if errors.Is(err, errVersion) {
			fmt.Fprintln(stdout, "tcal", versionString())
		}
		if w, ok := errors.AsType[configWritten](err); ok {
			fmt.Fprintln(stdout, "tcal: wrote", w.path)
			return nil
		}
		return err
	}

	if rc.print {
		rc.state.Height = 0
		rc.state.Width = resolveWidth(rc.width, stdout)
		return printout.Run(rc.state, rc.opts, stdout)
	}

	rc.state.Width, rc.state.Height = currentTermSize(stdout)
	pixel := rc.bgStyle == tui.StylePixel
	model := tui.New(rc.state, rc.opts)
	// The background time must be set first: Random consults it.
	if rc.bgTime != nil {
		model = model.WithBackgroundTime(*rc.bgTime)
	}
	if rc.bg != "" {
		model = model.WithBackground(rc.bg, rc.bgOpts)
	}
	if rc.bgMono {
		model = model.WithBackgroundMono()
	}
	model = model.WithBackgroundBehind(rc.bgBehind)
	if rc.bg != "" {
		// Ask the terminal for its background once, before Bubble Tea owns it.
		// Only smooth, coloured output needs it; the query would change
		// classic startup.
		termBg := palette.Dark
		if (rc.bgStyle == tui.StyleSmooth || pixel) && !rc.bgMono && rc.opts.Color && !lipgloss.HasDarkBackground() {
			termBg = palette.Light
		}
		model = model.WithBackgroundPalette(rc.bgPalette, termBg)
	}
	progOpts := []tea.ProgramOption{tea.WithAltScreen()}
	var sw interface {
		tui.GraphicsWriter
		io.Writer
	}
	if rc.bgStyle == tui.StyleSmooth || pixel {
		// Bubble Tea v1.3.10 never emits DEC 2026; bracket each frame flush.
		s := tui.NewSyncWriter(os.Stdout)
		sw = s
		progOpts = append(progOpts, tea.WithOutput(s))
	}
	if pixel {
		po := rc.pixel
		var fallback func() (float64, float64)
		if po.Tmux {
			fallback = tmuxCellSize(kitty.RunTmux)
		}
		po.CellSize = cellSize(os.Stdout, fallback)
		model = model.WithPixel(sw, po)
	}
	prog := tea.NewProgram(model, progOpts...)
	_, err = prog.Run()
	if pixel {
		// Backstop: remove the images even if the model did not get to.
		var del bytes.Buffer
		kitty.Delete(&del)
		if frame, ferr := kitty.Frame(del.Bytes(), rc.pixel.Tmux); ferr == nil {
			_ = sw.WriteGraphics(frame)
		}
	}
	return err
}

// configure parses args, layers the config file under them (flags win) and
// validates everything.
func configure(args []string, stderr io.Writer, now time.Time) (runConfig, error) {
	fs := flag.NewFlagSet("tcal", flag.ContinueOnError)
	fs.SetOutput(stderr)

	layout := fs.String("layout", "horizontal", "horizontal|grid")
	date := fs.String("date", "", "YYYY-MM or YYYY-MM-DD (default today)")
	year := fs.Int("year", 0, "shorthand for --date=YYYY-01")
	months := fs.Int("months", 0, "number of months (0 = layout default)")
	weekStart := fs.String("week-start", "sun", "sun|mon")
	highlight := fs.String("highlight", "combined", "combined|reverse|bracket|color|none")
	noColor := fs.Bool("no-color", false, "disable ANSI color (also honors NO_COLOR env)")
	print := fs.Bool("print", false, "one-shot render to stdout, no TUI")
	width := fs.Int("width", 0, "terminal width (print mode only)")
	withClock := fs.Bool("with-clock", false, "include block clock in print mode")
	clockStyle := fs.String("clock-style", "block", "block|inline|boxed")
	todayColor := fs.String("today-color", defaultTodayColor, `today's block: "background" or "background,digits", each #rrggbb or a palette number 0-255`)
	cursorColor := fs.String("cursor-color", defaultCursorColor, `the date cursor's block: "background" or "background,digits", each #rrggbb or a palette number 0-255`)
	neighbors := fs.String("neighbors", "auto", "thin look, the months either side of this one: auto (big if they fit, else small) | small (always small) | big (big if they fit, else hidden)")
	look := fs.String("look", "classic", "clock and calendar look: classic|thin (thin falls back to classic when it does not fit)")
	bgS := fs.String("bg", "none", "ambient background in live mode: none|random|"+strings.Join(tui.Backgrounds(), "|"))
	bgStyleS := fs.String("bg-style", tui.StyleClassic, "background style: "+strings.Join(tui.Styles(), "|"))
	bgPaletteS := fs.String("bg-palette", "auto", "background colors: auto|truecolor|ansi")
	bgPPCFlag := fs.Int("bg-ppc", 8, "pixels per cell column for --bg-style pixel (2-32)")
	bgBehind := fs.Int("bg-behind", 0, "background opacity behind the calendar and clock, 0-100 (0 = off); [ and ] change it live")
	bgColor := fs.Bool("bg-color", true, "tint the background; false draws it dim in the foreground color")
	bgTimeS := fs.String("bg-time", "", "time seen by time-aware backgrounds: HH:MM, YYYY-MM-DD or YYYY-MM-DDTHH:MM")
	showEvents := fs.Bool("events", true, "show holiday scenes in the seasons background")
	configPath := fs.String("config", "", "config file (default ~/.config/tcal/config.toml)")
	initConfig := fs.Bool("init-config", false, "write a config file with every default (to --config or the default location), then exit")
	showVersion := fs.Bool("version", false, "print version and exit")

	if err := fs.Parse(args); err != nil {
		return runConfig{}, err
	}
	if *showVersion {
		return runConfig{}, errVersion
	}
	if *initConfig {
		path := *configPath
		if path == "" {
			path = config.DefaultPath()
		}
		return runConfig{}, writeConfig(path, fs)
	}

	setOnCLI := map[string]bool{}
	var allowed []string
	fs.Visit(func(f *flag.Flag) { setOnCLI[f.Name] = true })
	fs.VisitAll(func(f *flag.Flag) {
		if !slices.Contains(configForbidden, f.Name) {
			allowed = append(allowed, f.Name)
		}
	})

	path, mustExist := *configPath, true
	if path == "" {
		path, mustExist = config.DefaultPath(), false
	}
	cfg := config.Config{Flags: map[string]string{}}
	if path != "" { // no default path (no home directory): behave as if no file exists
		var err error
		if cfg, err = config.Load(path, mustExist, allowed); err != nil {
			return runConfig{}, err
		}
	}

	validators := map[string]func(string) error{
		"layout":       func(s string) error { _, err := parseLayout(s); return err },
		"week-start":   func(s string) error { _, err := parseWeekStart(s); return err },
		"highlight":    func(s string) error { _, err := parseHighlight(s); return err },
		"clock-style":  func(s string) error { _, err := parseClockStyle(s); return err },
		"look":         func(s string) error { _, err := parseLook(s); return err },
		"bg":           func(s string) error { _, err := parseBackground(s); return err },
		"bg-style":     func(s string) error { _, err := parseBgStyle(s); return err },
		"bg-palette":   func(s string) error { _, err := parseBgPalette(s); return err },
		"no-color":     func(s string) error { _, err := strconv.ParseBool(s); return err },
		"with-clock":   func(s string) error { _, err := strconv.ParseBool(s); return err },
		"neighbors":    func(s string) error { _, err := parseNeighbors(s); return err },
		"today-color":  func(s string) error { _, err := parseColors(s); return err },
		"cursor-color": func(s string) error { _, err := parseColors(s); return err },
		"bg-color":     func(s string) error { _, err := strconv.ParseBool(s); return err },
		"events":       func(s string) error { _, err := strconv.ParseBool(s); return err },
		"months":       func(s string) error { _, err := strconv.Atoi(s); return err },
		"bg-ppc":       func(s string) error { _, err := parseBgPPC(s); return err },
		"bg-behind":    func(s string) error { _, err := parseBgBehind(s); return err },
		"width":        func(s string) error { _, err := strconv.Atoi(s); return err },
	}
	keys := make([]string, 0, len(cfg.Flags))
	for k := range cfg.Flags {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		v := cfg.Flags[k]
		if check, ok := validators[k]; ok {
			if err := check(v); err != nil {
				return runConfig{}, fmt.Errorf("config %s: %s = %s: %w", cfg.Path, k, v, err)
			}
		}
		if setOnCLI[k] {
			continue
		}
		if err := fs.Set(k, v); err != nil {
			return runConfig{}, fmt.Errorf("config %s: %s = %s: %w", cfg.Path, k, v, err)
		}
	}

	bgStyle, err := parseBgStyle(*bgStyleS)
	if err != nil {
		return runConfig{}, err
	}
	bgPalette, err := parseBgPalette(*bgPaletteS)
	if err != nil {
		return runConfig{}, err
	}
	if _, err := parseBgBehind(strconv.Itoa(*bgBehind)); err != nil {
		return runConfig{}, err
	}
	bgPPC, err := parseBgPPC(strconv.Itoa(*bgPPCFlag))
	if err != nil {
		return runConfig{}, err
	}
	bgOpts := tui.BackgroundOptions{Events: *showEvents, Style: bgStyle}
	if cfg.RandomPool != nil {
		known := tui.Backgrounds()
		pool := make([]string, len(cfg.RandomPool))
		for i, name := range cfg.RandomPool {
			name = strings.ToLower(name)
			pool[i] = name
			if !slices.Contains(known, name) {
				return runConfig{}, fmt.Errorf("config %s: random.backgrounds: unknown background %q (expected %s)", cfg.Path, name, strings.Join(known, "|"))
			}
		}
		bgOpts.RandomPool = pool
	}
	if cfg.Birthday != "" {
		md, err := events.ParseBirthday(cfg.Birthday)
		if err != nil {
			return runConfig{}, fmt.Errorf("config %s: birthday: %w", cfg.Path, err)
		}
		bgOpts.Birthday = &md
	}

	bg, err := parseBackground(*bgS)
	if err != nil {
		return runConfig{}, err
	}
	var bgTime *time.Time
	if *bgTimeS != "" {
		t, err := parseBgTime(*bgTimeS, now)
		if err != nil {
			return runConfig{}, err
		}
		bgTime = &t
	}

	state, opts, err := buildState(*layout, *date, *year, *months, *weekStart, *highlight, *clockStyle, *noColor, *withClock)
	if err != nil {
		return runConfig{}, err
	}
	if opts.Look, err = parseLook(*look); err != nil {
		return runConfig{}, err
	}
	if opts.Neighbors, err = parseNeighbors(*neighbors); err != nil {
		return runConfig{}, err
	}
	opts.Birthday = bgOpts.Birthday
	if opts.CursorColors, err = parseColors(*cursorColor); err != nil {
		return runConfig{}, err
	}
	// The default today keeps the theme's yellow drawn the classic way.
	if *todayColor != defaultTodayColor {
		if opts.TodayColors, err = parseColors(*todayColor); err != nil {
			return runConfig{}, err
		}
	}

	var pixel tui.PixelOptions
	if bgStyle == tui.StylePixel {
		// Pixel needs a kitty-graphics terminal, colour, a tinted background
		// and a palette not forced to ANSI; otherwise draw it smooth.
		mode, auto, _ := palette.Parse(*bgPaletteS)
		support := detectKitty()
		if support.OK && opts.Color && *bgColor && (auto || mode != palette.ANSI) {
			if auto {
				bgPalette = palette.TrueColor
			}
			pixel = tui.PixelOptions{PPC: bgPPC, Tmux: support.Tmux}
		} else {
			bgStyle = tui.StyleSmooth
			bgOpts.Style = bgStyle
		}
	}

	return runConfig{
		state:    state,
		opts:     opts,
		print:    *print,
		width:    *width,
		bg:       bg,
		bgOpts:   bgOpts,
		bgMono:   !*bgColor,
		bgBehind: *bgBehind,
		bgTime:   bgTime,

		bgStyle:   bgStyle,
		bgPalette: bgPalette,
		bgPPC:     bgPPC,
		pixel:     pixel,
	}, nil
}

func buildState(layoutS, dateS string, year, months int, weekStartS, highlightS, clockStyleS string, noColor, withClock bool) (render.State, render.Options, error) {
	now := time.Now()
	anchor := now

	switch {
	case dateS != "":
		t, err := parseDate(dateS)
		if err != nil {
			return render.State{}, render.Options{}, err
		}
		anchor = t
	case year != 0:
		anchor = time.Date(year, 1, 1, 0, 0, 0, 0, now.Location())
	}

	layout, err := parseLayout(layoutS)
	if err != nil {
		return render.State{}, render.Options{}, err
	}
	weekStart, err := parseWeekStart(weekStartS)
	if err != nil {
		return render.State{}, render.Options{}, err
	}
	highlight, err := parseHighlight(highlightS)
	if err != nil {
		return render.State{}, render.Options{}, err
	}
	clockStyle, err := parseClockStyle(clockStyleS)
	if err != nil {
		return render.State{}, render.Options{}, err
	}

	color := !noColor && getenv("NO_COLOR") == ""

	return render.State{
			Anchor: anchor,
			Today:  now,
			Now:    now,
			Layout: layout,
			Months: months,
		},
		render.Options{
			WeekStart:  weekStart,
			Color:      color,
			Highlight:  highlight,
			ClockStyle: clockStyle,
			WithClock:  withClock,
		}, nil
}

func parseDate(s string) (time.Time, error) {
	formats := []string{"2006-01-02", "2006-01"}
	for _, f := range formats {
		if t, err := time.ParseInLocation(f, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf(`invalid --date %q: expected YYYY-MM or YYYY-MM-DD`, s)
}

func parseLayout(s string) (render.Layout, error) {
	switch strings.ToLower(s) {
	case "horizontal", "h":
		return render.LayoutHorizontal, nil
	case "grid", "g":
		return render.LayoutGrid, nil
	}
	return 0, fmt.Errorf("unknown --layout %q (expected horizontal|grid)", s)
}

func parseWeekStart(s string) (time.Weekday, error) {
	switch strings.ToLower(s) {
	case "sun", "sunday":
		return time.Sunday, nil
	case "mon", "monday":
		return time.Monday, nil
	}
	return 0, fmt.Errorf("unknown --week-start %q (expected sun|mon)", s)
}

func parseHighlight(s string) (render.HighlightMask, error) {
	switch strings.ToLower(s) {
	case "combined":
		return render.HighlightAll, nil
	case "reverse":
		return render.HighlightReverse, nil
	case "bracket":
		return render.HighlightBracket, nil
	case "color":
		return render.HighlightColor, nil
	case "none":
		return render.HighlightNone, nil
	}
	return 0, fmt.Errorf("unknown --highlight %q (expected combined|reverse|bracket|color|none)", s)
}

func parseClockStyle(s string) (render.ClockStyle, error) {
	switch strings.ToLower(s) {
	case "block":
		return render.ClockBlock, nil
	case "inline":
		return render.ClockInline, nil
	case "boxed":
		return render.ClockBoxed, nil
	}
	return 0, fmt.Errorf("unknown --clock-style %q (expected block|inline|boxed)", s)
}

func parseBgBehind(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 100 {
		return 0, fmt.Errorf("invalid --bg-behind %q (expected 0-100)", s)
	}
	return n, nil
}

// The highlight colours' defaults: the theme's yellow behind dark digits for
// today, a slate behind near-white digits for the cursor.
const (
	defaultTodayColor  = "3,0"
	defaultCursorColor = "#4a4a52,#f0f0f0"
)

// parseColors reads "background" or "background,digits", each a #rrggbb
// hex colour or a palette number 0-255.
func parseColors(s string) (render.Colors, error) {
	parts := strings.Split(s, ",")
	if len(parts) > 2 {
		return render.Colors{}, fmt.Errorf(`invalid colour %q (expected "background" or "background,digits")`, s)
	}
	for i, p := range parts {
		p = strings.TrimSpace(p)
		parts[i] = p
		if n, err := strconv.Atoi(p); err == nil && n >= 0 && n <= 255 {
			continue
		}
		if len(p) == 7 && p[0] == '#' {
			if _, err := strconv.ParseUint(p[1:], 16, 32); err == nil {
				continue
			}
		}
		return render.Colors{}, fmt.Errorf("invalid colour %q in %q (expected #rrggbb or 0-255)", p, s)
	}
	c := render.Colors{Bg: parts[0]}
	if len(parts) == 2 {
		c.Fg = parts[1]
	}
	return c, nil
}

func parseNeighbors(s string) (render.Neighbors, error) {
	switch strings.ToLower(s) {
	case "auto":
		return render.NeighborsAuto, nil
	case "small":
		return render.NeighborsSmall, nil
	case "big":
		return render.NeighborsBig, nil
	}
	return 0, fmt.Errorf("unknown --neighbors %q (expected auto|small|big)", s)
}

func parseLook(s string) (render.Look, error) {
	switch strings.ToLower(s) {
	case "classic":
		return render.LookClassic, nil
	case "thin":
		return render.LookThin, nil
	}
	return 0, fmt.Errorf("unknown --look %q (expected classic|thin)", s)
}

func parseBackground(s string) (string, error) {
	s = strings.ToLower(s)
	if s == "none" {
		return "", nil
	}
	if s == tui.Random || slices.Contains(tui.Backgrounds(), s) {
		return s, nil
	}
	return "", fmt.Errorf("unknown --bg %q (expected none|random|%s)", s, strings.Join(tui.Backgrounds(), "|"))
}

func parseBgStyle(s string) (string, error) {
	if l := strings.ToLower(s); slices.Contains(tui.Styles(), l) {
		return l, nil
	}
	return "", fmt.Errorf("unknown --bg-style %q (expected %s)", s, strings.Join(tui.Styles(), "|"))
}

func parseBgPPC(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 2 || n > 32 {
		return 0, fmt.Errorf("invalid --bg-ppc %q (expected 2-32)", s)
	}
	return n, nil
}

// parseBgPalette parses --bg-palette; auto detects true colour from
// COLORTERM.
func parseBgPalette(s string) (palette.Mode, error) {
	mode, auto, err := palette.Parse(s)
	if err != nil {
		return 0, fmt.Errorf("unknown --bg-palette %q (expected auto|truecolor|ansi)", s)
	}
	if auto {
		mode = palette.Detect(getenv)
	}
	return mode, nil
}

// parseBgTime parses --bg-time. A bare time keeps today's date; a bare date
// keeps the current time of day.
func parseBgTime(s string, now time.Time) (time.Time, error) {
	if s == "" {
		return now, nil
	}
	loc := now.Location()
	if t, err := time.ParseInLocation("2006-01-02T15:04", s, loc); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("2006-01-02", s, loc); err == nil {
		h, m, sec := now.Clock()
		return time.Date(t.Year(), t.Month(), t.Day(), h, m, sec, 0, loc), nil
	}
	if t, err := time.ParseInLocation("15:04", s, loc); err == nil {
		y, mo, d := now.Date()
		return time.Date(y, mo, d, t.Hour(), t.Minute(), 0, 0, loc), nil
	}
	return time.Time{}, fmt.Errorf(`invalid --bg-time %q: expected HH:MM, YYYY-MM-DD or YYYY-MM-DDTHH:MM`, s)
}

func resolveWidth(flagW int, f *os.File) int {
	if flagW > 0 {
		return flagW
	}
	if w, _, err := term.GetSize(int(f.Fd())); err == nil && w > 0 {
		return w
	}
	return 80
}

func currentTermSize(f *os.File) (int, int) {
	if w, h, err := term.GetSize(int(f.Fd())); err == nil && w > 0 && h > 0 {
		return w, h
	}
	return 80, 24
}
