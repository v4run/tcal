# Pixel Backgrounds Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A third background style, `pixel`, that draws seasons (with Christmas art) as a kitty-graphics image under the calendar text, in kitty and Ghostty, directly and inside tmux, falling back to smooth everywhere else.

**Architecture:**
- Pixel scenes paint into an RGBA canvas (`internal/pixels`).
- Each background step, the model exports that canvas, encodes it as a kitty command (`internal/kitty`) and writes it straight to the terminal through the existing sync writer. The writer gains a lock and a raw graphics call. Bubble Tea keeps drawing only the text.
- Inside tmux, the frame is one passthrough with synchronized output inside it, and `overlay()` fills the margins with Unicode placeholder cells instead of blanks.

**Tech Stack:** Go 1.26, Bubble Tea v1.3.10, lipgloss, `compress/zlib`, `encoding/base64`, `golang.org/x/sys/unix` (already an indirect dependency; becomes direct for `TIOCGWINSZ`).

**Spec:** `docs/superpowers/specs/2026-12-13-pixel-backgrounds-design.md`

## Global Constraints

- **Classic and smooth stay byte-for-byte unchanged.** Every existing test, including the `internal/tui/testdata/classic/*.golden` files, must pass untouched.
- **Default `--bg-style` stays `classic`.**
- **Opacity:** every exported pixel's alpha is at most **0.75** (`pixels.MaxAlpha`, the same value as `tui.keepFactor`).
- **Image ID is `42`** (`kitty.ImageID`), so a 256-colour foreground (`38;5;42`) encodes it in placeholders. Placement id is `1`.
- **Kitty commands:**
  - every command carries `q=2`;
  - transmit is `a=T,f=32,o=z`, with base64 in chunks of **4096** bytes (`m=1` on all but the last, `m=0` on the last);
  - direct placement uses `z=-1,C=1,c=<cols>,r=<rows>`;
  - tmux placement uses `U=1,c=<cols>,r=<rows>`.
