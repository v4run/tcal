# Pixel Scenes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give the eleven smooth-only backgrounds (rain, starfield, sky, flow, lava, hourglass, aquarium, harbor, train, container, coast) pixel versions, each over a simulation shared with its smooth renderer.

**Architecture:** Per scene:
- the state and stepping move from `internal/smooth/<name>` into `internal/sim/<name>`, guarded by characterisation goldens recorded first;
- `internal/smooth/<name>` becomes a braille renderer over the sim;
- a new `internal/pixel/<name>` paints the same sim with soft shapes and light.

The TUI registers each pixel scene in `pixelBackgrounds`.

**Tech Stack:** Go 1.x, Bubble Tea v1.3.10, `internal/pixels` canvas, kitty graphics (existing pipeline, unchanged).

**Spec:** `docs/superpowers/specs/2026-12-13-pixel-scenes-design.md`
**Recipes (every scene task follows one):** `docs/superpowers/plans/2026-12-13-pixel-scenes-recipes.md`

## Global Constraints

- **Smooth and classic output is byte-for-byte unchanged** by every extraction. The characterisation goldens are committed before any code moves, and are never re-recorded after.
- Sims live at `internal/sim/<name>`, with type `Sim` and `New(w, h int, rng *rand.Rand) *Sim`. Coordinates are in dots (2 per column, 4 per row).
- Smooth packages keep their public API and gain `NewFrom(*<name>sim.Sim) *Scene` and `Sim()`. `NewFrom` shares the pointer.
- Random draws happen in today's order. Renderers never use the sim's RNG; they hash stable ids for fixed variety.
- Pixel scenes implement `pixels.Scene`, `pixels.Fallbacker`, `scene.Stepper` and `scene.TrueColored`, plus `scene.Clocked` where smooth does. `Painting()` is always true.
- Frame budget: < 25 ms per frame at 200×60, PPC 8 (`TestPixel_ScenesFrameCost`).
- The 0.75 opacity cap and the calendar-box mask apply to everything, light included. Light tests compare region averages after export.
- Coast's New Year fireworks: the sim holds `*eventart.Fireworks` (as `internal/treesim` does), and pixel coast draws them with `internal/pixel/fx`.
- The four grid scenes (life, langton, automaton, ants) stay out of scope and keep falling back.
- Run `gofmt -w` on every touched file. `go vet ./...` must be clean.

## Review Focus

1. **The calendar box moving or growing mid-run in strip scenes.** Harbor, train, container and coast must hide their art whole in pixel exactly when smooth does. Each of those pixel tasks has `TestPixel<Name>_HidesWhenNoRoom`, which switches the box between a fitting one and a too-low one on the same scene.
2. **A long sleep (one huge `Step`).** No panic, and the scene recovers. This is the recipe's `LongStep` test, in every pixel task.
3. **Tiny or zero terminal sizes.** No panic, and no paint where smooth draws nothing. This is the recipe's `ZeroAndTiny` test, in every pixel task.
4. **Clocked scenes crossing a boundary.** Hourglass at the hour rollover, sky from day to night. The scene-specific tests in Tasks 7 and 13 cover them.
5. **The oversize-frame fallback mid-scene continues the same motion.** This is the recipe's `SmoothContinues` test, in every pixel task.

---

### Task 1: Shared test helpers and the TUI scene table

**Files:**
- Create: `internal/scenetest/scenetest.go`, `internal/scenetest/scenetest_test.go`
- Create: `internal/tui/pixel_scenes_test.go`
- Modify: `internal/tui/pixel_test.go`: `TestNewScene_PixelFallsBackToSmooth`, `TestWithPixel_NoOpForGlyphScene`

**Interfaces:**
- Produces:
  - `func Dump(sc scene.Scene, w, h int, b scene.Box) string`. It gives one line per row. A cell is written as `.` when `Glyph` returns 0, and otherwise as `<glyph>#rrggbb`, using `RGB` when the scene is `scene.TrueColored` and `#000000` when it isn't. Cells are separated by spaces.
  - `var pixelScenes []string` in `internal/tui/pixel_scenes_test.go`, initially empty. Each pixel task appends its name.

