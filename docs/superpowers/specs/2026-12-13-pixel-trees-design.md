# Pixel trees

**Date:** 2026-12-13
**Status:** For the user's approval
**Builds on:** `2026-12-13-pixel-backgrounds-design.md` (the pixel style, canvas, kitty delivery, tmux, fallback and holiday rules). Everything there still holds.

## Summary

This adds the pixel version of the **trees** background.

- **The scene is the same as smooth trees.** A large tree stands in each margin, dressed by the shown month's season. Blossoms, leaves or snow fall, and gusts sway the crowns. Leaves carpet the ground and fade. There's a bench and a lamp post, and a bird that perches and flies.
- **It's drawn with real shapes and real light:**
  - the lamp lights its surroundings;
  - at Christmas the fairy lights glow on the branches.
- **One shared simulation.** It moves out of `internal/smooth/trees` into a new package that both the braille renderer and the pixel renderer use, so the motion stays identical. *(The user chose this: approach 3.)*
- **Holidays.**
  - Christmas, the current holiday, is drawn in pixels: lights and a star on the trees.
  - On trees' other holidays (New Year, Diwali, Onam, Halloween, birthday), pixel trees shows smooth trees for that day, the same rule as seasons.

## Why

The user wants the backgrounds to look more realistic. They approved pixel seasons and asked for trees next.

For trees they chose **"a faithful redraw plus light"** (option B). The scene, layout and motion stay the same. What changes is that the lamp and the Christmas lights cast light, as the street lamp did in the spike they liked.

They chose to **extract a shared simulation** rather than wrap smooth trees or copy it. That gives one source of truth for how the trees move, and two renderers on top of it.

## Goals

- Pixel trees looks clearly more realistic than smooth trees, in every season and on Christmas.
- The motion is identical to smooth trees for the same seed and size: gusts, falling things, the bird's perches and flights, snow and the carpet.
- **Smooth and classic trees output is byte-for-byte unchanged by the extraction.**
- The holiday handoff to smooth trees is seamless. It's the same simulation, so the scene doesn't restart.

## Non-goals

- Pixel art for trees' other holidays (New Year, Diwali, Onam, Halloween, birthday). That's later, one at a time.
- Day and night, or any change to *what* happens in the scene.
- Other backgrounds.
- Changing the bench's or bird's behaviour, the layout rules, or the tree shapes.

## Anti-goals

Everything from the pixel-backgrounds spec still applies. Also:

- **Light that makes the calendar harder to read.** Light is part of the image, so it's under the 0.75 opacity cap and cleared behind the calendar box like everything else. A lamp's glow must never brighten the box.
- **Any drift in smooth or classic trees.** Not a different leaf, not a different bird flight, not a different colour.
- **A visible jump at the handoff.** Switching between pixel and smooth trees, for example when the date cursor moves onto Diwali, mustn't restart or re-seed the trees.

## The simulation split *(approach 3, chosen by the user)*

### New package: `internal/treesim` *(name is Claude's call)*

It holds all of today's trees **state and stepping**, moved out of `internal/smooth/trees` without behaviour changes:

- **Tree growth:** `grow`, limbs, tips, seeds per side, layout around the calendar box.
- **Season looks:** `look`, `looks`, and the holiday tweaks to them.
- **Gusts and wind:** the timer, `wind()`, and the sway placer that maps a tree point to the screen.
- **Falling things:** `drop`, `leaves`, rest and fade, and the `carpet` and its spreading.
- **Winter snowfall:** `flakes` and `stepSnow`.
- **The bird:**
  - its state, spots, picking, routes, `stepBird`;
  - its *pose*: position, direction, perched or flying, flap phase, peck;
  - whether it's a bat at Halloween.
