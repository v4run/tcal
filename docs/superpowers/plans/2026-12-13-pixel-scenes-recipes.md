# Pixel scenes: shared recipes

Every task in `2026-12-13-pixel-scenes.md` follows one of the two recipes below, with that task's scene-specific values. Read your task brief first, then the recipe it names.

The binding spec is `docs/superpowers/specs/2026-12-13-pixel-scenes-design.md`. Read its sections on the simulation split, settled details, and your scene's pixel look.

Reference implementations that already exist in the repo:

- **The split:**
  - `internal/treesim`: the simulation;
  - `internal/smooth/trees`: the braille renderer, with `NewFrom` and `Sim()`;
  - `internal/smooth/trees/golden_test.go`: the characterisation goldens.
- **The pixel scenes:**
  - `internal/pixel/trees`, `internal/pixel/seasons`: their tests show the helper style;
  - `internal/pixel/fx`: fireworks;
  - `internal/pixel/art`: `Pen`, `Scale`, `Lerp`.
- **The pixels canvas:** `internal/pixels/canvas.go`, with `Disc`, `Line`, `Ellipse`, `Polygon`, `Glow`, `Export` and `Cell`.

Rules for every task:

- Run `gofmt -w` on every file you touch.
- `go vet ./...` must be clean.
- `go test ./... -count=1` must pass before you commit.
- End every commit message with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

---

## Recipe E: extract the simulation

The goal is that `internal/smooth/<name>` becomes a braille renderer over a new `internal/sim/<name>` package, with smooth output byte-for-byte unchanged.

### E1. Record characterisation goldens *(first commit; no code moves yet)*

Create `internal/smooth/<name>/golden_test.go` with `TestGolden_Smooth`.

**How to dump frames.** Use `scenetest.Dump(sc, w, h, box)` from `internal/scenetest` (Task 1). It dumps every cell of the **scene** through `Glyph(x, y, box)` and `RGB(x, y, box)`, not the inner canvas, so the box rules are covered too.

**Cases.** Use the ones your task lists. Each case:

1. builds the scene with `New(w, h, rand.New(rand.NewPCG(1, 2)))`;
2. calls `SetTime` where the scene is `scene.Clocked`;
3. calls `EnableEvents` where the task says;
4. steps in 33 ms steps and dumps a frame at each checkpoint the task lists;
5. joins the frames as `--- t=<steps> ---\n<dump>`;
6. checks them with `golden.Assert(t, "testdata/<case>.golden", got)`.

**A frame must not be empty.** Fail the test if every dumped frame of a case is blank. A case that is meant to be empty (for example "no room") is the exception: the task marks it, and it asserts emptiness instead.

**Record and commit.** Record with `go test ./internal/smooth/<name> -run TestGolden -update`, then run it again without `-update` to confirm it passes. Commit the test and `testdata/` as `test(<name>): characterisation goldens for smooth <name>`.

### E2. Move state and stepping into `internal/sim/<name>`

Create the package, with exported type `Sim` and constructor `func New(w, h int, rng *rand.Rand) *Sim`.

**What moves into `Sim`:**
- the state types;
- `Resize(w, h int)`;
- `Step(dt time.Duration)`;
- `SetTime(now, shown time.Time)` where the scene has it;
- `SetBox(b scene.Box)` where state depends on the box;
- `EnableEvents(birthday *events.MonthDay)` and `Celebrates` (coast only);
- every helper the stepping uses;
- the constants the stepping uses: step interval, `Height`, `MinWidth`, sizes.

**Read access.** Expose state read-only, as exported methods or as exported fields on exported element types. The renderer reads them, but doesn't write them. Keep coordinates in **dots** (2 per column, 4 per row).

**Random draws.** Every draw from the random number generator happens in the same order as before. Any secondary generator (a comet RNG, a fireworks seed) is created inside `Sim` exactly where it is today. Rendering never touches a `Sim`'s RNG.

**Box rules.** If `Glyph` or `render` changes state from the box, that code becomes `Sim.SetBox` with the identical rule. Code that only decides *drawing* stays in the renderer, for example returning 0 when there's no room.

### E3. Make `internal/smooth/<name>` a renderer

**Public API unchanged:**
- `New(w, h, rng) *Scene` and every exported method;
- exported constants and functions (`Height`, `MinWidth`, `HourFraction`, `Celebrates` and so on) re-exported from the sim where they moved, so `internal/tui` compiles untouched.

**`Scene` holds `sim *<name>sim.Sim`.** It gains:
- `func NewFrom(s *<name>sim.Sim) *Scene`, a renderer over an existing sim (shared pointer, not a copy). As in smooth trees, a `NewFrom` scene only draws: its `Step` and `Resize` leave the sim alone until `Own()` is called;
- `func (s *Scene) Own()`, which makes the scene step and resize the sim itself (used by the fallback);
- `func (s *Scene) Sim() *<name>sim.Sim`.