- [ ] **Step 1: Write `TestDump`.** On a tiny fake scene (2×2, glyph `'a'` at (1,0) with RGB {1,2,3}), `Dump` returns `". a#010203\n. .\n"`.
- [ ] **Step 2: Run** `go test ./internal/scenetest`. Expected: FAIL, undefined `Dump`.
- [ ] **Step 3: Implement `Dump`** in `internal/scenetest/scenetest.go`.
- [ ] **Step 4: Write the table tests** in `internal/tui/pixel_scenes_test.go`, each a `t.Run` per name in `pixelScenes`:
  - **`TestNewScene_PixelScenes`:** `newScene(name, 80, 24, BackgroundOptions{Style: StylePixel}, localDay(time.April, 1))` is a `pixels.Scene`.
  - **`TestPixel_ScenesClearOfBox`:**
    - builds `pixelModelOf(name, 80, 24, localDay(time.April, 1), BackgroundOptions{}, PixelOptions{PPC: 4})`;
    - runs `tickN(m, 90)`;
    - decodes the last frame and asserts every cell inside `calendarBox(...)` has alpha 0, the same check as `TestPixel_MaskClearsBox`.
  - **`TestPixel_ScenesFrameCost`:** the same body as `TestPixel_TreesFrameCost` (skipped under `-short` and race), at 200×60, PPC 8, 30 frames, < 25 ms.
- [ ] **Step 5: Re-point the two tests that use `"rain"`,** since rain will soon have a pixel version:
  - `TestNewScene_PixelFallsBackToSmooth` loops over `life`, `langton`, `automaton` and `ants`, and asserts that pixel gives the same type as smooth for each.
  - `TestWithPixel_NoOpForGlyphScene` uses `"life"`.
- [ ] **Step 6: Run** `go test ./internal/scenetest ./internal/tui -count=1`. Expected: PASS.
- [ ] **Step 7: Commit:** `test: scene dump helper and pixel scene table tests`.

---

Tasks 2–23 alternate: an **E** task (Recipe E: goldens, then the extraction) and a **P** task (Recipe P: the pixel scene). Each lists only its scene's values. Everything else is in the recipe.

**Goldens notation:**
- "100×30 box B" means `scene.Box{X0: 35, X1: 65, Y0: 4, Y1: 20}`.
- "empty" means `scene.Box{Y0: -1, Y1: -1}`.
- For strip scenes, "low box" means `scene.Box{X0: 20, X1: 60, Y0: 1, Y1: h - Height - 1}` (room for the strip), and "high box" means `Y1: h - Height` (no room; asserted empty).
- Checkpoints are step counts at 33 ms.

## Group 1: weather and sky

### Task 2: E: rain

**Files:** `internal/smooth/rain/*`, create `internal/sim/rain/*`
**Recipe:** E
- Goldens:
  - `rain_100x30_box`: 100×30, box B, checkpoints 30, 150, 300.
  - `rain_80x24_empty`: 80×24, empty, checkpoints 30, 150, 300.
- The sim owns drops, splashes, wind and gust state, `calm`, `target`, `spawn`, `gust` and `wrap`. The renderer keeps `render`.
- Produces `rainsim.Sim` with read access to drops (head position and length in dots, plus its colour inputs), splashes (position and age) and the current wind slant.

### Task 3: P: rain

**Files:** create `internal/pixel/rain/*`; modify `internal/tui/pixel.go` and `internal/tui/pixel_scenes_test.go`
**Recipe:** P. Also at 200×60 in `Paints`.
- Look, per the spec: thin anti-aliased streaks along the wind slant with brighter heads, splash arcs that fade, and a soft wet ground band. No light.
- `TestPixelRain_StreaksFollowWind`. With the wind forced to slant right (through a sim accessor or seed search; document which), the lit pixels of one isolated drop form a run whose top is left of its bottom.

### Task 4: E: starfield

**Files:** `internal/smooth/starfield/*`, create `internal/sim/starfield/*`
**Recipe:** E
- Goldens:
  - `starfield_100x30_box`: 100×30, box B, checkpoints 30, 300, 1800 (1800 is past the first comet; check `TestStarfield_CometTiming` for the real timing and pick a later checkpoint if needed so that one frame shows a comet).
  - `starfield_80x24_empty`: 80×24, empty, the same checkpoints.
- The sim owns layers, stars, the comet, the comet RNG (`crng`), `spawn`, `launch` and `hash` if the stepping uses it. The renderer keeps the colour `scale`.

### Task 5: P: starfield

