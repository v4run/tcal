# Pixel versions of the eleven smooth backgrounds

**Date:** 2026-12-13
**Status:** For the user's approval
**Builds on:** `2026-12-13-pixel-backgrounds-design.md` (pixel style, canvas, kitty delivery, tmux, fallback) and `2026-12-13-pixel-trees-design.md` (the simulation-split pattern). Everything there still holds.

## Summary

This adds pixel versions of the eleven backgrounds that have a smooth version but no pixel one:

- rain, starfield, sky, flow
- lava, hourglass, aquarium
- harbor, train, container, coast

After this work, `--bg-style pixel` draws every background in pixels except the four grid simulations (life, langton, automaton, ants). Those keep falling back as they do today.

**Each scene keeps exactly the same motion as its smooth version.** It's redrawn finely, with real shapes and, where the scene has a light source, real light.

**The structure follows trees** *(approach B, chosen by the user)*:
- each scene's state and stepping move out of `internal/smooth/<name>` into a shared simulation package;
- the smooth package becomes a braille renderer over that simulation;
- a new `internal/pixel/<name>` package is a pixel renderer over the same simulation.

The work ships in **three groups**, each ending with a preview for the user:

1. **Weather and sky:** rain, starfield, sky, flow.
2. **Objects:** lava, hourglass, aquarium.
3. **Scenes with vehicles:** harbor, train, container, coast.

## Why

The user wants the backgrounds to look more realistic. Pixel seasons and trees shipped (v0.10.0), and the user asked for every other background next. For the four grid simulations they chose to skip for now.

Between approaches, they asked which one was cleaner and chose it: one simulation per scene and two equal renderers, with neither renderer reaching into the other. This is the same shape trees now has.

## Goals

- Each of the eleven scenes looks clearly more realistic in pixel style than in smooth style.
- **Identical motion.** For the same seed, size and time, the pixel and smooth versions run the same simulation.
- **Smooth and classic output is byte-for-byte unchanged** by the extraction, for all eleven.
- **Coast's New Year fireworks are drawn in pixels.** They use the shared pixel fireworks (`internal/pixel/fx`) over the same fireworks state, so coast never hands off to smooth.

## Non-goals

- The four grid simulations.
- The perspective text-crawl background, and calendar text drawn in pixels. The user put both on hold.
- Any change to *what* happens in a scene: no new objects, behaviours, or timings.
- Moving trees' existing `internal/treesim` to the new layout.
- Holidays beyond coast's New Year. No other of these eleven scenes celebrates anything.

## Anti-goals

Everything from the pixel-backgrounds spec still applies: the 0.75 opacity cap, nothing drawn inside the calendar box, art hidden whole when it doesn't fit, and fallback to smooth when pixels can't be shown. Also:

- **Any drift in smooth or classic output.** Not a different drop, star, fish or wave.
- **Light that makes the calendar harder to read.** Light is part of the image, under the same cap and mask.
- **A frame budget regression.** Each scene stays under the same 25 ms per frame at 200×60 and 8 px per cell as seasons and trees.

## The simulation split *(approach B, chosen by the user)*

### Where the simulations go *(Claude's call)*

There's one package per scene: `internal/sim/<name>`. Examples are `internal/sim/rain` and `internal/sim/coast`.

Each holds, moved out of `internal/smooth/<name>` with no behaviour changes:
- that scene's state types (drops, stars, blobs, fish, ships, swells and so on);
- `New`, `Resize`, `Step` and, where present, `SetTime`;
- `SetBox(b)` where the braille scene currently learns the box inside `Glyph`, as harbor, train, container and coast do;
- `EnableEvents` and `Celebrates` (coast only);
- the helpers the stepping uses.

**What stays in the renderer.** Anything that only decides how state looks stays in the smooth package: glyph canvases, palettes, `render`, `buildArt` and sprites. The exception is a sprite whose *size* the simulation needs, for example a ship's width for spacing. That size moves to the sim, and the sprite stays with the renderer.

**Coordinates.** The sim keeps today's unit, **dots** (2 per column, 4 per row), so each braille renderer is a straight move. Pixel renderers convert dots to pixels.

**Read access.** Each sim exposes its state read-only: exported methods, or an exported snapshot. The builder chooses per scene.

**Randomness.** Every random draw happens in the same order as today. Rendering never draws from the sim's random number generator. A renderer that needs fixed variety uses a hash, as smooth does now.

### `internal/smooth/<name>` becomes a renderer

- **Public API unchanged.** `New`, `Scene` and its methods, and exported helpers such as `hourglass.HourFraction`, `Height` and `Celebrates` stay, so `tui` doesn't change for smooth. Where an exported helper belongs to the sim, the smooth package re-exports it.
- **`NewFrom(sim)`.** Each smooth package gains this, so a pixel scene can build a smooth renderer that continues its own state. It's used for the oversize-frame fallback.
- **Tests.** The smooth packages' existing tests keep passing. Tests that are really about the simulation may move with it, unchanged in what they assert.

