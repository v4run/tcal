# Pixel Trees Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A pixel version of the trees background, with lamp light and Christmas lights. It sits on a trees simulation extracted from the braille scene, so both renderers move identically.

**Architecture:**
1. Pin smooth trees' exact output with golden frames.
2. Move all trees state and stepping into `internal/treesim`, unchanged. `internal/smooth/trees` becomes a braille renderer over a `*treesim.Sim`.
3. Add `internal/pixel/trees`: a pixel renderer over the same `Sim`, with lamp light and Christmas art. It hands non-Christmas holidays to a braille renderer built around the same `Sim`.
4. In the TUI, register `"trees"` as a pixel background, and make the oversize fallback continue the same scene.

**Tech Stack:** Go 1.26; the existing `internal/pixels`, `internal/kitty` and `internal/tui` pixel pipeline from the pixel-backgrounds plan.

**Spec:** `docs/superpowers/specs/2026-12-13-pixel-trees-design.md` (builds on `docs/superpowers/specs/2026-12-13-pixel-backgrounds-design.md`)

## Global Constraints

- **Smooth and classic trees output stays byte-for-byte unchanged.** The goldens from Task 1, `internal/tui/testdata/classic/trees.golden` and every existing test must pass untouched after every task.
- **Randomness order is preserved exactly.** Drawing never uses the random number generator; it uses `hash`.
- **Smooth trees' public API is kept:** `New(w, h, rng)`, `Celebrates`, `(*Scene).EnableEvents/Event/Resize/Step/Tick/Interval/SetTime/Glyph/RGB/Color`.
- **Simulation coordinates stay in dots:** 2 per column, 4 per row. The ground is the dot row `h*4-2`.
- **Opacity cap:** exported alpha ≤ 0.75 (`pixels.MaxAlpha`). Light is part of the image, under the cap and the box mask.
- **Lamp light:** quadratic falloff to a radius of **12 cells** (tunable at the checkpoint). Its brightness follows the simulation's `Flicker()`. There's a pool on the ground under the lamp. Christmas bulbs glow only around themselves and tint nothing.
- **Holidays in pixel trees:** Christmas paints. New Year, Diwali, Onam, Halloween and birthday hand off to a braille renderer on the **same** `Sim`, with no re-seed.
- **Frame budget:** under 25 ms per tick at 200×60, 8 px per cell, on the TUI frame-cost test.
- **Formatting:** run `gofmt -w` on changed files.
- **Commit trailer:** `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **The box arriving after the first steps** (the TUI learns it during the first View). The pixel scene refits exactly as smooth does, and a later empty box (cells behind the calendar) never refits. *Test: Task 4, `TestPixelTrees_BoxRefitMatchesSmooth`.*
2. **A narrow margin with only one tree, or none** (margin < 12 columns). There's no panic, the festoon is skipped (it needs two trees), and the light still works if the lamp fits. *Test: Task 5, `TestPixelTrees_OneTreeNoFestoon`.*
3. **No room below the calendar for the lamp.** There's no glow and no pool. *Test: Task 5, `TestPixelTrees_NoLampNoLight`.*
4. **Handoff repeated: Christmas, Diwali, Christmas, Diwali.** Limbs are unchanged throughout, and each Diwali stretch shows braille glyphs equal to smooth's. *Test: Task 4, `TestPixelTrees_HandoffKeepsSim`.*
5. **Season change while handing off** (the date cursor moves across months on a holiday). There's no stale render and no panic. *Test: Task 4, `TestPixelTrees_SeasonChangeDuringHandoff`.*

---

## File Structure

| File | Responsibility |
|---|---|
| `internal/smooth/trees/golden_test.go`, `testdata/*.golden` (create) | characterisation frames |
| `internal/treesim/sim.go`, `park.go`, `bird.go`, `events.go`, `hash.go` (create) | state, stepping, read-only accessors |
| `internal/treesim/*_test.go` (create, moved where they test state) | simulation tests |
| `internal/smooth/trees/trees.go`, `bird.go`, `events.go` (modify) | the braille renderer over `*treesim.Sim`, plus `NewFrom` |
| `internal/pixels/scene.go` (modify) | `Fallbacker` interface |
| `internal/pixel/seasons/seasons.go` (modify) | implements `Fallbacker` |
| `internal/pixel/trees/trees.go`, `light.go`, `christmas.go` (create) | the pixel renderer, light, Christmas |
| `internal/tui/pixel.go` (modify) | registry entry, fallback through `Fallbacker` |
| `README.md` (modify) | trees has a pixel version |

---

### Task 1: Characterisation goldens for smooth trees

**Files:**
- Create: `internal/smooth/trees/golden_test.go`, `internal/smooth/trees/testdata/*.golden`

**Interfaces:**
- Produces: `func frameDump(s *Scene) string`, a test helper. One line per row; each cell is `glyph` plus `#rrggbb` when non-empty, or `.` when empty. Later tasks rely on these golden files staying identical.

- [ ] **Step 1: Write `TestGolden_Smooth`.** It's table-driven. For each case:
  1. `New(w, h, rand.New(rand.NewPCG(1, 2)))`;
  2. `EnableEvents(&events.MonthDay{Month: 6, Day: 1})` when the case is a holiday case;
  3. `SetTime(now, now)`;
  4. `Glyph(0, 0, box)`;
  5. 300 calls to `Step(33*time.Millisecond)` (about 10 s, so a gust, falling leaves and a bird flight happen);
  6. one more `Glyph(0, 0, box)`;
  7. `golden.Assert(t, "testdata/<name>.golden", frameDump(s))`.

  **Cases:**
  - sizes **100×30 with box `{X0:35, X1:65, Y0:4, Y1:20}`** and **80×24 with an empty box `{Y0:-1, Y1:-1}`**;
  - for 100×30: one date per season (2026-01-15, 2026-04-15, 2026-07-15, 2026-10-15) with events off, plus every holiday with events on: Christmas, New Year, Diwali, Onam and Halloween (use the `during` helper from `events_test.go`), and the birthday (2026-06-01T12:00);
  - for 80×24: winter and autumn only.
  - Also assert the dump has at least one non-`.` cell, so the test can't pass vacuously.
- [ ] **Step 2: Generate.** Run `go test ./internal/smooth/trees -run TestGolden_Smooth -update`, then `go test ./internal/smooth/trees -run TestGolden_Smooth -count=2`. It should pass twice, which shows it's deterministic.
- [ ] **Step 3: Confirm the test can fail.** Temporarily change `flakeSpeed` to 5.1. The winter golden should fail. Revert.
- [ ] **Step 4: Commit.** `git add internal/smooth/trees && git commit -m "test(trees): golden frames pinning smooth trees output"`

---

### Task 2: Extract `internal/treesim`; smooth trees becomes a renderer

**Files:**
- Create: `internal/treesim/{sim.go,park.go,bird.go,events.go,hash.go}`, plus tests for any state-only checks moved with the code
- Modify: `internal/smooth/trees/{trees.go,bird.go,events.go}`

**Interfaces:**
- Consumes: the Task 1 goldens, which must stay identical.
- Produces, in package `treesim` (dots units throughout):
  ```go
  type Sim struct{ /* all state formerly on trees.Scene except the dots canvas and birdCells */ }
  func New(w, h int, rng *rand.Rand) *Sim
  func Celebrates(k events.Kind) bool
  func (s *Sim) EnableEvents(birthday *events.MonthDay)
  func (s *Sim) Event() (events.Kind, bool)
  func (s *Sim) Celebrating(k events.Kind) bool
  func (s *Sim) Resize(w, h int)
  func (s *Sim) Step(dt time.Duration)
  func (s *Sim) SetTime(now, shown time.Time) (changed bool) // true when season/event changed (renderers re-render)
  func (s *Sim) SetBox(b scene.Box) (refit bool)               // today's Glyph refit rule: refit when b != box && (b.Y0 != -1 || !boxSet)
  func (s *Sim) Size() (w, h int)
  func (s *Sim) Time() float64                                 // seconds
  func (s *Sim) Season() seasons.Season
  func (s *Sim) Ground() float64                               // h*4-2
  func (s *Sim) Look() Look
  type Look struct{ Crown []scene.RGB; Fill float64; Accent scene.RGB; AccentP float64; Fall []scene.RGB; Ground scene.RGB; Bare, Snow bool }
  func (s *Sim) Trees() []Tree
  type Tree struct{ BaseX, Height, Phase float64; Seed int; Limbs []Limb; Tips []Tip }
  type Limb struct{ X0, Y0, X1, Y1, Width float64 }          // tree-local, y up from the foot
  type Tip struct{ X, Y, R float64 }
  func (s *Sim) Placer(t Tree) func(x, y float64) (float64, float64) // tree-local → screen dots, with sway
  func (s *Sim) Leaves() []Leaf                               // falling and resting
  func (s *Sim) Carpet() []Leaf
  func (s *Sim) Flakes() []Leaf
  type Leaf struct{ X, Y, Phase float64; Col scene.RGB; Rest float64 } // Rest < 0 while falling
  const RestTime, FadeTime = 8.0, 3.0
  func (s *Sim) Park() Park
  type Park struct{ BenchX, BenchY float64; Bench bool; LampX, LampTop float64; Lamp bool }
  func (s *Sim) Flicker() float64
  func (s *Sim) Glow() scene.RGB
  func (s *Sim) Bird() (Bird, bool)
  type Bird struct{ X, Y, Dir, Flap, Peck float64; Flying bool }
  func (s *Sim) BirdColor() scene.RGB
  func (s *Sim) Twinkle(i int) float64
  func (s *Sim) Strands(t Tree) []Tip       // the lowest twig of each of the 7 slices (nil slices skipped), in today's order
  func (s *Sim) Star(t Tree) Tip            // the highest twig
  func (s *Sim) Festoon() [][2]float64      // anchor points in screen dots, in today's order; nil when not drawn
  func (s *Sim) Sky() []SkyFire             // New Year fireworks patches (braille only)
  type SkyFire struct{ X0, Y0 int; FW *eventart.Fireworks }
  func Hash(a, b, c int) float64
  ```
  Plus any further read-only accessors the braille renderer needs (spiders, pumpkin, diyas, pookalam, birthday) so its drawing moves unchanged. Name them `Xxx()` in the same style.
- Produces, in package `trees` (smooth):
  ```go
  func NewFrom(sim *treesim.Sim) *Scene // a braille renderer over an existing Sim; it does not step it, the owner does
  func (s *Scene) Sim() *treesim.Sim
  ```
  `New` keeps its signature and builds a `Sim` that it owns and steps. A `Scene` from `NewFrom` doesn't step or `SetTime` its `Sim` in `Step` and `SetTime`; it only re-renders. *(The pixel scene owns stepping.)* Add `func (s *Scene) Render()`, which re-renders the canvas from the `Sim` and is used by `NewFrom` scenes.

- [ ] **Step 1: Move the code.**
  - Move state, stepping, layout, park and flicker, bird stepping, event state and `hash` into `treesim`, renaming fields to exported accessors as above.
  - Keep the braille drawing (`render`, `drawPark`, `drawTreeEvent`, `drawLights` drawing, `drawSpiders`, `drawPumpkin`, `drawFestoon` drawing, `drawFireworks`, `drawDiyas`, `drawPookalam`, `drawBirthday`, `birdDots`, `batDots`, `birdCells`, `benchArt`, `dot`, `line`) in `trees`, reading the `Sim`.
  - The existing `events_test.go` stays in `trees`, adapted only in how it reaches state.
  - Keep the random draw order identical.
- [ ] **Step 2: Run the goldens.** `go test ./internal/smooth/trees ./internal/tui -count=1` should pass. Every Task 1 golden and `classic/trees.golden` must be unchanged. If any differs, the random order or a drawing changed; fix it before going on.
- [ ] **Step 3: Write the `treesim` tests**
  ```go
  func TestSim_DeterministicFromSeed(t *testing.T)       // two Sims, same seed and inputs, 300 steps: Trees(), Leaves(), Bird() deep-equal
  func TestSim_SetBoxRefitRule(t *testing.T)             // first empty box refits; a real box refits; a later empty box does not
  func TestSim_ParkFits(t *testing.T)                    // 100×30 box Y1=20: Bench true; box Y1=27: Bench false
  func TestSim_FestoonNeedsTwoTrees(t *testing.T)        // Christmas, box leaving one margin < 12 cols: Festoon() == nil
  ```
  Also add `TestNewFrom_SharesSim`: `NewFrom(sim)` glyphs equal `New`'s for the same seed and inputs, when the owner steps the `Sim` and calls `Render`.
- [ ] **Step 4: Run.** `go test ./... -race` should pass.
- [ ] **Step 5: Commit.** `gofmt -w internal/treesim internal/smooth/trees && git add internal/treesim internal/smooth/trees && git commit -m "refactor(trees): extract the trees simulation into treesim; smooth trees renders it"`

---

### Task 3: Fallback that continues the same scene

**Files:**
- Modify: `internal/pixels/scene.go`, `internal/pixel/seasons/seasons.go`, `internal/tui/pixel.go`
- Test: `internal/pixel/seasons/seasons_test.go`, `internal/tui/pixel_test.go`

**Interfaces:**
- Produces:
  ```go
  // pixels
  type Fallbacker interface{ Smooth() scene.Scene } // a smooth scene continuing this scene's state
  // pixel seasons: (*Scene).Smooth() scene.Scene — its inner smooth seasons scene (created if nil, with events/birthday, sized and SetTime'd to the last values)
  ```
- **TUI.** `pixelFallback` uses `m.bg.(pixels.Fallbacker).Smooth()` when available. Otherwise it uses `newScene(<resolved name>, …, Style: StyleSmooth)`, where the resolved name is stored on the model when `WithBackground` picks it; this replaces the hardcoded `"seasons"`. It then calls `syncClock`.

- [ ] **Step 1: Write the failing tests.**
  - `TestSeasons_SmoothContinuesState`: after Diwali, `Smooth()` is the same pointer as the handoff inner scene. On an ordinary day it's a smooth seasons scene with the same season.
  - Update `TestPixel_TooLargeFallsBackToSmooth` to also assert that the new bg is the object `Smooth()` returned.
- [ ] **Step 2: Run, confirm failure, implement, then run `go test ./internal/... -race`.** It should pass.
- [ ] **Step 3: Commit.** `git commit -m "feat(pixel): oversize fallback continues the same scene via pixels.Fallbacker"`

---

### Task 4: Pixel trees scene (shapes, motion, handoff)

**Files:**
- Create: `internal/pixel/trees/trees.go`
- Modify: `internal/smooth/trees/trees.go` (add `Own()`)
- Test: `internal/pixel/trees/trees_test.go`

**Interfaces:**
- Consumes: `treesim` (Task 2), smooth `trees.NewFrom` and `Render` (Task 2), `pixels.Canvas`, `pixels.Scene` and `pixels.Fallbacker` (Task 3).
- Produces:
  ```go
  package trees // import as pixeltrees
  type Scene struct{ /* sim *treesim.Sim; braille *smoothtrees.Scene (NewFrom(sim)); … */ }
  func New(w, h int, rng *rand.Rand) *Scene
  func (s *Scene) EnableEvents(birthday *events.MonthDay)
  // implements pixels.Scene, pixels.Fallbacker, scene.Stepper, scene.Clocked, scene.TrueColored
  ```
- **Behaviour:**
  - `Step` steps the `Sim` once. While handing off, it also calls `braille.Render()`.
  - `SetTime` forwards to the `Sim`.
  - `Resize` forwards to the `Sim`, and to the braille renderer's canvas.
  - `Painting()` is false while `Celebrating` any of New Year, Diwali, Onam, Halloween or birthday.
  - `Glyph` returns 0 while painting. While handing off it calls `sim.SetBox(b)` (re-rendering if it refits) and returns the braille glyph.
  - `RGB` comes from the braille renderer.
  - `Smooth()` returns the braille renderer, which from then on must step the `Sim` itself. Give it a way to become the owner, for example `(*smoothtrees.Scene).Own()`, and document it.
  - `Paint(c, b)`:
    1. `sim.SetBox(b)`;
    2. convert dots to pixels with `px = dotX * cw / 2` and `py = dotY * ch / 4`;
    3. draw the ground band, the carpet, then the trees: limbs as `Line` at `Width` dots (converted), and crowns as soft `Disc`/`Ellipse` leaves per tip, positioned and coloured by `treesim.Hash(t.Seed, i, j)` with spring accent; winter is bare with a snow line on thin limbs (`Width < 3`);
    4. then the bench (slats and legs as shapes, snow line in winter), the lamp (pole, cap and glass coloured `Glow()` scaled by `Flicker()`; snow cap in winter), the flakes (soft discs), the falling leaves and petals (leaf polygons or ellipses rotating with `Phase`; resting ones fade over `RestTime`/`FadeTime`), and the bird (body ellipse, head disc, tail and wing lines posed from `Bird()`, with wing beat from `Flap` and a lowered head while `Peck > 0`).
  - No light or Christmas yet (Task 5).
  - Render previews (80×24 and 100×30, cell 8×16, over #1e1e2e) for each season to `/private/tmp/claude-501/s/312535005207/scratchpad/previews/trees-<season>.png` with a helper that isn't committed, and look at them.

- [ ] **Step 1: Write the failing tests**
  ```go
  func TestPixelTrees_EachSeasonPaints(t *testing.T)          // 4 seasons at 100×30 with the Task-1 box: after 60 steps, Export has lit pixels in both margins
  func TestPixelTrees_BoxRefitMatchesSmooth(t *testing.T)     // same seed: pixel Paint(c, box) then later Paint(c, emptyBox) leaves sim.Trees() equal to a smooth trees.New fed Glyph(box) then Glyph(empty)
  func TestPixelTrees_MotionMatchesSmooth(t *testing.T)       // same seed/inputs/steps: pixel sim's Leaves(), Bird(), Flakes() deep-equal smooth Scene.Sim()'s
  func TestPixelTrees_HandoffKeepsSim(t *testing.T)           // Christmas→Diwali→Christmas→Diwali: Trees() deep-equal throughout; on Diwali Painting()==false and every Glyph/RGB equals a smooth trees scene built with the same seed and fed the same inputs
  func TestPixelTrees_SeasonChangeDuringHandoff(t *testing.T) // Diwali, then SetTime(now Diwali, shown January): no panic; Glyph shows winter (no crown colours present)
  func TestPixelTrees_SmoothContinues(t *testing.T)           // Smooth() returns the braille renderer; stepping it advances the same Sim (Time() increases)
  func TestPixelTrees_ZeroSize(t *testing.T)                  // New(0,0): Step, Paint on an empty canvas: no panic
  ```
- [ ] **Step 2: Run, confirm failure, implement, and iterate on the previews.** Then `go test ./internal/pixel/trees -race` should pass.
- [ ] **Step 3: Commit.** `git commit -m "feat(pixel): trees in pixels over the shared simulation, handing holidays to smooth"`

---

### Task 5: Lamp light and Christmas

**Files:**
- Create: `internal/pixel/trees/light.go`, `internal/pixel/trees/christmas.go`
- Test: `internal/pixel/trees/light_test.go`

**Interfaces:**
- Consumes: Task 4 scene; `sim.Park()`, `Flicker()`, `Glow()`, `Strands`, `Star`, `Festoon`, `Twinkle`.
- **Light.** `func (s *Scene) lightAt(x, y float64) float64` gives the lamp's light at a pixel, 0..1. It's `flicker·(1−d/R)²` within `R = 12 cells` (in pixels, horizontal cells × cw, with `d` measured in pixel space), and 0 with no lamp.
  - Everything drawn in Task 4 except the ground band and limbs blends toward `Glow()` by `lightAt·0.7`, and its alpha is multiplied by `1+lightAt`. Limbs and the bench get half that.
  - The glass gets a `Glow` of radius about 1.5 cells, and the ground gets a flat ellipse pool under the lamp (rx about 6 cells, ry about 0.6 cells).
  - All of it is drawn **before** the things it lights, so it reads as light, not as a halo over them.
- **Christmas, when `Celebrating(Christmas)`:**
  - per tree, strands hang down from each `Strands(t)` tip, with a thin wire line and bulbs every 3 dots, matching smooth's positions and the `Twinkle(i)` indices `t.Seed*100+k*10+d`;
  - each bulb is a small `Disc` plus a small `Glow` of its colour (`fairyCols` copied from smooth with a comment), with no tint beyond the glow;
  - a 5-point star with a soft glow sits at `Star(t)` raised 2 dots;
  - the festoon follows `Festoon()` anchors with smooth's sag formula, a wire, and bulbs every 5 dots indexed `7000+n`.
- Re-render the previews, adding `trees-christmas.png`, and tune the light.

- [ ] **Step 1: Write the failing tests**
  ```go
  func TestPixelTrees_LampWarmsNearby(t *testing.T)    // autumn 100×30 with box: a falling leaf placed (via a test hook or a chosen step count) near the glass exports warmer (R−B larger) than one far away; lightAt(glass) > lightAt(far) == 0
  func TestPixelTrees_NoLampNoLight(t *testing.T)      // box Y1 = 27 (no room): Park().Lamp false and lightAt == 0 everywhere
  func TestPixelTrees_ChristmasPaintsLightsAndStar(t *testing.T) // Christmas vs a December non-holiday day (events off), same seed: Christmas export has more lit pixels near each Star(t) and at Festoon anchors
  func TestPixelTrees_OneTreeNoFestoon(t *testing.T)   // Christmas with one margin < 12 cols: no panic; Festoon()==nil; strands and star on the remaining tree
  func TestPixelTrees_LightUnderBoxMask(t *testing.T)  // with lamp: export with the TUI-style mask (box cells 0): every box pixel alpha == 0
  ```
- [ ] **Step 2: Run, confirm failure, implement, then run `go test ./internal/pixel/trees -race`.** It should pass.
- [ ] **Step 3: Commit.** `git commit -m "feat(pixel): lamp light and Christmas lights on pixel trees"`

---

### Task 6: TUI registry, cost, README, and the preview stop

**Files:**
- Modify: `internal/tui/pixel.go`, `internal/tui/pixel_test.go`, `README.md`

- [ ] **Step 1: Write the failing tests**
  ```go
  func TestNewScene_PixelTreesIsPixelScene(t *testing.T)    // newScene("trees", Style pixel, Events on) implements pixels.Scene and pixels.Fallbacker
  func TestPixel_TreesTooLargeContinuesSim(t *testing.T)     // frameFn forced ErrTooLarge: after 30 ticks bg is the braille renderer whose Sim() is the pixel scene's Sim (Trees() unchanged)
  func TestPixel_TreesFrameCost(t *testing.T)               // trees, Christmas (heaviest), 200×60, PPC 8, cell 8×16: average tick < 25ms; skip under -short/-race
  ```
- [ ] **Step 2: Implement.** Add `"trees"` to `pixelBackgrounds`, with events as configured.
- [ ] **Step 3: Run.** `go test ./... -race`, then `go test ./internal/tui -run FrameCost -v` without `-race`, then `go vet ./...`. All should pass.
  - If trees misses the budget, cache each tree's limbs and crown in a per-tree pixel layer, keyed by season, layout and a quantised sway (say 16 steps), and blit it.
- [ ] **Step 4: Update the README.** Trees now has a pixel version, with lamp light and Christmas lights; the other holidays show smooth trees.
- [ ] **Step 5: Commit.** `git commit -m "feat(tui): trees in pixel style"`
- [ ] **Step 6: STOP for the user's preview.**
  - Build `go build -o /private/tmp/claude-501/s/312535005207/scratchpad/tcal-px ./cmd/tcal` and give the user these commands (each also in tmux and the popup):
    ```sh
    T=/private/tmp/claude-501/s/312535005207/scratchpad/tcal-px
    $T --bg trees --bg-style pixel                                          # today: winter + Christmas
    $T --bg trees --bg-style pixel --date 2026-04 --bg-time 2026-04-10       # spring
    $T --bg trees --bg-style pixel --date 2026-07 --bg-time 2026-07-10       # summer
    $T --bg trees --bg-style pixel --date 2026-10 --bg-time 2026-10-10       # autumn
    $T --bg trees --bg-style pixel --bg-time 2026-11-08                      # Diwali → smooth trees
    ```
  - Then wait for sign-off before the final whole-branch review, which covers both plans.
