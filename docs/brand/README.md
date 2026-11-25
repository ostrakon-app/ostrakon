# Ostrakon brand files

The shard says "Ostrakon": the pottery fragment an Athenian scratched a name on.
The engraving says "count": four strokes and the slash, the way an assembly
counted shards. Straight breaks, solid strokes with round ends.

Source of truth for the geometry: the design sheet (`Ostrakon Brand`) and the
`OstrakonMark` and `OstrakonWordmark` components. Shape A (the "Eclat") is the
primary symbol. Shapes B and C exist in the sheet for editorial variations and
are not shipped here.

## Files

```
docs/brand/
  generate.py                      regenerates everything below
  symbol/
    ostrakon-symbol-dark.svg       #e07a4f
    ostrakon-symbol-light.svg      #b14d24
    ostrakon-symbol-black.svg      #000000
    ostrakon-symbol-white.svg      #ffffff
  wordmark/
    ostrakon-wordmark-dark.svg     outlines, no font needed
    ostrakon-wordmark-light.svg
  lockup/
    ostrakon-lockup-horizontal-{dark,light}.svg
    ostrakon-lockup-vertical-{dark,light}.svg
  favicon/
    favicon.svg                    32 grid, follows prefers-color-scheme
    favicon-32.svg, favicon-16.svg dedicated grids, fixed #e07a4f
    favicon.ico                    16 and 32 in one file
    apple-touch-icon.png           180x180, opaque
  social/
    github-avatar-{dark,light}.png 400x400
    social-card-{dark,light}.png   1280x640
    app-icon-{dark,light}-512.png  512x512, rounded corners (22.5 %)
```

`dark` and `light` name the colour of the mark, not the background it sits on:
`dark` is the orange for dark backgrounds, `light` is the darker terracotta for
light backgrounds. The SVG files have no background rectangle.

## Colours

| Name | Hex | Use |
|------|-----|-----|
| Terracotta (dark) | `#e07a4f` | mark and wordmark on dark, 6.3:1 on `#15110e` |
| Warm black | `#15110e` | dark background |
| Terracotta (light) | `#b14d24` | mark and wordmark on light, 5.0:1 on `#fbf7f2` |
| Light clay | `#fbf7f2` | light background |
| Text (dark / light) | `#efe6dc` / `#2a211b` | tagline on the social card |
| Pure black / white | `#000000` / `#ffffff` | monochrome versions |

## Engraving

The strokes are a hole in the shard, not paint in the background colour. In the
SVG files the engraving is an SVG `mask`, so the shard stays transparent where it
is cut and the symbol works on any background (a photo, a coloured card, a
printed page). The design component paints the engraving in the background
colour instead, which only works on the one background it was given.

Every SVG uses `id="e"` for its mask (and `id="t"` for its title). When you
inline several of them in one HTML page, give each its own ids.

## Symbol grids

The symbol has three drawings. They are drawn, not scaled:

| Drawing | Grid | Strokes | Use |
|---------|------|---------|-----|
| full | 64 | 4 bars + slash, 4 u | everything at 24 px and above |
| 32 | 32 | 4 bars + slash, 2.5 u | favicon, 20 to 32 px |
| 16 | 16 | 3 bars (2 u) + slash (1.75 u) | favicon at 16 px, down to 14 px |

## Wordmark

"OSTRAKON" in Geist 600, capitals, converted to outlines. Tracking is 0.2 em with
optical kerning on the open pairs (R-A, A-K, K-O), and no spacing after the final
N so the word centres on its letters. The tight viewBox of the standalone file is
the ink box of the letters.

## Lockups

The clear space is x = H / 4, where H is the height of the symbol box (64 units).
It applies on all four sides and between the symbol and the text. The lockup SVGs
include this clear space in their viewBox, so nothing else needs to be added around
the file.

- Horizontal: wordmark height 0.42 H, centred on the symbol.
- Vertical: wordmark height 0.28 H, centred under the symbol.

For a site header or a README where the file is placed in a flush row, crop the
viewBox by x on each side or use the inline symbol next to a text title.

## Minimum sizes

| Element | Minimum |
|---------|---------|
| Symbol, full drawing | 24 px high |
| Favicon drawings | 16 px (16 grid), 32 px (32 grid) |
| Wordmark alone | 12 px type size |
| Horizontal lockup | symbol 32 px high |
| Vertical lockup | symbol 48 px high |

## Do not

- stretch, skew, rotate or outline the symbol
- recolour the mark or the wordmark outside the palette above
- add a shadow, a glow, a bevel or a gradient
- put the engraving back in a colour: it must stay a cut-out
- swap the wordmark for another typeface, re-space the letters, change the case
- use the full drawing as a favicon, or scale the 16 and 32 drawings up
- place the mark on a background where it falls under 3:1 contrast
- crowd the clear space with other elements
- redraw the symbol, use shapes B or C as the logo

## Regenerate

```sh
python3 -m venv .venv && . .venv/bin/activate
pip install fonttools brotli uharfbuzz
python3 docs/brand/generate.py \
  --font path/to/@fontsource-variable/geist/files/geist-latin-wght-normal.woff2
```

The script also needs `rsvg-convert` and ImageMagick (`magick`) on the PATH. It
rewrites every file in this folder. SVG output is deterministic; PNG and ICO bytes
can differ between librsvg versions. Check the SVG files with `xmllint --noout`.

The Geist font is licensed under the SIL Open Font License; the outlines in the
SVG files are derived from it.

## Where the files are used

- `web/public/`: favicon set, copied from `favicon/`. The in-app logo is the
  `Logo` component, an inline version of the full drawing.
- The site repository carries the same files in its theme package and in the
  `public/` folders of the two apps.