- **tmux:**
  - passthrough is `ESC P tmux;` + payload with every ESC doubled + `ESC \`;
  - **one** passthrough per frame, with `ESC[?2026h … ESC[?2026l` inside it;
  - a frame whose passthrough exceeds **1 048 576** bytes is not sent.
- **`--bg-ppc`:** default **8**; valid range **2–32**; an out-of-range value is an error naming the value. It's a config key, flag beats config, and it's written by `--init-config`.
- **Supported terminals:**
  - outside tmux: `TERM` ∈ {`xterm-kitty`, `xterm-ghostty`}, or `TERM_PROGRAM` = `ghostty`, or `KITTY_WINDOW_ID` non-empty;
  - inside tmux (`TMUX` non-empty): every line of `tmux list-clients -F '#{client_termname}'` ∈ {`xterm-kitty`, `xterm-ghostty`}, and `tmux show -gv allow-passthrough` ∈ {`on`, `all`}.
- **Pixel runs only when** the terminal is supported, colour is on (no `--no-color`, `NO_COLOR` or `--bg-color=false`), and `--bg-palette` wasn't explicitly `ansi`. Otherwise the run is identical to `--bg-style smooth`.
- **Palette under pixel:** with `--bg-palette auto` and pixel active, the palette mode is `TrueColor`.
- **Holidays:** only Christmas has pixel art. On any other active holiday, including the birthday, pixel seasons hands the whole background to smooth seasons for that day.
- **`--bg-behind`:**
  - outside tmux, only **blank** box cells show the image, at `behind/100 × 0.75` opacity. Cells with glyphs, or inside a background/reverse run, are fully transparent.
  - inside tmux it has no effect.
- **Formatting:** run `gofmt -w` on changed Go files before every commit (and `goimports -w` if installed).
- **Commit trailer:** `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **Zero-size terminal, or a step before the first `WindowSizeMsg`.** Nothing is sent and nothing panics. *Test: Task 7, `TestPixel_ZeroSizeSendsNothing`.*
2. **Terminal wider or taller than 297 cells inside tmux** (the diacritics table ends). Cells beyond the table are blanks, with no panic. *Test: Task 2, `TestPlaceholders_BeyondTableAreBlank`.*
3. **Huge frame in tmux** (big window, high `--bg-ppc`).
   - Over-limit frames are skipped.
   - After 30 consecutive skips, the background becomes smooth seasons, and the image is deleted.
   - *Test: Task 7, `TestPixel_TooLargeFallsBackToSmooth`.*
4. **Quitting with `q` or `ctrl+c`.** The image delete is written before `tea.Quit`. *Test: Task 7, `TestPixel_QuitDeletesImage`.*
5. **Moving the date cursor onto an unported holiday and back** (for example, Diwali, then Christmas).
   - The image is deleted and glyphs appear.
   - Coming back resumes images.
   - *Test: Task 7, `TestPixel_HandoffDeletesThenResumes`.*

---

## File Structure

| File | Responsibility |
|---|---|
| `internal/pixels/canvas.go` (create) | RGBA float canvas, anti-aliased primitives, export with alpha cap and cell mask |
| `internal/pixels/scene.go` (create) | `pixels.Scene` interface |
| `internal/pixels/canvas_test.go` (create) | canvas tests |
| `internal/kitty/kitty.go` (create) | transmit, delete, frame wrapping, passthrough, size guard |
| `internal/kitty/placeholder.go` (create) | placeholder runs |
| `internal/kitty/diacritics.go` (create) | the 297 row/column diacritics, from kitty's `gen/rowcolumn-diacritics.txt` |
| `internal/kitty/detect.go` (create) | support detection |
| `internal/kitty/*_test.go` (create) | tests |
| `internal/tui/syncwriter.go` (modify) | mutex, `WriteGraphics` |
| `internal/pixel/eventart/eventart.go`, `christmas.go` (create) | pixel holiday art registry, Christmas |
| `internal/pixel/seasons/seasons.go` (create) | pixel seasons with smooth handoff |
| `internal/tui/pixel.go` (create) | `StylePixel`, registry, pixel pipeline on the model, mask, placeholders |
| `internal/tui/smooth.go`, `background.go`, `model.go` (modify) | style list, scene selection, overlay placeholders, tick/quit hooks |
| `cmd/tcal/main.go`, `cmd/tcal/cellsize.go` (modify/create) | flags, detection, style resolution, wiring, cell pixel size |
| `README.md` (modify) | docs |

---

### Task 1: Pixel canvas

**Files:**
- Create: `internal/pixels/canvas.go`, `internal/pixels/scene.go`
- Test: `internal/pixels/canvas_test.go`

**Interfaces:**
- Produces:
  ```go
  package pixels
  const MaxAlpha = 0.75
  type Canvas struct{ /* premultiplied float32 RGBA */ }
  func (c *Canvas) Reset(cols, rows int, cellW, cellH float64) // px size = round(cols*cellW) × round(rows*cellH); negatives clamp to 0
  func (c *Canvas) Size() (w, h int)          // pixels
  func (c *Canvas) Cell() (cw, ch float64)    // pixels per cell
  func (c *Canvas) Clear()
  func (c *Canvas) Disc(x, y, r float64, col scene.RGB, a float64)
  func (c *Canvas) Line(x0, y0, x1, y1, r float64, col scene.RGB, a float64) // round-capped, radius r
  func (c *Canvas) Ellipse(x, y, rx, ry, angle float64, col scene.RGB, a float64)
  func (c *Canvas) Polygon(pts [][2]float64, col scene.RGB, a float64)
  func (c *Canvas) Glow(x, y, rx, ry float64, col scene.RGB, a float64) // additive, (1-d)^2 falloff
  type Mask struct{ Cols, Rows int; A []float32 } // per-cell opacity multiplier, row-major; A == nil means 1 everywhere
  func (c *Canvas) Export(dst []byte, m Mask) []byte // straight-alpha RGBA, len w*h*4, reusing dst's capacity
  // scene.go
  type Scene interface {
      scene.Scene               // Glyph returns 0 while Painting
      Paint(c *Canvas, b scene.Box)
      Painting() bool           // false while the scene hands off to glyphs
  }
  ```
- All coordinates are in **pixels**. Coverage is anti-aliased by distance: `cov = clamp(r + 0.5 - d, 0, 1)` per pixel centre. Use the spike's approach; Polygon uses the signed distance to the nearest edge.
- `Export` writes, for each pixel, `rgb = premul/alpha` and `alpha' = min(alpha,1) × MaxAlpha × mask(cell)`, in bytes. A pixel's cell is `(floor(x/cw), floor(y/ch))`.

- [ ] **Step 1: Write the failing tests**

```go
func TestCanvas_ResetSizes(t *testing.T) {
	var c Canvas
	c.Reset(10, 5, 8, 16)
	if w, h := c.Size(); w != 80 || h != 80 { t.Fatalf("size %d×%d", w, h) }
	c.Reset(-1, 3, 8, 16)
	if w, _ := c.Size(); w != 0 { t.Fatalf("negative cols: w=%d", w) }
}
func TestCanvas_DiscCoversCentreNotFar(t *testing.T) // alpha at centre of Disc(40,40,6) == 255*0.75±1; alpha at (60,40) == 0
func TestCanvas_ExportCapsAlpha(t *testing.T)        // Disc drawn 3 times at a=1: every exported alpha <= 192 (0.75*255 rounded)
func TestCanvas_ExportMaskClearsCells(t *testing.T)  // Mask{A: zero for cell (1,0)}: every pixel in that cell has alpha 0; cell (0,0) keeps its alpha
func TestCanvas_ExportMaskScales(t *testing.T)       // mask 0.5 on a cell: alpha there == round(255*0.75*0.5)±1
func TestCanvas_GlowAdds(t *testing.T)               // two Glows at a=0.3 give a higher centre alpha than one
func TestCanvas_LineAntiAliased(t *testing.T)        // horizontal Line r=0.5: a pixel straddling the edge has 0 < alpha < max
func TestCanvas_PolygonFillsInside(t *testing.T)     // triangle: centroid alpha == max; a point outside == 0
func TestCanvas_OffCanvasIgnored(t *testing.T)       // Disc at (-100,-100) and on an empty canvas: no panic, all zeros
```

- [ ] **Step 2: Run and confirm failure.** `go test ./internal/pixels/` should fail to compile (package missing).
- [ ] **Step 3: Implement `canvas.go` and `scene.go` with the interfaces above.**
- [ ] **Step 4: Run and confirm passing.** `go test ./internal/pixels/ -race` should pass.
- [ ] **Step 5: Commit.** `gofmt -w internal/pixels && git add internal/pixels && git commit -m "feat(pixels): RGBA canvas with anti-aliased shapes, glows and masked export"`

---

### Task 2: Kitty encoding, frames and placeholders

**Files:**
- Create: `internal/kitty/kitty.go`, `internal/kitty/placeholder.go`, `internal/kitty/diacritics.go`
- Test: `internal/kitty/kitty_test.go`, `internal/kitty/placeholder_test.go`

**Interfaces:**
- Produces:
  ```go
  package kitty
  const ImageID = 42
  const MaxPassthrough = 1 << 20
  var ErrTooLarge = errors.New("kitty: frame exceeds the tmux passthrough limit")
  type Placement struct{ Cols, Rows int; Virtual bool } // Virtual: U=1 (tmux); else z=-1,C=1
  func Transmit(dst *bytes.Buffer, pix []byte, w, h int, p Placement)
  func Delete(dst *bytes.Buffer)                        // ESC_Ga=d,d=I,i=42,q=2 ESC\
  func Frame(cmds []byte, tmux bool) ([]byte, error)
  func Placeholders(sb *strings.Builder, row, col, n int)
  var diacritics = []rune{0x0305, 0x030D, /* … 297 total */}
  ```
- **`Transmit`:**
  - compresses `pix` with zlib (`BestSpeed`) and base64-encodes it.
  - The first chunk's control data is `a=T,f=32,o=z,s=<w>,v=<h>,i=42,p=1,q=2,c=<Cols>,r=<Rows>`, plus `,z=-1,C=1` or `,U=1`, plus `,m=<0|1>`. Later chunks carry only `m=<0|1>`.
  - Use a package-level reusable zlib writer guarded by a mutex.
- **`Frame`:**
  - Not tmux: `ESC[?2026h` + `ESC7` + `ESC[H` + cmds + `ESC8` + `ESC[?2026l`.
  - tmux: `ESC P tmux;` + double-ESC(`ESC[?2026h` + cmds + `ESC[?2026l`) + `ESC \`.
  - Returns `ErrTooLarge`, and nil bytes, when the tmux result exceeds `MaxPassthrough`.
- **`Placeholders`:**
  - Writes `ESC[38;5;42m`, then n cells, then `ESC[39m`.
  - The first cell is U+10EEEE + `diacritics[row]` + `diacritics[col]`; the rest are bare U+10EEEE.
  - Any cell whose row or column index is ≥ `len(diacritics)` is written as a space. If the run starts beyond the table, all its cells are spaces. A run that crosses the column limit restarts nothing: cells past it are spaces.
- **`diacritics.go`:** generated from `https://raw.githubusercontent.com/kovidgoyal/kitty/master/gen/rowcolumn-diacritics.txt` (first field of every non-comment line). Credit the source in a comment.

- [ ] **Step 1: Write the failing tests**

```go
func TestTransmit_ChunksAndHeader(t *testing.T)        // 64×64 random pix (incompressible) → >1 chunk; first starts "\x1b_Ga=T,f=32,o=z,s=64,v=64,i=42,p=1,q=2,c=8,r=4,z=-1,C=1,m=1;"; last has "m=0"; each payload ≤4096; concat payloads base64-decode + zlib-inflate == pix
func TestTransmit_VirtualPlacement(t *testing.T)       // Virtual:true → header contains ",U=1," and not "z=-1"
func TestDelete(t *testing.T)                          // == "\x1b_Ga=d,d=I,i=42,q=2\x1b\\"
func TestFrame_Direct(t *testing.T)                    // == "\x1b[?2026h\x1b7\x1b[H" + cmds + "\x1b8\x1b[?2026l"
func TestFrame_TmuxSinglePassthrough(t *testing.T)     // starts "\x1bPtmux;", ends "\x1b\\" exactly once at the end; strings.Count(out, "\x1bPtmux;") == 1; un-doubling the middle yields "\x1b[?2026h"+cmds+"\x1b[?2026l"
func TestFrame_TmuxTooLarge(t *testing.T)              // cmds of 600 000 ESC bytes → ErrTooLarge (doubling pushes past 1 MiB)
func TestPlaceholders_Run(t *testing.T)                // row 2, col 3, n 4 → "\x1b[38;5;42m"+"\U0010EEEE"+string(diacritics[2])+string(diacritics[3])+"\U0010EEEE\U0010EEEE\U0010EEEE"+"\x1b[39m"; lipgloss.Width == 4
func TestPlaceholders_BeyondTableAreBlank(t *testing.T) // row 297 → 4 spaces between the SGRs; row 0, col 295, n 4 → 2 placeholders then 2 spaces; no panic
func TestDiacritics_Table(t *testing.T)                // len == 297; [0] == 0x0305; [1] == 0x030D
```

- [ ] **Step 2: Run and confirm failure.** `go test ./internal/kitty/` should fail to compile.
- [ ] **Step 3: Generate `diacritics.go`, then implement `kitty.go` and `placeholder.go`.**
- [ ] **Step 4: Run and confirm passing.** `go test ./internal/kitty/ -race` should pass.
- [ ] **Step 5: Commit.** `gofmt -w internal/kitty && git add internal/kitty && git commit -m "feat(kitty): graphics transmit, synced frames, tmux passthrough and placeholders"`

---

### Task 3: Support detection

**Files:**
- Create: `internal/kitty/detect.go`
- Test: `internal/kitty/detect_test.go`

**Interfaces:**
- Produces:
  ```go
  type Support struct{ OK, Tmux bool }
  // Detect reports whether kitty graphics can be shown. tmux runs a tmux
  // subcommand and returns its stdout; it is only called when TMUX is set.
  func Detect(getenv func(string) string, tmux func(args ...string) (string, error)) Support
  func RunTmux(args ...string) (string, error) // exec.Command("tmux", args...).Output()
  ```
- The tmux calls are exactly `tmux("list-clients", "-F", "#{client_termname}")` and `tmux("show", "-gv", "allow-passthrough")`. Trim whitespace. An empty client list or any error means unsupported. `Tmux` is true whenever `TMUX` is non-empty.

- [ ] **Step 1: Write the failing table test** `TestDetect`. Each case sets env and fake tmux outputs and asserts `Support`:
  - `TERM=xterm-kitty` → {true,false}
  - `TERM=xterm-ghostty` → {true,false}
  - `TERM_PROGRAM=ghostty` → {true,false}
  - `KITTY_WINDOW_ID=3` → {true,false}
  - `TERM=xterm-256color` → {false,false}
  - TMUX set, clients `"xterm-ghostty\n"`, passthrough `"on\n"` → {true,true}
  - TMUX set, passthrough `"all"` → {true,true}
  - TMUX set, passthrough `"off"` → {false,true}
  - TMUX set, clients `"xterm-ghostty\nxterm-256color\n"` → {false,true}
  - TMUX set, clients `""` → {false,true}
  - TMUX set, tmux returns an error → {false,true}
  - TMUX set with `TERM=xterm-kitty` but clients `"screen-256color"` → {false,true} (inside tmux, the outer clients decide)
- [ ] **Step 2: Run and confirm failure.** `go test ./internal/kitty/ -run TestDetect` should fail.
- [ ] **Step 3: Implement `detect.go`.**
- [ ] **Step 4: Run and confirm passing.** `go test ./internal/kitty/` should pass.
- [ ] **Step 5: Commit.** `gofmt -w internal/kitty && git add internal/kitty && git commit -m "feat(kitty): detect kitty/Ghostty support, including every attached tmux client"`

---

### Task 4: Sync writer takes graphics

**Files:**
- Modify: `internal/tui/syncwriter.go`
- Test: `internal/tui/syncwriter_test.go`

**Interfaces:**
- Produces:
  ```go
  // GraphicsWriter takes complete, self-synchronised graphics frames (kitty.Frame output).
  type GraphicsWriter interface{ WriteGraphics(p []byte) error }
  func (s *syncFile) WriteGraphics(p []byte) error // writes p as-is, under the same mutex as Write
  ```
- `syncFile` gains a `sync.Mutex` (keep it a pointer receiver; `NewSyncWriter` already returns `*syncFile`). `Write` takes the lock for its single `File.Write`. Existing `Write` and `WriteString` output is unchanged.

- [ ] **Step 1: Write the failing tests**

```go
func TestSyncWriter_GraphicsWrittenRaw(t *testing.T) // WriteGraphics([]byte("G")) → pipe reads exactly "G" (no extra sync bracket)
func TestSyncWriter_NoInterleave(t *testing.T)       // 2 goroutines × 200 iterations: Write("TEXT") and WriteGraphics("\x1b_G" + 3000×"x" + "\x1b\\"); read the pipe fully (reader goroutine); every "\x1b_G" is followed by exactly 3000 'x' then "\x1b\\"; run with -race
```

- [ ] **Step 2: Run and confirm failure.** `go test ./internal/tui/ -run SyncWriter -race` should fail.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and confirm passing.** `go test ./internal/tui/ -run SyncWriter -race` should pass.
- [ ] **Step 5: Commit.** `gofmt -w internal/tui && git add internal/tui/syncwriter*.go && git commit -m "feat(tui): sync writer serialises text flushes with raw graphics frames"`

---

### Task 5: Pixel Christmas art

**Files:**
- Create: `internal/pixel/eventart/eventart.go`, `internal/pixel/eventart/christmas.go`
- Test: `internal/pixel/eventart/eventart_test.go`

**Interfaces:**
- Consumes: `pixels.Canvas` (Task 1); `smootheventart "github.com/v4run/tcal/internal/smooth/eventart"` for `Region` and `Region.Touches`.
- Produces:
  ```go
  package eventart
  type Art interface {
      Resize(w, h int)                              // cells
      Step(dt time.Duration)
      SetTime(now time.Time, occ events.Occurrence)
      Bounds() smootheventart.Region                // cells
      Paint(c *pixels.Canvas, b scene.Box)          // paints nothing when Bounds().Touches(b) or Bounds is empty
  }
  func New(k events.Kind, rng *rand.Rand) Art // nil when k has no pixel art
  func Kinds() []events.Kind                  // sorted; today: [events.Christmas]
  ```
- **Christmas bounds:** identical to smooth: 13×8 cells in the bottom-right corner, one cell in from each edge. Empty when `w < 15` or `h < 10`.
- **Look (spec, "Christmas"):**
  - three stacked tiers as polygons, with slightly irregular edges (fixed jitter from rng at construction) and two-tone shading (pine `{70,145,85}`, darker `{50,110,65}`);
  - trunk `{135,95,60}`;
  - star `{240,205,95}` as a 5-point polygon with a Glow;
  - the 9 lights at the smooth `treeLights` cell positions, each a small Disc plus Glow;
  - colours cycle with smooth's `light(i)` rhythm: `lightCols`, `twinkleRate` 4.0, `twinkleChange` 1.5, `twinkleBlend` 0.4. Copy the constants; don't import the unexported ones.

- [ ] **Step 1: Write the failing tests**

```go
func TestNew_OnlyChristmas(t *testing.T)               // New(events.Christmas) != nil; New(events.Diwali) == nil; Kinds() == [Christmas]
func TestChristmas_BoundsMatchSmooth(t *testing.T)     // at 80×24 and 200×60, pixel Bounds() == smooth eventart.New(Christmas).Bounds()
func TestChristmas_PaintsOnlyInsideBounds(t *testing.T) // 80×24, cell 8×16; export with nil mask; every pixel with alpha>0 lies inside Bounds' pixel rect; at least 200 such pixels
func TestChristmas_HidesWholeWhenTouchingBox(t *testing.T) // box overlapping one corner cell of Bounds → zero pixels with alpha>0
func TestChristmas_LightsChangeOverTime(t *testing.T)  // export at t=0 and after Step(2*time.Second): pixel bytes differ inside the tree
func TestChristmas_TooSmallPaintsNothing(t *testing.T) // Resize(14, 24): Bounds() empty, no pixels
```

- [ ] **Step 2: Run and confirm failure.** `go test ./internal/pixel/eventart/` should fail to compile.
- [ ] **Step 3: Implement `eventart.go` (registry, `Kinds`) and `christmas.go`.**
- [ ] **Step 4: Run and confirm passing.** `go test ./internal/pixel/eventart/ -race` should pass.
- [ ] **Step 5: Commit.** `gofmt -w internal/pixel && git add internal/pixel/eventart && git commit -m "feat(pixel): Christmas tree art with glowing star and twinkling lights"`

---

### Task 6: Pixel seasons with smooth handoff

**Files:**
- Create: `internal/pixel/seasons/seasons.go`
- Test: `internal/pixel/seasons/seasons_test.go`

**Interfaces:**
- Consumes: `pixels.Canvas`, `pixels.Scene` (Task 1); `pixel/eventart.New` (Task 5); smooth `seasons.New`, `SeasonOf`, `Season` and its constants (`smoothseasons "github.com/v4run/tcal/internal/smooth/seasons"`).
- Produces:
  ```go
  package seasons
  type Scene struct{ /* … */ }      // implements pixels.Scene, scene.Stepper, scene.Clocked, scene.TrueColored
  func New(w, h int, rng *rand.Rand) *Scene
  func (s *Scene) EnableEvents(birthday *events.MonthDay)
  func (s *Scene) Season() smoothseasons.Season
  ```
- **Behaviour:**
  - The particle model (density `cellsPer`, speeds, sway and blink timings) mirrors smooth seasons, in cell units. `Paint` converts to pixels with `c.Cell()`.
  - **Shapes:**
    - snow: a soft Disc, radius 0.12–0.3 cells × cw, varying by depth (size, alpha and speed scale together), plus a faint Glow;
    - petals: a tilted Ellipse in `{230,160,190}`, angle following the tumble phase;
    - fireflies: a small Disc and Glow in `{230,220,120}`, brightness following smooth's `sin(π·glow/flyGlow)` envelope;
    - leaves: a two-tip Polygon in the autumn colours, rotating with the sway.
  - **Interval:** 33 ms. `Tick` calls `Step(33ms)`.
  - **Handoff:**
    - With events on, `SetTime` looks up `events.Active(now, birthday)`. If an event is active and `eventart.New(kind)` is nil, the scene **hands off**:
      - `Painting()` returns false;
      - `Glyph`, `RGB`, `Step` and `Resize` delegate to an internal smooth seasons scene (created lazily with `EnableEvents(birthday)`, forwarded `SetTime` and kept sized), so the output equals smooth seasons.
    - While painting, `Glyph` returns 0.
    - Christmas: `Painting()` is true, and `Paint` draws particles, then the art.

- [ ] **Step 1: Write the failing tests**

```go
func TestSeasons_EachSeasonPaints(t *testing.T)        // for months Jan, Apr, Jul, Oct at 80×24, cell 8×16: SetTime, Step(1s) in 33ms steps, Paint, Export → >0 lit pixels (summer: step 6s so fireflies blink)
func TestSeasons_SeasonFollowsShownMonth(t *testing.T) // Season() == SeasonOf(shown.Month()) for all 12 months
func TestSeasons_ChristmasPaintsArt(t *testing.T)      // events on, now = Dec 13 2026: Painting() true; lit pixels exist inside the Christmas Bounds rect
func TestSeasons_UnportedHolidayHandsOff(t *testing.T) // events on, now = a Diwali date from events.Occurrences(2026,nil): Painting() false; for every cell Glyph/RGB equal a smooth seasons.New with the same seed, EnableEvents, SetTime, and Steps
func TestSeasons_HandoffEndsWithHoliday(t *testing.T)  // SetTime(Diwali) then SetTime(an ordinary November day): Painting() true; Glyph(x,y) == 0 everywhere
func TestSeasons_EventsOffNeverHandsOff(t *testing.T)  // events off, Diwali date: Painting() true
func TestSeasons_ZeroSize(t *testing.T)                // New(0,0): Step, Paint on a 0×0 canvas: no panic
```

For the handoff-equality test, seed both with `rand.New(rand.NewPCG(1, 2))`. The pixel scene must give the inner smooth scene an rng derived the same way, or the test should compare against the inner scene directly. Pick one and note which in the test comment.

- [ ] **Step 2: Run and confirm failure.** `go test ./internal/pixel/seasons/` should fail to compile.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run and confirm passing.** `go test ./internal/pixel/seasons/ -race` should pass.
- [ ] **Step 5: Commit.** `gofmt -w internal/pixel && git add internal/pixel/seasons && git commit -m "feat(pixel): seasons particles in pixels, handing unported holidays to smooth"`

---

### Task 7: TUI pixel pipeline

**Files:**
- Create: `internal/tui/pixel.go`
- Modify:
  - `internal/tui/smooth.go`: `StylePixel`, and `Styles()` returns `classic, smooth, pixel`;
  - `internal/tui/background.go`: `newScene` style selection; overlay placeholder hook;
  - `internal/tui/model.go`: `bgTickMsg`, `WindowSizeMsg` and quit handling.
- Test: `internal/tui/pixel_test.go`

**Interfaces:**
- Consumes: Tasks 1–6.
- Produces:
  ```go
  const StylePixel = "pixel"
  type PixelOptions struct {
      PPC      int                         // pixels per cell column
      Tmux     bool
      CellSize func() (w, h float64)       // terminal cell size in pixels; (0,0) → assume 1:2
  }
  func (m Model) WithPixel(w GraphicsWriter, o PixelOptions) Model // call after WithBackground; no-op unless m.bg implements pixels.Scene
  ```
- **Registry.** `pixelBackgrounds = map[string]func(w, h int, rng *rand.Rand, o BackgroundOptions) scene.Scene{"seasons": …}`.
  - `newScene` with `o.Style == StylePixel` uses the pixel constructor if one exists, otherwise the smooth constructor, otherwise the classic one.
  - Smooth and classic selection are unchanged.
- **State.** `Model` gains `px *pixelState` (a pointer, shared across copies like `frameCache`), holding:
  - the writer and options;
  - the canvas;
  - the export buffer;
  - the last mask key;
  - `sent bool` (an image is on screen);
  - `skips int`.
- **Each `bgTickMsg`**, after stepping, when `px != nil` and `m.bg` is a `pixels.Scene`:
  1. If width or height is 0, do nothing.
  2. If `!Painting()`: if `sent`, write `kitty.Frame(Delete)` and clear `sent`. Return.
  3. Size the canvas: `Reset(cols, rows, PPC, PPC*ch/cw)` from `CellSize`, falling back to a 1:2 ratio.
  4. `Paint(canvas, box)`, where `box` is the calendar box (see below).
  5. Export with the mask.
  6. `Transmit` with `Placement{Cols, Rows, Virtual: Tmux}`, then `Frame`.
     - On `ErrTooLarge`: `skips++`. At **30** consecutive skips, replace `m.bg` with the smooth seasons scene (`newScene("seasons", …, Style: StyleSmooth)` plus `syncClock`), write a delete frame, and drop `px`.
     - Otherwise reset `skips`, write the frame, and set `sent`.
- **Box and mask.** Factor the box computation out of `overlay()` into `calendarBox(lines []string, w int) scene.Box` (unchanged behaviour) and reuse it.
  - The mask is 1 outside the box and 0 inside it.
  - Outside tmux with `behind > 0`, blank box cells are `behind/100`. Blank means the same test `behind()` uses: a space not inside a background or reverse run. Factor that scan out of `behind()` as `blankCells(seg string) []bool`, without changing `behind()`'s output.
  - Recompute the mask only when the calendar frame string, the size or `behind` changes.
- **Overlay.** When `m.px != nil`, `Tmux` is set and the scene is `Painting()`, `overlay()` writes `kitty.Placeholders` runs instead of `cells(…)` for margin segments:
  - whole rows outside the box: one run of `w` cells;
  - rows crossing the box: a run before the box and a run after it, with the second run's start column `b.X1`;
  - the box interior stays exactly as the calendar drew it, and `behind()` is not applied.
  - Outside tmux, the margins are spaces, because `Glyph` returns 0.
- **Quit.** In `handleKey`, for `q` and `ctrl+c`, when `px.sent`, write the delete frame before returning `tea.Quit`.
- **Resize.** `WindowSizeMsg` resizes the scene, as today. The canvas resizes on the next tick.

- [ ] **Step 1: Write the failing tests.** Use a fake `GraphicsWriter` that records frames, and a fixed `CellSize` returning (8, 16).

```go
func TestStyles_IncludesPixel(t *testing.T)               // Styles() == [classic smooth pixel]
func TestNewScene_PixelSeasonsIsPixelScene(t *testing.T)  // newScene("seasons", Style pixel) implements pixels.Scene
func TestNewScene_PixelFallsBackToSmooth(t *testing.T)    // newScene("rain", Style pixel) has the same type as with Style smooth; "life" the same as classic
func TestPixel_SendsOneFramePerStep(t *testing.T)         // seasons, Nov, 80×24: 3 bgTickMsgs → 3 frames, each starting "\x1b[?2026h\x1b7\x1b[H\x1b_Ga=T"
func TestPixel_TmuxFramesArePassthrough(t *testing.T)     // Tmux:true → each frame starts "\x1bPtmux;"; View() rows outside the box contain "\U0010EEEE"; lipgloss.Width of every View line == 80
func TestPixel_TmuxViewKeepsCalendar(t *testing.T)        // ansi.Strip of the box interior in View() equals the calendar frame's interior
func TestPixel_MaskClearsBox(t *testing.T)                // decode the last frame's pixels (inflate) → zero alpha in every box cell; behind 0
func TestPixel_BehindOnlyBlankCells(t *testing.T)         // behind 50, not tmux: box cells holding a digit have alpha 0; a blank box cell with lit pixels has alpha ≤ round(255*0.75*0.5)
func TestPixel_ZeroSizeSendsNothing(t *testing.T)         // state 0×0: bgTickMsg → no frames, no panic
func TestPixel_HandoffDeletesThenResumes(t *testing.T)    // events on; tick on Christmas date → frame; selectDate(Diwali) + tick → last frame contains "a=d,d=I,i=42"; View has braille glyphs; selectDate back to Dec 13 + tick → new a=T frame
func TestPixel_TooLargeFallsBackToSmooth(t *testing.T)    // Tmux:true, PPC 32, 300×100 with Winter: after ≤30 ticks the model's bg is smooth seasons (type check), last frame is a delete, later ticks send nothing
func TestPixel_QuitDeletesImage(t *testing.T)             // after one frame, KeyMsg "q" → last recorded frame contains "a=d,d=I,i=42"; same for ctrl+c
func TestPixel_FrameCost(t *testing.T)                    // seasons Winter, 200×60, PPC 8, cell 8×16: average of 30 ticks (step+paint+export+encode+frame) < 25ms; skip under -short and -race (reuse the race_on/off helpers)
func TestClassicAndSmooth_Unchanged(t *testing.T)         // existing golden tests already cover this; add: View() of a smooth seasons model with WithPixel NOT called equals the same model before this change's code paths (px == nil)
```

- [ ] **Step 2: Run and confirm failure.** `go test ./internal/tui/ -run 'Pixel|Styles_IncludesPixel|NewScene_Pixel'` should fail.
- [ ] **Step 3: Implement `pixel.go` and the edits above.** Keep `overlay()`'s non-pixel path byte-identical.
- [ ] **Step 4: Run and confirm passing.** `go test ./internal/tui/ -race` should pass, including the classic goldens. Then run `go test ./internal/tui/ -run TestPixel_FrameCost -v` without `-race`.
  - If FrameCost fails, add a worker goroutine in `pixel.go`. The tick hands a snapshot of the scene's paint to a single worker, which exports, encodes and writes. Drop a frame if the worker is still busy. Then re-run the test. Keep every other test unchanged.
- [ ] **Step 5: Commit.** `gofmt -w internal/tui && git add internal/tui && git commit -m "feat(tui): pixel background style drawn as kitty graphics, with tmux placeholders"`

---

### Task 8: CLI flags, detection and wiring

**Files:**
- Modify: `cmd/tcal/main.go`
- Create: `cmd/tcal/cellsize.go`
- Test: `cmd/tcal/main_test.go`, `cmd/tcal/initconfig_test.go`

**Interfaces:**
- Consumes: `kitty.Detect`, `kitty.RunTmux` (Task 3); `tui.StylePixel`, `Model.WithPixel`, `tui.PixelOptions`, `tui.NewSyncWriter(...).WriteGraphics` (Tasks 4, 7).
- Produces:
  - `--bg-ppc` int flag, default 8, usage `"pixels per cell column for --bg-style pixel (2-32)"`.
  - A `"bg-ppc"` validator (`parseBgPPC(s string) (int, error)`, error `invalid --bg-ppc %q (expected 2-32)`).
  - `runConfig` fields `bgPPC int` and `pixel tui.PixelOptions` (zero `PPC` when pixel is off).
  - `var detectKitty = func() kitty.Support { return kitty.Detect(getenv, kitty.RunTmux) }`, replaceable in tests.
  - `cellsize.go`: `func cellSize(f *os.File) func() (float64, float64)`, using `unix.IoctlGetWinsize(fd, unix.TIOCGWINSZ)`. It returns `Xpixel/Col` and `Ypixel/Row`, or (0, 0) when unavailable. It's called fresh on each invocation, so resizes are picked up.
- **Style resolution, in `configure`:**
  - When `bgStyle == pixel`, it stays pixel only if all of these hold: `detectKitty().OK`, `opts.Color`, `*bgColor`, and `--bg-palette` didn't parse to explicit ANSI (`palette.Parse` returns `auto == false` with `ANSI`). Otherwise `bgStyle = smooth`, in both `rc.bgStyle` and `bgOpts.Style`.
  - With pixel kept and the palette `auto`, set `bgPalette = palette.TrueColor`.
  - `rc.pixel = tui.PixelOptions{PPC: *bgPPC, Tmux: support.Tmux}`.
- **In `run`:**
  - Use the sync writer for smooth **and** pixel.
  - Run the terminal-background query for smooth and pixel.
  - When pixel: `model = model.WithPixel(sw, rc.pixel with CellSize: cellSize(os.Stdout))`, where `sw` is the same `*syncFile` passed to `tea.WithOutput`.
  - After `prog.Run` returns, if pixel, write a delete frame as a backstop (`kitty.Frame` of `kitty.Delete`, with the tmux flag).

- [ ] **Step 1: Write the failing tests**

```go
func TestConfigure_BgPPCDefault(t *testing.T)        // rc.bgPPC == 8
func TestConfigure_BgPPCRange(t *testing.T)          // "1" and "33" → error containing `--bg-ppc "1"`; "2" and "32" ok
func TestConfigure_BgPPCFromConfig(t *testing.T)     // config bg-ppc = 12 → 12; flag --bg-ppc 6 beats it
func TestConfigure_PixelKeptWhenSupported(t *testing.T)   // detectKitty → {OK:true}; --bg-style pixel → rc.bgStyle == "pixel"; COLORTERM unset + auto → rc.bgPalette == TrueColor
func TestConfigure_PixelFallsBack(t *testing.T)      // table: unsupported terminal; --no-color; NO_COLOR=1; --bg-color=false; --bg-palette ansi → rc.bgStyle == "smooth" and bgOpts.Style == "smooth" and rc.bgPalette equal to the same flags with --bg-style smooth
func TestConfigure_PixelTmuxFlag(t *testing.T)       // detectKitty → {OK:true,Tmux:true} → rc.pixel.Tmux
func TestInitConfig_WritesBgPPC(t *testing.T)        // template contains "bg-ppc = 8"
func TestConfigure_BgStyleListsPixel(t *testing.T)   // --bg-style nope → error mentions "classic|smooth|pixel"
```

- [ ] **Step 2: Run and confirm failure.** `go test ./cmd/tcal/` should fail.
- [ ] **Step 3: Implement** the flag, validator, resolution, `cellsize.go` and `run` wiring.
- [ ] **Step 4: Run and confirm passing.** `go test ./... -race` should pass. `go vet ./...` should be clean.
- [ ] **Step 5: Smoke test in a pseudo-terminal.**
  - Run: `go build -o /tmp/tcal-px ./cmd/tcal && (sleep 2; printf q) | TERM=xterm-ghostty script -q /dev/null /tmp/tcal-px --bg seasons --bg-style pixel > run.log`.
  - Expected: `grep -c $'\x1b_Ga=T' run.log` ≥ 30, and `grep -c 'a=d,d=I,i=42'` ≥ 1.
  - Inside tmux, expect `\x1bPtmux;` and placeholders instead.
  - Delete `run.log`.
- [ ] **Step 6: Commit.** `gofmt -w cmd/tcal && git add cmd/tcal go.mod go.sum && git commit -m "feat(cli): --bg-style pixel with --bg-ppc, kitty/Ghostty detection and fallback to smooth"`

---

### Task 9: README and the preview checkpoint

**Files:**
- Modify: `README.md`

- [ ] **Step 1: Update the README.** Document:
  - `--bg-style pixel` and when it falls back to smooth;
  - `--bg-ppc`;
  - supported terminals (kitty, Ghostty);
  - tmux needs `set -g allow-passthrough on`;
  - a client attaching from another terminal after start isn't detected;
  - `--bg-behind` doesn't apply inside tmux;
  - only Christmas has pixel holiday art so far;
  - add pixel lines to the smoke checklist.
- [ ] **Step 2: Commit.** `git add README.md && git commit -m "docs: pixel background style"`
- [ ] **Step 3: STOP for the user's preview.** Give the user these commands, then wait for sign-off before the final review:

```sh
go install ./cmd/tcal
tcal --bg seasons --bg-style pixel                                  # today: winter + Christmas
tcal --bg seasons --bg-style pixel --date 2026-04 --bg-time 2026-04-10   # spring
tcal --bg seasons --bg-style pixel --date 2026-07 --bg-time 2026-07-10T22:00 # summer
tcal --bg seasons --bg-style pixel --date 2026-10 --bg-time 2026-10-10   # autumn
tcal --bg seasons --bg-style pixel --bg-time 2026-11-08              # an unported holiday (Diwali 2026) → smooth
tcal --bg seasons --bg-style pixel --bg-ppc 4                        # lower resolution
tcal --bg seasons --bg-style pixel --bg-behind 40                    # blank-cell backdrop (outside tmux)
tmux display-popup -E -B -w 100% -h 100% "tcal --bg seasons --bg-style pixel"
```

Check them in Ghostty directly, in a tmux pane and in the `prefix t` popup. (Diwali 2026 is Nov 8 in `internal/events/dates.go`.)