**Files:** create `internal/pixel/starfield/*`; register as in the recipe
**Recipe:** P. Also at 200×60.
- Look: soft points sized and dimmed by layer, a slight glow on the nearest layer, and a comet with a bright glowing head and a widening, fading tail.
- `TestPixelStarfield_NearStarsBrighter`. The mean peak alpha of near-layer stars is greater than that of far-layer stars. Use sim accessors for layer membership.
- `TestPixelStarfield_CometGlows`. While a comet is up, the region average within 2 cells of its head is brighter than a star-free region of the same size.

### Task 6: E: sky

**Files:** `internal/smooth/sky/*`, create `internal/sim/sky/*`
**Recipe:** E. The scene is Clocked.
- Goldens, each 100×30 with box B, run at four `SetTime` values on 2026-04-23 local (06:30, 12:00, 18:30, 23:00), with checkpoints 30 and 300:
  - `sky_100x30_sunrise`, `sky_100x30_noon`, `sky_100x30_dusk`, `sky_100x30_night`.
- Also `sky_40x10_empty` at noon: 40×10, empty.
- The sim owns the time, day/night, the arc position, the moon phase maths, clouds, stars and their twinkle state, and the shimmer phase. The renderer keeps the sprites (`parseSprite` and sun/moon art) and the colours.

### Task 7: P: sky

**Files:** create `internal/pixel/sky/*`; register as in the recipe
**Recipe:** P. Clocked.
- Look:
  - day: a sun disc with a halo, faint radial rays, and clouds as overlapping ellipses lit on top;
  - dusk: warmer;
  - night: a moon disc showing its phase, with a halo, and twinkling soft stars;
  - clouds near the sun get a warm rim.
