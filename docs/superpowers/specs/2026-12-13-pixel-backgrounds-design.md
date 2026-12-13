# Pixel backgrounds

**Date:** 2026-12-13
**Status:** For the user's approval

## Summary

This adds a third background style, **pixel**. Pixel backgrounds are real images, drawn with the kitty graphics protocol under the calendar text.

- `--bg-style pixel` (or `bg-style = "pixel"` in the config) selects it. Classic stays the default, and smooth is unchanged.
- It works in kitty and Ghostty, both directly and inside tmux, including tmux popups.
- Where pixel can't run, it falls back to **smooth** with no error.
- The render resolution is configurable: `--bg-ppc`, pixels per cell column, default **8**.
- The first background is **seasons**: winter snow, spring petals, summer fireflies and autumn leaves, plus the **Christmas** art.
- The other 12 holidays and the other backgrounds get pixel versions later, one at a time.

## Why

The user wants the background animations to look more realistic. Braille dots allow sub-cell motion, but each cell holds only one colour and the shapes stay blocky. Pixels allow anti-aliased shapes, gradients, soft glows and alpha blending.

The smooth-backgrounds spec (2026-10-20) deferred image protocols "to a possible later project". This is that project.

A throwaway spike settled feasibility and look; it was not committed. It drew rain, a swaying tree, a street lamp with warm light and fireflies, as one image under a fake calendar, at 30 fps. The user ran it in Ghostty, in a tmux pane and in a tmux popup, and said it "looks good".

The user mostly uses Ghostty or kitty, inside tmux 3.8. They open tcal as a full-screen `display-popup` (`prefix t`). Their tmux config already sets `allow-passthrough on`.

## Goals

- Seasons in pixel style looks clearly more realistic than smooth, at about 30 fps, in Ghostty and kitty.
- It works the same in a plain terminal, a tmux pane and a tmux popup.
- There is no flicker and no cursor blips.
- It never breaks a terminal that can't show images. Those terminals get smooth, exactly as if `--bg-style smooth` had been given.
- Classic and smooth output stay byte-for-byte as they are.

## Non-goals

- Pixel versions of backgrounds other than seasons, and of holidays other than Christmas. These are later work.
- Terminals other than kitty and Ghostty, such as WezTerm, iTerm2, Konsole or sixel terminals. They fall back to smooth. Adding one later is a detection change plus testing.
- Transfer through temp files or shared memory. Frames go inline, which also works over SSH.
- Print mode.
- Making pixel the default style.

## Anti-goals (a failure even if it technically works)

- **The calendar is harder to read.** All the existing rules hold:
  - the background is dim;
  - nothing is drawn inside the calendar box plus padding, except in blank cells through `--bg-behind` (see below);
  - holiday art hides as a whole rather than being clipped.
- **Flicker or a blinking cursor**, in any of the three setups. The spike hit both inside tmux; the fixes are under "tmux" below.
- **Placeholder junk or stray escape text** on any terminal. This includes tmux sessions with a client already attached from a terminal without image support when tcal starts. A client that attaches *after* startup is an accepted limitation (see "Choosing pixel").
- **Any change to classic or smooth output**, including the default run.
- **Leftover images** after tcal exits or is suspended.

## How it looks

### Drawing

- Pixel scenes draw on a **pixel canvas**: an RGBA buffer with float positions, anti-aliased shapes (discs, round-capped lines, polygons), soft glows and alpha blending. The spike's canvas is the model: premultiplied float RGBA, round-capped segments by distance, quadratic-falloff glows.
- The canvas is `cols × ppc` pixels wide and `rows × ppc × (cell height / cell width)` tall. The terminal scales the image to the screen.
- The cell's pixel size comes from `TIOCGWINSZ`. If the terminal reports no pixel size, assume a 1:2 cell.
- **Dimness:** every pixel's opacity is capped at **0.75**, the same factor as smooth's `keepFactor`. The image is composited over the terminal's own background by the terminal, so it dims the same way on dark and light themes.

### Seasons

