# Pixel holidays

**Date:** 2026-12-13
**Status:** For the user's approval
**Builds on:** `2026-12-13-pixel-backgrounds-design.md` and `2026-12-13-pixel-trees-design.md`. Everything there still holds.

## Summary

Every holiday gets pixel art, in both pixel backgrounds. In pixel style, no holiday falls back to the braille art any more.

- **Seasons:** the 12 holidays that still hand off get pixel art, joining Christmas. They are Diwali, New Year, Onam, Halloween, birthday, Vishu, Holi, Sankranti, Independence Day, Eid, Lunar New Year and Valentine's.
- **Trees:** the 5 holidays that still hand off get pixel art, joining Christmas. They are Diwali, New Year, Onam, Halloween and birthday.

## Why

The user ran the trees preview, saw that Diwali was "still old", and asked for "everything". *(They chose "Everything" over "trees' 5 only" or "Diwali only".)*

They chose **one batch with one preview at the end** (A). The other option was a preview after each group of artworks. At that preview they get one page showing every holiday side by side.

## Goals

- Each holiday's pixel art is the same idea, in the same place, as its smooth version, and is clearly more realistic.
  - The ideas and placements the user signed off for classic and smooth carry over.
  - Each holiday is recognisable at a glance.
- **Seasons:** each art keeps its smooth `Bounds()` and hides as a whole when that region touches the calendar box.
- **Trees:** each holiday's things sit where the shared simulation puts them, so pixel and smooth trees agree on positions and timing.
- Smooth and classic output stay byte-for-byte unchanged (the goldens guard it).
- The per-frame cost stays within the budget (under 25 ms at 200×60, 8 px per cell) on every holiday.

## Non-goals