### Guarding "byte-for-byte unchanged"

None of the eleven has exact output goldens today. Only seasons and trees do. So **before any code moves in a scene**, record that scene's smooth output as golden frames:

- glyphs and RGB per cell;
- a fixed seed;
- two sizes, one with a calendar box that triggers the scene's box rules and one without;
- several frames spread over enough stepped time to cover the scene's events. Examples:
  - a gust (rain);
  - a comet (starfield);
  - sunrise, day, dusk and night with a moon phase (sky);
  - grains landing and the hour rollover (hourglass);
  - a fish turning (aquarium);
  - a ship or train passing (harbor, train);
  - a hop (container);
  - a swell bursting and New Year fireworks (coast).

These goldens and the existing tests must pass unchanged after the extraction. In each scene's work, the goldens come first.

## The pixel scenes: `internal/pixel/<name>`

Each pixel scene:
- implements `pixels.Scene`, `scene.Stepper`, `scene.TrueColored`, `pixels.Fallbacker`, and `scene.Clocked` where the smooth one does;
- owns one sim and steps it exactly once per step;
- in `Paint(c, b)`, calls `SetBox(b)` first where the sim has it, then draws.

`Painting()` is always true: none of these hands off. `Smooth()` returns `smooth.NewFrom(sim)`.

The drawing below is the target look. Exact shapes, constants and colours are left to the builder, and the user tunes them at each preview.

### Group 1: weather and sky

- **Rain.**
  - Drops are thin anti-aliased streaks along the wind's slant, brighter at the head.
  - Splashes on the ground line are small arcs of droplets that fade.
  - The ground is a soft wet band.
  - There's no light source.
- **Starfield.**
  - Stars are soft points sized and dimmed by depth layer, with a slight glow on the nearest layer.
  - The comet is a bright soft head with a tail that widens and fades, as smooth does.
  - **Light:** the comet's head glows.
