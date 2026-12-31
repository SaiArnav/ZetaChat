# Two domains, moving stickers, and a light screen

Asked for by the owner on 2026-12-31, in one phase, on main. The design calls below are mine.

## Why
"Stop reaching for the phone." The Sukuna theme lagged on a Windows laptop, stickers stood still,
names were cut. A second special theme, Gojo, gets the same treatment as Sukuna.

## What stays
One layout for all themes: a theme moves nothing and covers no word. `internal/graphics` alone draws.

## Speed
- Only changed cells are sent, found by comparing the text of a row with what is on the glass
  (`internal/graphics/cells.go`). A character of doubtful width still draws the whole row.
- The background is a loop of ready-made frames. It moves at most 4 times a second, and not at all
  while someone types, scrolls, has a popup open, or looks at another window.
- Setting "Animation": full, reduced (only the figure moves, and only when something happens), off.
  An old `reduced_motion: true` becomes off.

Considered: a timer per part (more wake-ups), pictures for the background (sixel cannot lie behind
text on Windows Terminal), cells (chosen: cheap, works everywhere, text stays text).

## Domains
A domain is a background, a figure and what typing does. Both are drawn by `tui/domain.go`.
- The background only touches cells whose plane is the theme's own background. Under a letter the
  colour is limited so that the letter keeps 4.5:1. Beside a photo nothing is painted.
- Sukuna: a dark shrine with a stepped roof, red haze, embers that rise. Sending cuts a slash.
- Gojo: dark space, stars, a ring of light round a black middle. Sending sends a ring outwards.
- Home has the whole scene; a chat has the lower part, dimmed.
- Typing raises a level from 0 to 8, one step per few keys; 1.5 s without a key lets it fall. The
  figure goes from standing, to the sign, to the open domain, with an aura that grows.

## Figures
Original small characters with a big head, drawn by code (`internal/figure`): a cursed king in
crimson and black, and a void sorcerer in white and blue. Nobody's artwork is copied. The owner's
own picture goes to `~/.zetachat/sukuna.png|.gif` or `gojo.png|.gif`; it never leaves the computer.
Where a terminal has no pictures, the same figure is made of half blocks.

## Stickers
WebP, GIF and PNG animations play from their own frames; Lottie (.tgs) through a small renderer;
WebM through ffmpeg when it is installed. Three rounds, then they rest; choosing one starts it again.

## Not wanted
No artwork of others in the repository. No animation that costs typing. No second layout.