**`Step`, `Resize` and `SetTime` delegate to the sim, then redraw as before.** Where the old code learned the box in `Glyph`, `Glyph` calls `sim.SetBox(b)` at that same moment.

**Tests.** Tests that reach into moved internals either move to `internal/sim/<name>`, asserting the same things, or switch to accessors. **Never weaken an assertion.**

### E4. Verify and commit

- `go test ./internal/smooth/<name> -run TestGolden -count=1` passes **without** `-update`.
- No golden file changed: `git diff --stat HEAD~1 -- internal/smooth/<name>/testdata` is empty.
- `go test ./... -count=1` passes.

Commit as `refactor(<name>): extract the simulation into internal/sim/<name>`.

---

## Recipe P: the pixel scene

The goal is a new `internal/pixel/<name>` package, registered in the TUI.

### P1. Write the tests first: `internal/pixel/<name>/<name>_test.go`

Use 80×24 cells, 8×16 px cells, seed `rand.NewPCG(1, 2)`, and a helper that paints onto a fresh `pixels.Canvas` and exports it with `pixels.Mask{}`. Copy the shape of `internal/pixel/trees/trees_test.go`.

Required tests (`<Name>` is the capitalised scene name):

- **`TestPixel<Name>_Paints`.** After stepping 3 s, the export has at least 50 pixels with alpha > 0. For scenes the task marks, also at 200×60.
- **`TestPixel<Name>_ZeroAndTiny`.** At sizes 0×0, 1×1 and 3×2, `Resize`, `Step(time.Second)` and `Paint` don't panic. Wherever the smooth scene draws nothing at that size, the pixel export is fully transparent.
- **`TestPixel<Name>_LongStep`.** This covers a laptop waking from sleep: one `Step(time.Minute)` followed by `Paint` must not panic. If the scene paints after 3 s, it must still paint something (at least 50 lit pixels) after the long step.
- **`TestPixel<Name>_SmoothContinues`.**
  - `Smooth()` returns `*smooth<name>.Scene` whose `Sim()` is the pixel scene's sim (pointer equal).
  - Stepping it advances that sim.
  - After the same steps, its glyphs equal `smooth<name>.NewFrom(sim)`'s.
- **Plus the scene-specific tests the task lists,** with the names given there.
- **Light,** where the task lists light. Compare region averages after export, not single pixels.

### P2. Implement `internal/pixel/<name>/<name>.go`

```go
type Scene struct { sim *<name>sim.Sim; /* renderer state, caches */ }
func New(w, h int, rng *rand.Rand) *Scene
func (s *Scene) Sim() *<name>sim.Sim
```

**Interfaces.** It implements `pixels.Scene`, `pixels.Fallbacker`, `scene.Stepper` and `scene.TrueColored`, and also `scene.Clocked` when the smooth scene does. Add `var _ ... = (*Scene)(nil)` assertions as `internal/pixel/seasons` does.

**Methods:**
- `Interval`, `Tick`, `Resize`, `Step` and `SetTime` delegate to the sim. **The sim is stepped exactly once per step.**
- `Paint(c *pixels.Canvas, b scene.Box)` calls `sim.SetBox(b)` first when the sim has it, then draws the look from the spec. Convert dots to pixels with the canvas cell size (`cw, ch := c.Cell()`): a dot at (dx, dy) sits at `((dx+0.5)*cw/2, (dy+0.5)*ch/4)`.
- `Painting()` returns `true`.
- `Glyph` returns 0 and `RGB` returns zero.
- `Smooth()` returns `smooth<name>.NewFrom(s.sim)` after calling `Own()` on it, so the fallback scene keeps the motion going.

**Hidden art.** Wherever the smooth `Glyph` hides art (no room, box too low), `Paint` paints none of it.

**Fixed variety.** Use a hash of stable ids (the index or seed of the thing), never the sim's RNG, so nothing flickers.

### P3. Register in the TUI

- **`internal/tui/pixel.go`:** add `"<name>"` to `pixelBackgrounds`, building `pixel<name>.New(w, h, rng)`. For coast, also call `EnableEvents(o.Birthday)` when `o.Events` is set.
- **`internal/tui/pixel_scenes_test.go`:** append `"<name>"` to the `pixelScenes` list (Task 1). The table tests there then cover it:
  - `newScene` returns a `pixels.Scene`;
  - it's clear of the box after the pipeline's mask;
  - frame cost.

### P4. Verify and commit

- `go test ./internal/pixel/<name> ./internal/tui -count=1` passes, including `TestPixel_ScenesFrameCost/<name>` under 25 ms.
- `go test ./... -count=1` passes.
- Smooth goldens are unchanged.

Commit as `feat(pixel): pixel <name>`.