- **The park layout:** where the bench and lamp go, and whether each fits (`park`, `freeBelow`), plus the lamp's `flicker`.
- **Holiday state:**
  - which event is active (`Celebrates`, `EnableEvents`, `SetTime`'s event logic);
  - Christmas and New Year light positions along the lowest twigs, and each light's `twinkle`;
  - New Year fireworks state;
  - spider, pumpkin, diya, pookalam and festoon *positions and timings*, where these are state rather than drawing.

Its API exposes this state **read-only** to renderers: exported methods or fields on an exported snapshot type. The builder chooses which. The coordinates stay in today's unit, **dots** (2 per column, 4 per row), so the braille renderer is a straight move.

**What the simulation needs from outside:**
- `Resize(w, h)`;
- `Step(dt)`;
- `SetTime(now, shown)`;
- `SetBox(b scene.Box)`: today the braille scene learns the box inside `Glyph`, with that exact refit rule, which moves into the simulation;
- `EnableEvents(birthday)`.

**Randomness:** every random draw happens in the same order as today. Drawing never uses the random number generator; it uses `hash`, which moves with whatever needs it.

### `internal/smooth/trees` becomes a renderer

- It keeps its public API, so nothing in `tui` changes for it:
  - `New`, `EnableEvents`, `Event`, `Celebrates`, `Scene` with `Resize`, `Step`, `Tick`, `Interval`, `SetTime`, `Glyph`, `RGB`, `Color`.
- Internally a `Scene` owns a `*treesim.Sim` and draws its state into the dots canvas exactly as today:
  - `render`, `drawPark`, `drawTreeEvent`, `drawLights`, `drawSpiders`, `drawPumpkin`, `drawFestoon`, `drawFireworks`, `drawDiyas`, `drawPookalam`, `drawBirthday`, `birdDots`, `batDots`;
  - the `birdCells` occlusion rule;
  - `benchArt`.
- It also needs a way to be built **around an existing simulation**, for example `NewFrom(sim)`. The pixel scene uses that for the handoff, so both renderers share one `Sim`.

### Guarding "byte-for-byte unchanged"

Today, smooth trees' exact output is only partly guarded: the classic `trees.golden` quantises colour, plus the events tests. So **before any code moves**, record smooth trees' exact output as golden frames:

- glyphs and RGB per cell;
- a fixed seed;
- at least two sizes, one with a calendar box and one without;
- every season;
- Christmas, New Year, Diwali, Onam, Halloween and a birthday;
- after enough stepped time that a gust, falling leaves, a bird flight and fireworks have all happened.

These goldens, the existing classic golden and the existing tests must all pass unchanged after the extraction. This is the first task, and nothing moves until it's in.

## Pixel trees: `internal/pixel/trees`

- Implements `pixels.Scene`, `scene.Stepper`, `scene.Clocked` and `scene.TrueColored`, as pixel seasons does.
- Owns one `*treesim.Sim`.
- **`Paint(c, b)`** calls `SetBox(b)` on the simulation first. That's where pixel learns the box, the same moment smooth learns it in `Glyph`. Then it draws the state in pixels:
  - **Trees:**
    - limbs as anti-aliased round-capped lines at their width, in bark colour;
    - crowns as overlapping soft leaf discs or ellipses per tip, in the season's crown colours, with the spring blossom accent;
    - winter is bare branches with a line of snow along the upper side of thin limbs;
    - fixed per-tree variation comes from `hash`, as smooth does, so nothing flickers.
  - **Falling things:**
    - leaves as small tilted leaf shapes, rotating with their sway;
    - petals as small ellipses;
    - snow as soft discs;
    - resting leaves fade over the same times as smooth;
    - the carpet is small leaf shapes or, in winter, a soft snow band.
  - **Ground:** a soft line or band in the season's ground colour.
  - **Bench:** wooden slats and iron legs as shapes. It gets a snow line on top in winter.
  - **Lamp:** an iron pole, a cap, and a warm glass that flickers with `flicker()`. It gets a snow cap in winter.
  - **Bird:** a small bird shape (body, head, tail, wing) posed from the simulation. It's perched or flying, faces its direction, and has a wing beat and peck. The bat isn't needed, since Halloween hands off.
  - **Order:** ground and carpet, then trees, lights, the park, falling things and the bird. The builder may adjust it, so long as the bird and falling things are never hidden behind the crown they left.

### Light *(the user's option B)*

The light source is the lamp's glass, when the lamp fits. Its brightness follows `flicker()`.

- **A soft glow around the glass,** and a **pool of light on the ground** under it (a flat ellipse).
- **Warmth on nearby things.** Leaves, petals, snowflakes, crown leaves, the carpet, the bench and the bird near the lamp blend toward the lamp's warm colour and brighten slightly. The effect falls off with distance, quadratically, out to a radius of about **12 cells** (Claude's call, tuned at the checkpoint).
  - Christmas lights add a small, low glow of their own colour to the branches around each lit bulb, but they don't tint things beyond that.