- `TestPixelSky_SunInUpperThird`. At noon, every pixel with alpha > 0 that belongs to the sun (region around the sim's sun position) has y < canvas height / 3.
- `TestPixelSky_MoonPhaseSide`. On a waxing date (pick one from the sim's phase maths with phase in (0.1, 0.4)), the right half of the moon's bounding box is brighter on average than the left half. On a waning date, the left half is brighter.
- `TestPixelSky_DayToNight`. Stepping a scene from `SetTime(18:00)` to `SetTime(23:00)` on the same scene paints a moon and no sun. Check this through the sim's day flag and the regions.

### Task 8: E: flow

**Files:** `internal/smooth/flow/*`, create `internal/sim/flow/*`
**Recipe:** E
- Goldens:
  - `flow_100x30_box`: 100×30, box B, checkpoints 30, 150, 300.
  - `flow_80x24_empty`: the same checkpoints.
- The sim owns the particles, their trail histories (positions in dots), `spawn`, `angle` and the field time. The renderer keeps `mix` and `render`.

### Task 9: P: flow

**Files:** create `internal/pixel/flow/*`; register as in the recipe
**Recipe:** P. Also at 200×60.
- Look: soft particle heads, with trails as tapering lines fading along their length, in smooth's colours.
- `TestPixelFlow_TrailFades`. For one particle, the alpha at its head is greater than the alpha at the oldest trail point.

## Group 2: objects

### Task 10: E: lava

**Files:** `internal/smooth/lava/*`, create `internal/sim/lava/*`
**Recipe:** E
- Goldens:
  - `lava_100x30_box`: 100×30, box B, checkpoints 30, 300, 900.
  - `lava_80x24_empty`: the same checkpoints.
- The sim owns the blobs, `bounce`, and a field function `Field(xDots, yDots float64) float32` (the value the braille `accumulate` samples). It also owns the threshold, exported as `Threshold`. The renderer keeps `heat`, `mix`, `accumulate` and `render`.

### Task 11: P: lava

**Files:** create `internal/pixel/lava/*`; register as in the recipe
**Recipe:** P. Also at 200×60. This is likely the heaviest scene for the budget.
- Look: the field is sampled per pixel (or on a coarser grid and interpolated, if the budget needs it) and coloured by smooth's heat ramp, with a soft edge at `Threshold` and a faint warm glow just outside.
- `TestPixelLava_EdgeIsSoft`. Along a horizontal line through a lone blob's centre, alpha rises over at least 3 pixels from 0 to its peak, not in one step.
- `TestPixelLava_GlowOutside`. The region average just outside a lone blob's edge is above 0 and below the region average inside.

### Task 12: E: hourglass

**Files:** `internal/smooth/hourglass/*`, create `internal/sim/hourglass/*`
**Recipe:** E. Clocked.
- Goldens:
  - `hourglass_100x30_early`: 100×30, box B, `SetTime` 14:05:00, checkpoints 30 and 300.
  - `hourglass_100x30_late`: 100×30, box B, `SetTime` 14:59:50, checkpoints 30 and 600. This crosses the hour, so smooth's emptying is in the golden.
  - `hourglass_80x24_empty`: 80×24, empty, at 14:30.
- The sim owns the grains, the pile profile, `HourFraction` (re-exported by smooth), `maxRows`, `profile`, `Capacity`, `Volume`, `pile`, `surface` and `spawn`. The renderer keeps `render`.

### Task 13: P: hourglass

**Files:** create `internal/pixel/hourglass/*`; register as in the recipe
**Recipe:** P. Clocked.
- Look: a smooth mound at the sim's profile with hash-based sand texture, and falling grains as tiny soft discs.
- `TestPixelHourglass_PileFollowsHour`. The lit pixel count of the bottom rows at 14:45 is greater than at 14:15.
- `TestPixelHourglass_EmptiesOnHour`. From 14:59:50, stepping past 15:00 leaves fewer lit pile pixels than before the hour.

### Task 14: E: aquarium

**Files:** `internal/smooth/aquarium/*`, create `internal/sim/aquarium/*`
**Recipe:** E
- Goldens:
  - `aquarium_100x30_box`: 100×30, box B, checkpoints 30, 300, 900. At least one frame must show a fish turned from its start; pick checkpoints by stepping and checking `dir` through the moved code.
  - `aquarium_80x24_empty`: the same checkpoints.
- The sim owns fish (position, direction, bob phase, shape index and palette index), bubbles, weed sway, `target`, `maxBase` and `spawn`. The shape *sizes* are `width()` inputs that the sim needs. The shape *pixels* (`parse`, `shapes`) stay in the renderer. Split the shape table so the sizes live in the sim.

### Task 15: P: aquarium

**Files:** create `internal/pixel/aquarium/*`; register as in the recipe
**Recipe:** P
- Look: fish shapes (body, tail and fin) at the sim's sizes, palette, direction and bob; bubbles as rings with a highlight; seaweed as swaying tapered strands; faint drifting light shafts from the surface (Claude's call, which the user may drop).
- `TestPixelAquarium_FishFacesTravel`. For a lone fish, the tail end of its lit bounding box (the side its tail is drawn on) is opposite its direction of travel, before and after a turn.
- `TestPixelAquarium_LightShafts`. The region average of an empty column near the top is greater than the same column near the floor.

## Group 3: scenes with vehicles

### Task 16: E: harbor

**Files:** `internal/smooth/harbor/*`, create `internal/sim/harbor/*`
**Recipe:** E
- Goldens:
  - `harbor_100x30_low`: 100×30, low box, with checkpoints chosen so at least one frame shows a ship (step until the sim has a ship on screen, then dump at that step and 150 later; record the steps as constants).
  - `harbor_100x30_high`: high box. Expect it to be empty.
  - `harbor_80x24_empty`.
- The sim owns ships (position, direction, speed, width in dots and colour indices), the wait timer, `speed`, `launch`, `newShip`, `roomBehind` and `cull`. `buildArt` stays in the renderer, but the width it computes must come from the sim's size table. `Height` and `MinWidth` move to the sim and are re-exported.

### Task 17: P: harbor

**Files:** create `internal/pixel/harbor/*`; register as in the recipe
**Recipe:** P
- Look: ships as a hull, deck, stacked containers in the sim's colours, a bridge and a funnel, over a shimmering water line with soft reflections.
- `TestPixelHarbor_HidesWhenNoRoom`. On one scene with a ship on screen, `Paint` with the low box lights the strip. `Paint` with the high box lights nothing. `Paint` with the low box again lights it again.
- `TestPixelHarbor_ShipMoves`. The lit bounding box of the ship moves in its direction between two paints 1 s apart.

### Task 18: E: train

**Files:** `internal/smooth/train/*`, create `internal/sim/train/*`
**Recipe:** E
- Goldens:
  - `train_100x30_low`: the low box, with checkpoints chosen so one frame shows the train with smoke (step until `Passing()`, then dump at that step and 150 later).
  - `train_100x30_high`: the high box. Expect it to be empty.
  - `train_80x24_empty`.
- The sim owns the train (direction, position and car sequence), puffs, timers, `Passing`, `depart` and `cull`. The car-part pixels stay in the renderer. `Height` and `MinWidth` move to the sim and are re-exported.

### Task 19: P: train

**Files:** create `internal/pixel/train/*`; register as in the recipe
**Recipe:** P
- Look: a locomotive, cars, wheels and couplings as shapes; rails and sleepers as fine lines; smoke as soft, growing, fading discs; and a soft headlight beam ahead of the locomotive.
- `TestPixelTrain_HidesWhenNoRoom`. The same shape as harbor's.
- `TestPixelTrain_HeadlightAhead`. While the train passes, the region average just ahead of the locomotive (in its direction of travel) is greater than the same-sized region the same distance behind the last car.

### Task 20: E: container

**Files:** `internal/smooth/container/*`, create `internal/sim/container/*`
**Recipe:** E
- Goldens:
  - `container_100x30_low`: the low box, with checkpoints chosen so one frame is mid-hop (step until `lift() > 0`).
  - `container_100x30_high`: the high box. Expect it to be empty.
  - `container_80x24_empty`.
- The sim owns the container position, offset, bushes, the hop (`takeoff`, `lift`, `lead`), `collides` and `hash` if the stepping uses it. `bushWidth` is a size, so it moves to the sim. `Height` moves to the sim and is re-exported.

### Task 21: P: container

**Files:** create `internal/pixel/container/*`; register as in the recipe
**Recipe:** P
- Look: a ribbed container with shading, a ground shadow that shrinks while it's in the air, and bushes as clusters of soft leaf discs.
- `TestPixelContainer_HidesWhenNoRoom`. The same shape as harbor's.
- `TestPixelContainer_ShadowShrinks`. The shadow's lit width mid-hop is less than its width at rest.

### Task 22: E: coast

**Files:** `internal/smooth/coast/*`, create `internal/sim/coast/*`
**Recipe:** E
- Goldens:
  - `coast_100x30_low`: the low box, with checkpoints 30, 300 and 900 (at least one frame shows spray; pick a later checkpoint if needed).
  - `coast_100x30_high`: the high box. Expect it to be empty.
  - `coast_100x30_newyear`: the low box, `EnableEvents(nil)`, `SetTime` 2026-01-01 00:30 local, checkpoints 30 and 300 (fireworks visible).
  - `coast_80x24_empty`.
- The sim owns rocks, swells, drops (spray), the run-up, `newRock`, `splash`, `startRunup`, `sandRow`, `surface`, events, and `fw *eventart.Fireworks` with its seeding. `Glows` stays a renderer concern: smooth calls `sim.Fireworks().Glows()` where it called `s.fw.Glows()`. `Celebrates` and `EnableEvents` move to the sim and are re-exported or forwarded by smooth.

### Task 23: P: coast

**Files:** create `internal/pixel/coast/*`; register as in the recipe (with events)
**Recipe:** P. Clocked.
- Look: textured sand with a darker wet strip where the run-up reaches, a sea graded by depth, shaded rocks, curling swell crests, and spray as falling soft droplets. At New Year, fireworks are drawn by `fx.Fireworks(c, sim.Fireworks().Bursts(), ox, oy)` at the same origin smooth uses.
- `TestPixelCoast_HidesWhenNoRoom`. The same shape as harbor's.
- `TestPixelCoast_NewYearFireworks`. At New Year, after enough steps for a burst, the region above the sea has more lit pixels than on an ordinary day with the same seed.

---

### Task 24: Contact sheet, benchmarks, README

**Files:**
- Modify: `internal/tui/contactsheet_test.go`, `internal/tui/pixel_bench_test.go`, `README.md`

- [ ] **Step 1:** In `sheetPNG`, add a default branch that builds any name through `pixelBackgrounds[bg]`. Add contact-sheet entries for each of the eleven: sky at the four times, hourglass early and late, coast ordinary and at New Year, and strip scenes at a step where their vehicle is on screen.
- [ ] **Step 2:** Add `pixelTickCases` entries for `lava`, `starfield`, `flow` and `coast/newyear`.
- [ ] **Step 3:** In README's pixel section, list every background with a pixel version: all of them except life, langton, automaton and ants, which use their classic look. Mention coast's pixel New Year fireworks.
- [ ] **Step 4:** Run `go test ./... -count=1` and `TCAL_CONTACT_SHEET=<scratch dir> go test ./internal/tui -run ContactSheet`. Expected: PASS, with one PNG per entry.
- [ ] **Step 5: Commit:** `docs(pixel): contact sheet, benchmarks and README for the eleven pixel scenes`.
