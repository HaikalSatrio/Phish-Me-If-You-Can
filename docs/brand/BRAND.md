# Brand

## The idea

A phishing message needs a reason to be believed. PMIYC finds the public details that supply that reason and removes them, so the hook has nothing to catch on. Every mark is a **broken hook**: the bend is cut, and the point no longer meets the shank.

## Assets

| File | Use |
| --- | --- |
| `web/logo.svg` | The mark alone (P-hook). One colour, `currentColor`. Inline it so it inherits the text colour. In an `<img>` it renders black. |
| `web/mark.svg` | App tile: the mark on a `#050505` rounded square. Used as the favicon. |
| `web/apple-touch-icon.png`, `web/icon-512.png` | Raster tiles for home screens and app manifests. |
| `docs/brand/icon-1024.png`, `docs/brand/icon-2048.png` | Large tiles for submissions and slides. |
| `docs/brand/wordmark-on-dark.svg`, `wordmark-on-light.svg` | Primary wordmark. The P and the i are broken hooks. |
| `docs/brand/stacked-on-dark.svg`, `stacked-on-light.svg` | The mark above the wordmark, which then uses a plain P. |
| `docs/brand/banner-dark.png`, `banner-light.png` | README hero with the tagline. |

The wordmark SVGs set the text in Georgia, so they depend on that font being installed (it is on Windows and macOS). Use the PNG banners where the font can't be relied on, for example on GitHub.

## Mark

- 24 px grid, 2.25 stroke with round caps and joins.
- The stem of the P is the shank of the hook. The tail breaks at the bottom of the bend.
- Minimum size is 16 px (the favicon). Below 24 px, use the tile (`web/mark.svg`) instead of the bare mark.
- Clear space on every side is at least a quarter of the mark's height.

## Wordmark

- Georgia Regular, letter-spacing -0.045em, matching the title on the local UI.
- The P and the i are drawn glyphs. Their tails hang below the baseline so the word still reads "Phish". The CSS for live text is in `web/experience.css` (`.wm`, `.wm-p`, `.wm-i`).
- Don't use the hooked P in the wordmark next to the standalone mark. In that case use the stacked lockup, which has a plain P.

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
- Put the mark next to offensive phishing imagery. The tool is defensive and consent-based.
