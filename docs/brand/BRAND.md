# Brand

## The idea

A phishing message needs a reason to be believed. PMIYC finds the public details that supply that reason and removes them, so the hook has nothing to catch on. The mark is a **broken hook**: the bend is cut clean, and the point no longer meets the shank.

## Assets

| File | Use |
| --- | --- |
| `web/logo.svg` | The mark alone. One colour, `currentColor`. Inline it so it inherits the text colour. In an `<img>` it renders black. |
| `web/mark.svg` | App tile: the mark on a `#050505` rounded square. Used as the favicon. |
| `web/apple-touch-icon.png`, `web/icon-512.png` | Raster tiles for home screens and app manifests. |
| `docs/brand/icon-1024.png`, `docs/brand/icon-2048.png` | Large tiles for submissions and slides. |
| `docs/brand/lockup-horizontal-on-dark.svg`, `lockup-horizontal-on-light.svg` | Primary lockup: the mark beside "Phish Me If You Can" in Georgia. |
| `docs/brand/lockup-stacked-on-dark.svg`, `lockup-stacked-on-light.svg` | The mark centred above the name, for square or narrow spaces. |
| `docs/brand/banner-dark.png`, `banner-light.png` | README hero: the horizontal lockup and the tagline. |

The lockup SVGs set the name in Georgia, so they depend on that font being installed (it is on Windows and macOS). Use the PNG banners where the font can't be relied on, for example on GitHub.

## Mark

- 24 px grid, 2.25 stroke with round caps and joins.
- An eye at the top, a straight shank, and a bend that stops short of closing. The gap sits at the bottom of the bend.
- Minimum size is 16 px (the favicon). Below 24 px, use the tile (`web/mark.svg`) instead of the bare mark.
- Clear space on every side is at least a quarter of the mark's height.

## Lockup

- Name set in Georgia Regular, letter-spacing -0.045em, matching the title of the local UI. Plain letters, no drawn glyphs.
- Horizontal: the top of the hook lines up with the ascenders of the name, so the bend drops just below the baseline. The gap between mark and name is about a fifth of the name's font size.
- Stacked: the mark is centred above the name with a gap of about a third of the name's font size.
- In the local UI the stacked arrangement is used: the mark sits above the page title (`.intro-mark` in `web/experience.css`).

## Colour

The brand is monochrome, like the UI.

| Role | Value |
| --- | --- |
| Ground (dark) | `#050505` |
| Ink on dark | `#efefed` (UI text `#e6e6e4`) |
| Ground (light) | `#f4f4f2` |
| Ink on light | `#141415` |
| Print | `#222` on white |

## Don't

- Add a fish, bait, a line or a catch. The point is that nothing is caught.
- Close the gap in the hook, or rotate or mirror the mark.
- Recolour it in "hacker green" or add an accent colour.
- Redraw letters of the name as hooks, or change the typeface.
- Put the mark next to offensive phishing imagery. The tool is defensive and consent-based.