- **Winter:** snowflakes as soft discs of varied size and depth. Bigger ones are nearer, brighter and faster. They sway as they fall.
- **Spring:** petals as small tilted ellipses that tumble and drift right on the breeze.
- **Summer:** fireflies as small cores with a soft glow that blinks, wandering slowly.
- **Autumn:** leaves as small leaf shapes in the existing autumn colours, rotating as they sway and fall.
- Densities, speeds and colours start from the smooth scene's constants. Each season follows the shown month, as today.

### Christmas

- The same idea and placement as smooth's Christmas: a three-tier pine with a gold star and twinkling lights, in the same corner region, hidden when that region touches the calendar.
- It's redrawn for pixels:
  - tiers with soft, slightly irregular edges and two-tone shading;
  - a bark trunk;
  - a star with a gentle glow;
  - lights as tiny discs with glows that pulse and crossfade colours, at the same rhythm as smooth.
- Snow falls as on any winter day.

### Other holidays, for now

- On a holiday that has no pixel art yet, the pixel style hands the **whole background to smooth for that day**, so nothing looks mixed. *(Claude's call, accepted by the user in conversation.)*
- When the holiday ends, pixel style returns.
- Each later holiday port removes its day from this rule.

### Motion

- About 30 fps, advancing by measured elapsed time, the same as smooth's `Stepper`.

## How it reaches the terminal

*(The user chose this: approach 1, "the image goes out on its own through the shared writer". It was picked as the best performer, because image bytes never pass through Bubble Tea.)*

- Bubble Tea keeps drawing the text, through its own renderer, as today.
- The background image goes **directly to the terminal** through the output writer that tcal already installs (`tui.NewSyncWriter`).
  - That writer gains a lock, so a Bubble Tea flush and an image write never interleave.
  - It also gains an image call the model uses each background step.
- Each image write is one self-contained, synchronized block:
  - outside tmux: synchronized-output begin, save cursor, home, the kitty command chunks, restore cursor, synchronized-output end;
  - inside tmux: the same, inside one passthrough (see below).
- **Kitty command.** Transmit-and-display (`a=T`) of 32-bit RGBA, zlib-compressed (`o=z`) and base64-encoded in 4096-byte chunks.
  - It reuses one image id and one placement id, re-sent every frame.
  - It's scaled to the full terminal with `c=<cols>,r=<rows>`.
  - It doesn't move the cursor (`C=1`).
  - It asks for no replies (`q=2`), so nothing arrives on stdin for Bubble Tea to read as keys.
- **Outside tmux.** The placement sits **under the text** (`z=-1`). Text cells draw over it, and empty cells show it.

### Inside tmux

The spike found three things, each confirmed against tmux 3.8's source:

1. **Passthrough.** tmux drops kitty commands unless each is wrapped in `ESC P tmux; … ESC \` with inner escapes doubled, and `allow-passthrough` is on.
   - In a popup there is no pane, so tmux reads the *global* window option.
2. **Unicode placeholders.** tmux doesn't know about forwarded images, so a direct placement wouldn't clip to the pane or disappear on window switches. Instead:
   - the image gets a **virtual placement** (`U=1`);
   - tcal prints U+10EEEE in every background cell, carrying row and column diacritics (kitty's `rowcolumn-diacritics` table) and a foreground colour that encodes the image id (`38;5;<id>`, so the id stays under 256);
   - in each row, the first placeholder carries both diacritics and the rest inherit them from their left neighbour.
   - These are ordinary text to tmux, and they don't change between frames, so Bubble Tea's line diff sends almost nothing.
3. **One passthrough per frame, with synchronized output inside it.** After *every* passthrough, tmux's `tty_invalidate` shows the cursor and homes it, and passthrough bypasses tmux's own synchronized output.
   - One passthrough per frame per chunk caused both cursor blips and image flicker.
   - Wrapping the whole frame (sync begin, all chunks, sync end) in **one** passthrough fixed both in the spike.

**Limits inside tmux:**
- tmux caps one passthrough at its input buffer size (1 MB by default). A frame larger than about 1 MB once encoded must not be sent. Skip the frame, and if that keeps happening, fall back to smooth.
- `--bg-behind` doesn't apply inside tmux (see below).

### Where placeholders go

- Placeholder cells are produced in the place `overlay()` produces glyphs today: every margin cell outside the calendar box.
- Rows and cells containing calendar text keep their text.
- The placeholder pattern depends only on the terminal size and the box, so it's rebuilt only when either changes.

## `--bg-behind`

- **Outside tmux:** inside the calendar box, the image shows **only in blank cells**, at the `--bg-behind` opacity, matching smooth's `behind()`. *(The user chose this.)*
  - Cells holding a glyph, and runs with a background or reverse (such as today's block), stay clear.
  - So the image needs a per-cell mask of the box's text cells, taken from the rendered calendar frame. It's rebuilt when that frame changes, at most once a second.
  - Masked cells are cleared to full transparency. Blank box cells are scaled to the `--bg-behind` opacity.
  - `[` and `]` change it live, as today.
- **Inside tmux:** a cell holds either text or a placeholder, so the image can't show behind text. `--bg-behind` has no effect there.
- *(Claude's call: this keeps the option meaningful where it can be, and silent where it can't.)*

## Choosing pixel, and falling back

Pixel runs only when **all** of these hold; otherwise the run behaves exactly as `--bg-style smooth`:

- A background is enabled, and its pixel version exists. Today that's `seasons`; any other name uses its smooth constructor, the way smooth reuses classic for `life`.
- Colour is on. `--no-color`, `NO_COLOR` and `--bg-color=false` mean smooth.
- `--bg-palette` wasn't explicitly set to `ansi`. Pixel is always 24-bit. With `auto`, passing the kitty or Ghostty check below counts as true colour, even if `COLORTERM` is unset (tmux can drop it). *(Claude's call.)*
  - When pixel falls back, smooth runs with the palette mode `auto` resolves to as usual, so the fallback is byte-identical to `--bg-style smooth` with the same flags and environment.
- **The terminal supports kitty graphics.** *(Claude's call)* The check is by environment, not by query, because Bubble Tea owns stdin and a query reply would arrive as keys.
  - **Outside tmux:** `TERM` is `xterm-kitty` or `xterm-ghostty`, or `TERM_PROGRAM` is `ghostty`, or `KITTY_WINDOW_ID` is set.
  - **Inside tmux** (`TMUX` is set):
    - **every** client in `tmux list-clients -F '#{client_termname}'` is `xterm-kitty` or `xterm-ghostty` (a popup's or pane's session may have several);
    - and `tmux show -gv allow-passthrough` is `on` or `all`.
  - A client that attaches from another terminal **after** tcal started isn't detected. That's an accepted limitation; README notes it. *(Claude's call.)*
- The env checks run once at startup.

## Configuration

- `--bg-style classic|smooth|pixel`, and the same config key. Classic stays the default.
- `--bg-ppc N`, and the `bg-ppc` config key: pixels per cell column, **default 8**. *(Name: Claude's call.)*
  - The allowed range is 2–32. Out of range is an error naming the value, like other flags.
  - It only matters in pixel style.
- `--init-config` writes the new key with its default.
- Flag beats config, as for every key.

## Lifecycle

- On start: nothing extra. The first background step sends the first frame.
- On resize: the canvas, scene and placeholder pattern are rebuilt for the new size. The next frame replaces the image.
- On exit (normal, Ctrl-C, or error): delete the image (`a=d,d=I,i=<id>`, through passthrough in tmux) **before** Bubble Tea leaves the alternate screen.
- On suspend (Ctrl-Z), if tcal supports it: the same delete. On resume, the next frame re-sends it.
- Changing the shown month or the date cursor changes the season or event as today. The next frame reflects it.

## Performance

- The spike measured about 2–9 ms to draw a frame (a heavier scene than seasons) and about 1–2.5 ms to encode, at 6 px per cell, 80×24.
- At 8 px per cell, frames have about 1.8× the pixels. Seasons is sparse, so drawing should be lighter.
- Drawing and encoding run on the Bubble Tea event loop at first.
  - If a 200×60 terminal at the default 8 px per cell can't hold 30 fps there, move drawing and encoding to a worker goroutine that hands finished frames to the writer.
  - This is in scope if needed.
- Only the changed region of the canvas needs clearing and redrawing. Whether to optimise that way is the builder's call.

## Package layout *(Claude's call, adjustable by the builder)*

- `internal/pixels`: the pixel canvas, as `internal/dots` is for smooth.
- `internal/pixel/seasons`: the pixel seasons scene.
- `internal/pixel/eventart`: pixel holiday art, Christmas first, with the same `Region`, `Touches` and hide-whole rules as `internal/smooth/eventart`.
- `internal/kitty` (or inside `tui`):
  - command encoding (chunks, zlib, base64);
  - passthrough wrapping;
  - placeholder rows;
  - support detection.
- `internal/tui`:
  - the pixel registry entries and the fallback;
  - the writer's lock and image call;
  - placeholder emission in `overlay()`.
- **The scene interface.** Pixel scenes implement `scene.Scene` (so the rest of the TUI is unchanged), plus a new optional interface. For example, `Draw(c *pixels.Canvas, b scene.Box)` is called once per step. Their `Glyph` returns 0.

## Testing expectations

- **Classic and smooth unchanged:** the existing golden and frame tests pass untouched.
- **Encoding:**
  - command headers, chunking (`m=1`/`m=0`) and base64 round-trip;
  - passthrough wrapping doubles every ESC and yields exactly one passthrough per frame;
  - the 1 MB guard.
- **Placeholders:**
  - every margin cell gets one;
  - the first in each run carries the right row and column diacritics;
  - none land inside the box;
  - the frame width stays correct for Bubble Tea's width measuring (`lipgloss.Width` counts each placeholder plus diacritics as one cell).
- **Writer:**
  - concurrent Bubble Tea flushes and image writes never interleave inside a sequence (a race test);
  - every image write is wrapped in synchronized output and saves and restores the cursor.
- **Fallback:** each condition in "Choosing pixel" selects smooth, and selects it byte-identically to `--bg-style smooth`.
- **Detection:**
  - environment combinations, including tmux with and without passthrough;
  - the tmux calls are stubbed.
- **Scenes:**
  - nothing is drawn inside the box, unless `--bg-behind` is on. Then only blank box cells, never glyph or highlighted cells;
  - opacity is never above 0.75;
  - Christmas hides whole when its region touches the box;
  - each season appears for its months;
  - an unported holiday hands over to smooth for its day;
  - a frame-time budget test at 200×60, 8 px per cell.
- **Config:** `--bg-style pixel`, `--bg-ppc` range and precedence, and `--init-config` output.

## User checkpoint

Before the final review, there is **one preview checkpoint**. Execution stops and hands over.

- The user runs pixel seasons in each season (via `--bg-time`) and on a Christmas date. They check it in Ghostty, kitty if available, a tmux pane and the `prefix t` popup.
- The user signs off on the look. Art changes after sign-off get their own review.

## Left to the builder

- Canvas API details and shape primitives.
- Exact art: shapes, palettes and motion constants within the descriptions above, shown at the checkpoint.
- Whether drawing moves to a worker goroutine (see Performance).
- README:
  - the pixel style, `--bg-ppc`, supported terminals and tmux needs (`allow-passthrough on`);
  - the attached-client limitation;
  - the smoke checklist.

## Approaches considered

How the image reaches the terminal, next to Bubble Tea:

1. **Image written directly through the shared output writer (chosen).** Bubble Tea handles only text that barely changes. The image goes out in its own synchronized block. The costs are a lock between the two writers and a save and restore of the cursor. Chosen as the best performer.
2. **Image command inside Bubble Tea's view.** Rejected:
   - each frame would push a ~100 KB string through Bubble Tea's width measuring, trimming and line diff;
   - trimming risks cutting a command;
   - frames would be tied to Bubble Tea's redraw timing.
3. **A separate process or goroutine owning the terminal.** Rejected: more machinery than 1, with no gain.

Scope of holiday art (the user chose **A**, all holidays redrawn in pixels, with Christmas first because it's current). Also considered:
- **B:** braille holiday art over pixel particles. It looks mixed.
- **C:** pixel style hands holidays to smooth permanently until each is ported. This survives only as the interim rule for unported holidays.
