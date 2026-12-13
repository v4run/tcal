# Pixel Holidays Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pixel art for every remaining holiday: 12 in pixel seasons and 5 in pixel trees, so no holiday hands off to braille in pixel style.

**Architecture:**
- A shared pixel fireworks renderer (`internal/pixel/fx`) draws bursts from the smooth fireworks simulation, through a new read-only view.
- Seasons' arts go into `internal/pixel/eventart`, each matching its smooth counterpart's bounds and timings. They're covered by one table-driven shared test.
- Trees' holidays are drawn in `internal/pixel/trees` from the shared `treesim.Sim` state.
- At the end, a contact sheet of every holiday, then a stop for the user's preview.

**Tech Stack:** Go 1.26; `internal/pixels`, `internal/pixel/eventart`, `internal/pixel/seasons`, `internal/pixel/trees`, `internal/treesim`, `internal/smooth/eventart`.

**Spec:** `docs/superpowers/specs/2026-12-13-pixel-holidays-design.md` (builds on the pixel-backgrounds and pixel-trees specs)

## Global Constraints

- **Smooth and classic output stay byte-for-byte unchanged.** The goldens in `internal/smooth/trees/testdata` and `internal/tui/testdata/classic`, and every existing test, must pass. Changes to `internal/smooth/eventart` are **pure additions**, with no change to drawing or random draws.
- **Opacity:** exported alpha ≤ 0.75. Art must stay calm, no louder than its smooth version.
- **Light:**
  - flames, lanterns, candles, the pumpkin and bursts get a local glow of their own colour and tint nothing;
  - the street lamp's colour follows `sim.Glow()`.
- **Seasons arts:**
  - `Bounds()` equals the smooth art's at every size;
  - each hides whole when the region touches the box;
  - each copies smooth's constants and timings (with a comment naming the source) and may restructure its code;
  - Halloween has bats only.