- Light is part of the image, so the 0.75 cap and the box mask apply.
- **Christmas:**
  - the fairy lights hang where the simulation puts them and twinkle with its `twinkle`;
  - each bulb is a tiny disc with a soft glow;
  - the star on top is a small 5-point star with a gentle glow, as in pixel seasons' tree;
  - **the festoon is drawn too**, faithful to smooth: twinkling bulbs strung under the calendar from the left trunk to the lamp post to the right trunk, on a thin sagging wire. *(Claude's call: "faithful redraw".)* Its bulbs get the same small glow as the tree lights and don't tint anything beyond it, so the lamp stays the only real light source.

### Holidays

- `Painting()` is false while the active trees event is one of New Year, Diwali, Onam, Halloween or birthday.
- In that case `Glyph` and `RGB` come from a smooth trees renderer built with `NewFrom` around the **same** `Sim`, so the scene doesn't jump.
- Christmas and ordinary days paint.
- The simulation is stepped exactly once per step whichever renderer is showing.

## TUI wiring

- `pixelBackgrounds` gains `"trees"`, which builds pixel trees with events as configured.
- No other TUI change should be needed: the pixel pipeline, mask, placeholders and fallback are generic over `pixels.Scene`.
- **One change to check.** The oversize-frame fallback (30 skipped frames) today rebuilds "seasons" by name. It must switch to the **current background's** smooth version **without re-seeding**. *(Claude's call.)*
  - Add an optional interface to `internal/pixels`, for example `Fallbacker{ Smooth() scene.Scene }`, returning a smooth scene that continues the same state:
    - pixel trees returns its `NewFrom(sim)` renderer;
    - pixel seasons returns its inner smooth seasons scene.
  - The TUI uses it when present, and otherwise falls back to `newScene` by the resolved name, which it stores.
- README: add trees to "has a pixel version".

## Performance

- Same budget as seasons: under 25 ms per frame at 200×60 and 8 px per cell, on the TUI's frame-cost test.
- Crowns are the heaviest part, with many soft shapes per tip. If the budget is missed:
  - cache each tree's static crown and limbs in a per-tree layer, redrawn only when the season, layout or a gust's sway bucket changes;
  - or reduce the number of crown shapes.
- This is the builder's call within the budget.

## Testing expectations

- **The characterisation goldens** (above) land first and pass before and after the extraction.
- **`treesim`'s own tests** move with the code. The events tests keep passing.
- **Pixel trees tests:**
  - every season paints something;
  - Christmas paints the lights and star;
  - lamp light: with the lamp present, a lit thing just beside the glass is warmer than the same thing far away. With no room for the lamp, there's no glow;
  - **handoff:** on Diwali, `Painting()` is false and the glyphs equal smooth trees' for the same `Sim` state. Going from Christmas to Diwali to Christmas never re-seeds: the tree limbs are identical before and after;
  - no painted pixel inside the calendar box after export (the existing pipeline tests cover the mask; add one trees case);
  - a frame-cost test at 200×60, 8 px per cell.
- **TUI:**
  - `newScene("trees", pixel)` is a pixel scene;
  - the oversize fallback for trees yields smooth trees **on the same simulation** (the tree limbs are unchanged), and seasons' fallback still yields smooth seasons.

## User checkpoint

As before, one preview stop before the final review:

- every season;
- Christmas, at night and in daytime (it looks the same both ways, since there's no day/night);
- a non-Christmas holiday, to check the handoff;
- in Ghostty, a tmux pane and the popup.

The user signs off on the look, including the strength and reach of the lamp light.

## Left to the builder

- `treesim`'s exact API shape: methods or a snapshot struct.
- Pixel shapes and constants.
- Light falloff and tint amounts within the description above.
- Caching for performance.
- Draw order details.

## Approaches considered

1. **Pixel renderer over smooth trees' own simulation**, through a read-only view added to `internal/smooth/trees`. It's the smallest change, but the simulation stays inside the braille package.
2. **A separate pixel copy of the simulation.** It gives full freedom, but about 1,000 duplicated lines would drift, and it needs a second scene for the handoff.
3. **Extract a shared simulation package used by both renderers (chosen by the user).** It's the cleanest long-term split, with one simulation and two renderers. The cost is the largest refactor of working smooth code, which is why characterisation goldens come first.