- **Sky.**
  - **Day:** the sun is a soft disc with a halo, and its shimmering rays are faint radial strokes. Clouds are clusters of overlapping soft ellipses, lit on top and shaded underneath.
  - **Dusk:** the colours warm as smooth does.
  - **Night:** the moon is a disc showing its real phase (the lit part from the sim's phase), with a faint halo. Stars twinkle as soft points.
  - **Light:** the sun and moon halos. Clouds near the sun get a warm rim.
- **Flow.**
  - Particles are soft dots, with trails drawn as tapering anti-aliased lines that fade along their length, using smooth's colours.
  - There's no light source.

### Group 2: objects

- **Lava.**
  - The metaball field is sampled per pixel, not per dot, and coloured by heat as smooth grades it. It has a soft edge at the threshold instead of a dot edge.
  - **Light:** a faint warm glow just outside each blob's edge.
- **Hourglass.**
  - The pile is a smooth mound shape at the sim's height profile, with a sand texture from a hash.
  - Falling grains are tiny soft discs.
  - There's no light source.
- **Aquarium.**
  - Fish are real fish shapes (body, tail and fin), in the sim's sizes, palette, direction and bob, mirrored when they turn.
  - Bubbles are small rings with a highlight that pop at the surface.
  - Seaweed is swaying tapered strands.
  - **Light:** faint light shafts from the surface that slowly drift. *(Claude's call. It's a new look, but no new behaviour. The user may drop it at the preview.)*

### Group 3: scenes with vehicles

- **Harbor.**
  - Container ships are real shapes: hull, deck, stacked containers in the sim's colours, a bridge and a funnel.
  - The water line shimmers, with soft reflections of the ships under them.
  - There's no light source.
- **Train.**
  - The freight train is drawn as real shapes: locomotive, cars, wheels and couplings. The rails and sleepers are fine lines.
  - Smoke puffs are soft, growing, fading discs.
  - **Light:** a soft headlight beam ahead of the locomotive.
- **Container.**
  - The ribbed container is a shape with ribs, shading and a shadow on the ground that shrinks while it's in the air.
  - Bushes are clusters of soft leaf discs.
- **Coast.**
  - The sand is a textured band with a wet darker strip where the run-up reaches.
  - The sea is graded by depth. Rocks are shaded shapes.
  - Swells are curling crests. Spray is soft droplets that fall back.
  - **New Year:** the fireworks are drawn by `internal/pixel/fx` from the sim's fireworks state, as pixel seasons and trees do.

## TUI wiring

- **`pixelBackgrounds`** gains each scene as its group lands. A scene's constructor applies events where the smooth one does (coast).
- **No pipeline change is expected:**
  - mask, placeholders and delivery are generic over `pixels.Scene`;
  - the oversize-frame fallback already uses `Fallbacker`.
- **README:** the "has a pixel version" sentence lists the new scenes as each group lands. That same paragraph's claim that "every holiday has pixel art" stays true: it's about seasons and trees. Coast's New Year is pixel too.

## Performance

- The budget is the same as seasons and trees: under 25 ms per frame at 200×60 and 8 px per cell, on the TUI's frame-cost test.
- The heavy ones are probably:
  - lava (per-pixel field);
  - starfield (many stars);
  - flow (many trails).
- If one misses the budget, the builder may:
  - sample the field at a coarser grid and interpolate;
  - cache static layers (ground, sand, rails, rocks) and redraw them only on resize or when the box changes;
  - cap the number of soft shapes.

## Testing expectations

For every scene:

- **Characterisation goldens** land first and pass before and after the extraction.
- **The sim's tests,** moved or new, cover what the smooth tests cover today.
- **Pixel tests:**
  - it paints something at typical sizes, and nothing at sizes where the smooth one draws nothing;
  - it never paints inside the calendar box after export;
  - for scenes that hide art whole when it doesn't fit (harbor, train, container, coast), it hides it whole;
  - a scene-specific check, for example:
    - the sun is in the upper third;
    - the moon's lit side matches the phase;
    - the pile's height follows the hour;
    - a fish faces its direction of travel;
    - coast's New Year paints fireworks;
  - light, where there is any: a lit thing near the source is brighter or warmer than the same thing far away;
  - `Smooth()` returns a renderer that continues the same state: its glyphs equal `smooth.NewFrom(sim)`'s for the same sim.
- **Frame cost** at 200×60 and 8 px per cell.
- **TUI:** `newScene(name, pixel)` is a pixel scene for each of the eleven, and the grid four still fall back to smooth.

## User checkpoints

There's one preview per group, in Ghostty, in a tmux pane and in the popup:

1. **Group 1:**
   - rain with a gust;
   - starfield with a comet;
   - sky at sunrise, noon, dusk and night with a moon;
   - flow.
2. **Group 2:**
   - lava;
   - hourglass early and late in the hour;
   - aquarium.
3. **Group 3:**
   - harbor and train with something passing;
   - container hopping;
   - coast on an ordinary day and at New Year.

The user signs off on each group before the next starts. Their tuning (light strength, shapes, and keeping or dropping the aquarium's light shafts) is folded in before moving on. **The final whole-branch review runs after group 3.**

## Settled details *(Claude's calls, from the builder check)*

- **Box-driven state.** Some braille scenes decide things from the box in `Glyph` or `render`: whether art fits, lanes, hops. Any of that which changes *state* moves into the sim's `SetBox(b)`, with the exact rule it has today. Smooth's `Glyph` calls `SetBox` at the same moment it learns the box now, and pixel's `Paint` calls it first.
  - If such state turns out to depend on the call's timing, the goldens will catch it. The fix is then to make `SetBox` idempotent for an unchanged box.
  - Logic that only decides *drawing* (for example "return 0 when there's no room") stays in each renderer.
- **Coast's fireworks.** `internal/sim/coast` holds the `*eventart.Fireworks` from `internal/smooth/eventart`, exactly as `internal/treesim` already does.
  - That dependency is accepted for consistency. Moving the fireworks simulation into its own package is out of scope.
  - Pixel coast draws fireworks with `internal/pixel/fx` from `Bursts()`. Smooth coast's `Glows()` tint stays a smooth-only effect, because fx draws its own glow.
- **`NewFrom(sim)` shares the pointer**, as trees does. The oversize-frame fallback replaces the pixel scene with the returned smooth one, so only one of them ever steps the sim.
- **Seeding.** Each sim owns all its seeding: starfield's comet RNG and coast's fireworks seed included. Its constructor is `New(w, h, rng)`, and it draws in today's order.
- **Clock and sizes.**
  - Hourglass's `HourFraction` and sky's moon phase and sun arc live in the sim.
  - `Height` and `MinWidth` constants move to the sim and are re-exported by the smooth package.
  - Sprite *sizes* the stepping needs move to the sim. Sprite *pixels* stay in the renderers.
- **Goldens** are files under each smooth package's `testdata/`, as trees' are. They guard smooth output only. Pixel tuning and `internal/pixel/art` can't touch smooth output, so no extra guard is needed.
- **Light tests** compare region averages after export, not single pixels.

## Left to the builder

- Each sim's exact API: methods or a snapshot.
- Pixel shapes, colours and constants within the descriptions above.
- Caching and sampling choices to meet the budget.
- Whether a shared helper (for example soft-streak or cloud drawing) goes in `internal/pixel/art`.

## Approaches considered

- **A.** Pixel renderers read the smooth scenes' state through new read-only accessors. This is quicker, but the pixel code depends on the braille packages' internals.
- **B (chosen by the user, as the cleaner one).** One simulation package per scene, with smooth and pixel renderers over it. It's about 30–50% more work, mostly careful moving of code, and is guarded by characterisation goldens recorded first.
- **C.** One generic renderer that turns braille dots into soft pixel dots. It's very cheap, but it looks like blurred braille, so it misses the point.