- **Trees holidays** draw where `treesim` puts things, so pixel and smooth agree on positions and timing.
- **Frame budget:** under 25 ms per tick at 200×60, 8 px per cell, on every holiday. If a holiday is over budget, trim layers, particle counts or glow radii first, and report what was traded.
- **Previews:** render each art (80×24 and 100×30 with box `{X0:35,X1:65,Y0:4,Y1:20}`, cell 8×16, over #1e1e2e) to `/private/tmp/claude-501/s/312535005207/scratchpad/previews/holiday-<bg>-<kind>.png`, view them, and iterate. The helper isn't committed, except the Task 8 contact-sheet tool.
- **Formatting:** run `gofmt -w`.
- **Commit trailer:** `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **A holiday whose region doesn't fit** (a small terminal, or the box touching the region). Nothing is painted, with no partial art. *Test: Task 2, the shared `TestArts_HideWholeAndTooSmall` covers every kind.*
2. **Bursts at screen edges and in tiny sky patches** (trees' New Year sky patches can be 8×3 cells). No panic, and sparks stay inside the patch. *Test: Task 1, `TestFX_SmallPatch`.*
3. **The holiday changing mid-run** (the date cursor moves Diwali → Halloween → Christmas). The art swaps with no leftover pieces from the previous holiday. *Test: Task 7, `TestPixelTrees_HolidaySwitchClears`.*
4. **Birthday when no birthday is configured** (`EnableEvents(nil)`). It never shows, with no panic. *Test: Task 6, `TestSeasons_NoBirthdayConfigured`.*
5. **The heaviest holiday at a large size.** It stays within the frame budget. *Test: Task 8, frame-cost table across holidays.*

---

### Task 1: Fireworks view and pixel renderer

**Files:**
- Modify: `internal/smooth/eventart/fireworks.go` (additions only)
- Create: `internal/pixel/fx/fireworks.go`, `internal/pixel/fx/fireworks_test.go`
- Test: `internal/smooth/eventart/fireworks_test.go` (create or extend)

**Interfaces:**
- Produces in `internal/smooth/eventart`:
  ```go
  func NewFireworksColors(rng *rand.Rand, maxR float64, cols ...scene.RGB) *Fireworks
  type Burst struct{ X, Y, R, Spin float64; Col scene.RGB; Grow, Fade, Droop float64; Sparks int } // cells; Grow 0..1 expansion; Fade 0..1; Droop in rows
  func (f *Fireworks) Bursts() []Burst
  ```
  The fields are whatever `draw` reads. The builder confirms the exact set from `draw`, and may export palette values (`DiwaliCols`, `NewYearCols`) and rates as pure additions.
- Produces in `internal/pixel/fx`:
  ```go
  func Fireworks(c *pixels.Canvas, bs []eventart.Burst, ox, oy float64) // ox, oy: the patch's top-left in cells
  ```
  Sparks follow `draw`'s geometry: the spin, the spark angles, the droop and the golden-ratio fade order. Each is a bright disc with a short trail toward the centre and a soft glow; a young burst gets a flash at its centre.

- [ ] **Step 1: Write the failing tests.**
  - `TestBursts_Lifecycle`: step with rate 1000 until one burst exists. Grow then rises to 1, Fade rises to 1, and the burst is removed.
  - `TestBursts_NoDrawChange`: the existing smooth eventart and trees goldens pass. Run them as part of the suite.
  - `TestFX_PaintsWithinRadius`: one burst painted on a canvas lights pixels only within (R+1) cells of its centre.
  - `TestFX_SmallPatch`: an 8×3 patch with maxR 1 has no panic, and all lit pixels are inside the patch's pixel rect.
- [ ] **Step 2: Run, confirm failure, implement, and pass.** `go test ./internal/smooth/... ./internal/pixel/fx ./internal/tui -race`.
- [ ] **Step 3: Commit.** `git commit -m "feat(pixel): shared fireworks renderer over the smooth burst simulation"`

---

### Task 2: Shared art test, plus Diwali and New Year (seasons)

**Files:**
- Modify: `internal/pixel/eventart/eventart_test.go` (turn the Christmas-specific checks into a table over `Kinds()`)
- Create: `internal/pixel/eventart/diwali.go`, `newyear.go`

**Interfaces:**
- Consumes: Task 1 (`fx.Fireworks`, `eventart.NewFireworksColors`).
- Produces: `eventart.New(events.Diwali|events.NewYear, rng)` non-nil.
- **The shared test.** For each `k` in `Kinds()`, at 80×24 and 200×60:
  - `TestArts_BoundsMatchSmooth`: `Bounds()` equals smooth `eventart.New(k).Bounds()`;
  - `TestArts_PaintsOnlyInsideBounds`: after `SetTime` (a date inside k's 2026 occurrence; birthday uses `MonthDay{6,1}`) and 3 s of steps, some pixels are lit and all lit pixels are inside Bounds;
  - `TestArts_HideWholeAndTooSmall`: a box touching one corner cell paints nothing, and a 10×5 screen paints nothing;
  - `TestArts_Animates`: the exports at t and t+2 s differ.
- **Diwali:** diyas as clay bowls with a rim highlight; teardrop flames flickering in shape, each with a glow; bursts via `fx`.
- **New Year:** a band of bursts.

- [ ] **Step 1: Convert the tests and run them.** Christmas must pass the table.
- [ ] **Step 2: Add Diwali and New Year, view the previews, and run** `go test ./internal/pixel/eventart -race`.
- [ ] **Step 3: Commit.** `git commit -m "feat(pixel): Diwali and New Year art for seasons, with a shared art test"`

---

### Task 3: Onam, Halloween, Birthday (seasons)

**Files:** Create `internal/pixel/eventart/onam.go`, `halloween.go`, `birthday.go`

- **Onam:** rings of soft petal shapes in smooth's ring colours, with the ring count growing by day as smooth does (`SetTime` with the occurrence).
- **Halloween:** a round, ribbed jack-o'-lantern with a carved face light and glow; 1–2 bats with webbed wings beating, flying as smooth's bats do.
- **Birthday:** a layered cake with icing; candles with glowing flickering flames; confetti as tumbling small rectangles.
- [ ] **Step 1: Implement against the shared table** (it covers these kinds automatically). Add `TestOnam_RingsGrowByDay`: day 1 has fewer lit ring pixels than the last day.
- [ ] **Step 2: Previews, then `go test ./internal/pixel/eventart -race`.**
- [ ] **Step 3: Commit.** `git commit -m "feat(pixel): Onam, Halloween and birthday art for seasons"`

---

### Task 4: Vishu, Eid, Lunar New Year (seasons)

**Files:** Create `internal/pixel/eventart/vishu.go`, `eid.go`, `lunarnewyear.go`

- **Vishu:** a brass nilavilakku with a gradient body and glowing flames; hanging clusters of golden konna blossoms.
- **Eid:** a soft-edged crescent with a faint glow; brass lanterns with warm light.
- **Lunar New Year:** red lanterns with gold tassels, swaying, with a warm glow.
- [ ] **Step 1: Implement against the shared table; previews.**
- [ ] **Step 2: `go test ./internal/pixel/eventart -race`.**
- [ ] **Step 3: Commit.** `git commit -m "feat(pixel): Vishu, Eid and Lunar New Year art for seasons"`

---

### Task 5: Holi, Sankranti, Independence Day, Valentine's (seasons)

**Files:** Create `internal/pixel/eventart/holi.go`, `sankranti.go`, `independence.go`, `valentines.go`

- **Holi:** soft, overlapping, low-alpha colour clouds that puff out, hang and fade. Watch the cost: few large `Glow`s rather than many discs.
- **Sankranti:** diamond kites (polygon, cross spar, rippling tail, string) bobbing as smooth's do.
- **Independence Day:** a pole and a three-band cloth with the wheel, rippling with smooth's wave and subtle fold shading.
- **Valentine's:** soft heart shapes rising and swaying, fading as they rise.
- [ ] **Step 1: Implement against the shared table; previews.** Then `TestKinds_All13`: `len(Kinds()) == 13`, and it equals smooth `eventart.Kinds()`.
- [ ] **Step 2: `go test ./internal/pixel/eventart -race`.**
- [ ] **Step 3: Commit.** `git commit -m "feat(pixel): Holi, Sankranti, Independence Day and Valentine's art for seasons"`

---

### Task 6: Pixel seasons paints every holiday

**Files:** Modify `internal/pixel/seasons/seasons_test.go` (and `seasons.go` only if needed)

- [ ] **Step 1: Write the tests**
  ```go
  func TestSeasons_EveryHolidayPaints(t *testing.T)    // for each kind in smooth eventart.Kinds(): events on (birthday MonthDay{6,1}), a date inside its 2026 occurrence: Painting() true and lit pixels inside that art's Bounds
  func TestSeasons_NoBirthdayConfigured(t *testing.T)  // EnableEvents(nil), date 2026-06-01: Painting() true, no birthday art (no lit pixels in birthday Bounds beyond particles' share — compare with events off)
  ```
- [ ] **Step 2: Run, fix anything, then `go test ./internal/pixel/... -race`.**
- [ ] **Step 3: Commit.** `git commit -m "test(pixel): seasons paints every holiday in pixels"`

---

### Task 7: Trees holidays in pixels

**Files:**
- Create: `internal/pixel/trees/holidays.go`
- Modify: `internal/pixel/trees/trees.go`
- Test: `internal/pixel/trees/holidays_test.go`

**Interfaces:**
- Consumes: `sim.Diyas()`, `Pookalam()`, `Pumpkin()`, `Spiders(i, t)`, `Birthday()`, `Sky()`, `Festoon()`, `Glow()`, `Bird()`, `Look()`; `fx.Fireworks`; and, for cross-checking, the smooth trees braille renderer.
- **Holidays:**
  - **Diwali:** diyas at `Diyas()` (clay bowls with flickering flames and glows).
  - **Onam:** the pookalam (petal rings; growth from `Pookalam()`) at smooth's position; falling leaves drawn as petals.
  - **New Year:** the festoon (New Year bulbs, no star) and fireworks in `Sky()` patches.
  - **Halloween:**
    - the pumpkin at `Pumpkin()` with its light;
    - spiders on silk at `Spiders`;
    - the bird drawn as a bat following smooth `batDots` poses: wings beating in flight, hanging upside down when perched;
    - the lamp green, via `Glow()`.
  - **Birthday:** balloons on strings and the cake from `Birthday()`.
- `Painting()` becomes true on every holiday. Keep the handoff path for unknown kinds.

- [ ] **Step 1: Write the failing tests**
  ```go
  func TestPixelTrees_EveryHolidayPaints(t *testing.T)     // each of the 6 holidays at 100×30 with the box: Painting() true, lit pixels
  func TestPixelTrees_HolidayMatchesSmoothCells(t *testing.T) // each holiday: a braille renderer (NewFrom) on the same Sim; every cell where braille draws a holiday-specific colour (diya/flame, pookalam rings, pumpkin, spider, balloon/cake, firework, bat colours) has lit pixels in pixel export
  func TestPixelTrees_HalloweenBat(t *testing.T)           // Halloween: pixels at the bird's position are in BirdColor() (the bat colour)
  func TestPixelTrees_HolidaySwitchClears(t *testing.T)     // Diwali → Halloween → Christmas via SetTime: no diya pixels at Diyas() positions after leaving Diwali; no pumpkin after leaving Halloween
  ```
- [ ] **Step 2: Run, confirm failure, implement; previews `holiday-trees-<kind>.png`; then `go test ./internal/pixel/trees -race`.** Goldens must be unchanged.
- [ ] **Step 3: Commit.** `git commit -m "feat(pixel): every trees holiday in pixels"`

---

### Task 8: Frame cost, contact sheet, README, and the preview stop

**Files:**
- Modify: `internal/tui/pixel_test.go`, `README.md`
- Create: `internal/tui/contactsheet_test.go`

- [ ] **Step 1: Add `TestPixel_HolidayFrameCost`.** For each background (seasons, trees) and each holiday, at 200×60, PPC 8: the average tick is under 25 ms. Skip under `-short` and `-race`, and log every number. If any is over budget, trim that art per the Global Constraints and re-run.
- [ ] **Step 2: Add `TestContactSheet`.** It's skipped unless `TCAL_CONTACT_SHEET=<dir>` is set. For each background and each holiday (plus each season on an ordinary day), it renders 100×30 with the box, cell 8×16, composited over #1e1e2e with the box outlined, after 3 s of steps, to `<dir>/<bg>-<name>.png`.
- [ ] **Step 3: Update the README.** Every holiday now has pixel art in seasons and trees; remove the "other holidays show smooth" wording.
- [ ] **Step 4: Run.** `go test ./... -race`, `go vet ./...`, then `go test ./internal/tui -run HolidayFrameCost -v`. All should pass.
- [ ] **Step 5: Commit.** `git commit -m "feat(pixel): holiday frame-cost checks, contact sheet, README"`
- [ ] **Step 6: STOP for the user's preview (the controller does this step).**
  - Generate the sheet with `TCAL_CONTACT_SHEET=<scratchpad>/sheet go test ./internal/tui -run TestContactSheet`.
  - Publish one private page showing every image, labelled and grouped by background.
  - Rebuild the preview binary and give `--bg-time` commands for each holiday.
  - Wait for sign-off before the final whole-branch review covering all three plans.