- New holidays, or changed dates, placements or ideas.
- Changes to the holiday rules: which background celebrates what, and the Random event-day pick.
- Removing the handoff mechanism. It stays as the path for any future holiday that has no pixel art yet. *(Claude's call.)*

## Anti-goals

Everything from the earlier specs still applies. Also:

- **Art that's louder than its smooth version.** Fireworks, Holi powder and Diwali flames are bright by nature. They still sit under the 0.75 opacity cap and must stay calm behind a calendar.
- **Pixel and smooth trees disagreeing on where or when something happens.** That includes the bat's flights, spider drops, firework bursts and diya flicker.

## Light *(Claude's call, accepted in conversation)*

- **Local glows.** These get a soft glow of their own colour, like the Christmas bulbs, and don't tint anything around them:
  - Diwali lamp flames;
  - the jack-o'-lantern's inner light;
  - the Vishu nilavilakku flames;
  - Eid's lanterns;
  - Lunar New Year lanterns;
  - firework bursts;
  - birthday candles.
- **The street lamp** in trees stays the only light that warms its surroundings. Its colour follows the simulation's `Glow()`: warmer at Diwali, eerie green at Halloween, as smooth already does.

## Fireworks: a shared pixel effect

Bursts appear in seasons' New Year and Diwali (and wherever the smooth arts use `fireworks`), and in trees' New Year sky.

- **Simulation reuse.** Pixel art reuses the smooth fireworks **simulation** and only draws it differently, so bursts happen at the same times as smooth. Changes in `internal/smooth/eventart/fireworks.go`, additions only (no change to drawing or random draws):
  - an exported read-only view of the bursts, for example `(*Fireworks).Bursts() []Burst` with `Burst{X, Y, R, Spin float64; Col scene.RGB; Grow, Fade float64; Sparks int}`. It carries everything `draw` uses: the centre and radius in cells, the expansion 0..1, the fade 0..1, the droop and the spark count. The builder chooses the exact fields from what `draw` reads.
  - an exported constructor taking colours, for example `NewFireworksColors(rng, maxR, cols...)`, so pixel arts can use the same palettes as their smooth counterparts (Diwali's colours, New Year's).
- **A pixel renderer.** A shared pixel package, for example `internal/pixel/fx`, draws a burst view. Each spark is a small bright disc with a short fading trail toward the centre and a soft glow. Spark positions follow the smooth `draw` geometry: the spin, the droop and the fade order.
- **Trees' New Year sky** draws `sim.Sky()` patches with this renderer.

## Seasons: 12 pixel arts in `internal/pixel/eventart`

For each holiday:

- Same `Bounds()` as `internal/smooth/eventart`. The tests compare against the smooth art at two sizes, as Christmas does.
- The same motion constants and timings, copied with a comment naming the source.
- Drawn with real shapes, gradients and glows.

| Holiday | Smooth idea (kept) | Pixel treatment |
|---|---|---|
| Diwali | a row of diyas along the bottom edge with flickering flames, and the odd small burst | terracotta clay lamps with rim highlights; teardrop flames that flicker in shape and glow; shared fireworks bursts |
| New Year | a band of fireworks across the top edge | shared fireworks, with sparks, trails and glow |
| Onam | a round pookalam in the bottom-left corner that gains rings day by day | concentric rings of soft petal shapes in the smooth ring colours, with the rings growing by day as smooth does |
| Halloween | a jack-o'-lantern in the bottom-left with one or two bats (spiders are trees-only) | the round, ribbed pumpkin from the trees branch, with carved face light and a glow; a bat with webbed wings, beating |
| Birthday | a cake in the bottom-right with flickering candles, and confetti | a layered cake with icing, candles with glowing flames, and confetti as small tumbling rectangles |
| Vishu | a lit nilavilakku in the bottom-right with golden konna (cassia) clusters | a brass lamp with a gradient body and flames, and hanging clusters of yellow blossoms |
| Holi | soft bursts of coloured powder that puff out, hang and fade | soft, overlapping, low-alpha clouds of colour that expand and fade |
| Sankranti | diamond kites bobbing in the upper half of a column | kites as diamond polygons with a cross spar and tails that ripple, with strings |
| Independence Day | a flag on a pole in the top-left corner, three bands, waving | a pole and a cloth with three bands and the wheel, rippling as smooth's wave describes, with subtle shading on the folds |
| Eid | a pale crescent in the top-right with a few brass lanterns | a soft-edged crescent with a faint glow; brass lanterns with warm light |
| Lunar New Year | a band across the top edge (lanterns) | red lanterns with gold tassels and a warm glow, swaying |
| Valentine's | hearts rising slowly up a column on the right | soft heart shapes rising and swaying, fading as they go |

Exact shapes and constants are the builder's call within the table, shown at the checkpoint.

`eventart.Kinds()` then lists all 13. Pixel seasons' handoff never triggers for a known holiday.

## Trees: 5 holidays in `internal/pixel/trees`

Each holiday draws the simulation's state (`internal/treesim`) where smooth trees draws it:

- **Diwali:**
  - diyas along the ground at `sim.Diyas()`, as clay lamps with flickering flames and a local glow each;
  - the street lamp is warmer, through `Glow()`.
- **Onam:**
  - the pookalam at the ground position smooth uses (`sim.Pookalam()` gives its growth), as petal rings;
  - falling petals instead of leaves (the simulation's `Look` already switches the fall colours), drawn as petals.
- **New Year:**
  - the festoon (already drawn for Christmas) with New Year's bulbs and no star, as smooth does;
  - fireworks in `sim.Sky()` patches with the shared renderer.
- **Halloween:**
  - the jack-o'-lantern at `sim.Pumpkin()`, with its light;
  - spiders on silk threads at `sim.Spiders(i, t)`;
  - the bird drawn as a bat (flying wing beat; hanging upside down when perched), following the smooth `batDots` poses;
  - the street lamp green, through `Glow()`.
- **Birthday:** balloons on strings and the cake from `sim.Birthday()`.

After this, `Painting()` is true on every holiday. The handoff path stays in place but no known holiday triggers it.

## Builder's questions, settled *(Claude's calls)*

1. **Fireworks layering.**
   - `internal/pixel/fx` may import `internal/smooth/eventart` for the burst view.
   - The renderer draws onto a `pixels.Canvas`, so it knows the cell size and sizes sparks, trails and glows in pixels.
   - The burst view exposes its phase (its grow and fade fractions), so the renderer can draw a flash while a burst is young.
2. **Fireworks in seasons arts.**
   - Pixel Diwali and New Year drive a smooth `Fireworks`, built with `NewFireworksColors` using the same palette and `maxR` as their smooth counterparts, and stepped with `Step(dt, rate)` at the smooth rates.
   - Exporting any further constant or read-only accessor that the pixel side needs from `internal/smooth/eventart` is allowed, as long as it's a pure addition with no change to smooth behaviour or random draws.
3. **What "the same times as smooth" means.** For **trees** it's exact, because the simulation is shared. For **seasons**, the pixel arts copy smooth's constants and timings, but they may restructure their code and needn't reproduce smooth's random draw order. There's no state-equality test for seasons arts; parity there is visual.
4. **Budget before polish.** Every holiday must stay under the frame budget. If one doesn't, first reduce layers, particle counts or glow radii while keeping the look's character, then report what was traded. The looks are reviewed at the checkpoint.
5. **Seasons Halloween** has bats only. Spiders appear in trees only.

## Testing expectations

- **Seasons arts.** For each of the 12, as Christmas has:
  - bounds match smooth;
  - paints only inside its bounds;
  - hides whole when touching the box;
  - something changes over time (where the art animates);
  - too small paints nothing.
  - `Kinds()` lists 13.
- **Fireworks:**
  - `Bursts()` reflects `Step`: a burst appears after launch, expands, then fades and is removed;
  - adding the accessor and constructor leaves smooth output unchanged (goldens, plus the existing eventart tests);
  - the pixel renderer paints within the burst's radius.
- **Pixel seasons:** on every holiday date, `Painting()` is true and the art's region has lit pixels.
- **Pixel trees.** For each of the 5:
  - `Painting()` is true;
  - lit pixels appear where the simulation puts the holiday's things (diyas, pookalam, pumpkin, spiders, balloons and cake, sky patches);
  - at Halloween the bird's pixels are in the bat colour;
  - a test of positions matching smooth: on each holiday, the braille renderer on the same `Sim` draws its things in the same cells that pixel lights. Check this coarsely: every cell where smooth draws a holiday-specific colour has lit pixels in pixel.
- **Frame cost:** the TUI frame-cost test runs on the heaviest holiday per background (trees New Year with fireworks and festoon; seasons Holi or New Year) and stays under budget.
- **No regressions:** smooth and classic goldens unchanged; `go test ./... -race` passes.

## User checkpoint

- One preview stop at the end.
- **A contact sheet:** one page (published as a private artifact) showing a rendered preview of every holiday in both backgrounds, at 100×30 with a calendar box, labelled.
- **Commands** to run any holiday live (`--bg-time <date>`), in Ghostty, a tmux pane and the popup.
- The user signs off on the look, then the final whole-branch review covers all three plans.

## Left to the builder

- The fireworks burst view's exact fields.
- Each art's shapes, palettes (based on smooth's) and constants.
- How the arts are grouped into tasks.
- Small shared drawing helpers (flame, lantern, petal), if two or more arts use them.

## Approaches considered

- **Sequencing (the user chose A):**
  - A. One batch with a single preview at the end, plus a contact sheet.
  - B. A preview after each group of artworks.
- **Fireworks:** reuse the smooth simulation behind a new read-only view (chosen, so timing matches smooth and trees' sky is shared), or write a separate pixel fireworks simulation (rejected: it would duplicate the logic, and trees' sky already runs the smooth one).
- **Light:** local glows for flames, lanterns, bursts and candles, with only the street lamp warming its surroundings (chosen, consistent with the trees spec). The alternative, many light sources each warming nearby things, was rejected: more cost and louder scenes.
