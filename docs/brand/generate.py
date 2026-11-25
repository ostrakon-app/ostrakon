#!/usr/bin/env python3
"""Generate the Ostrakon brand files (SVG, PNG, ICO) from the design source.

The output is deterministic: same font, same script, same files.

Requires: fonttools, brotli (to read woff2), uharfbuzz, plus rsvg-convert and
ImageMagick (`magick`) on PATH. The font is Geist (OFL): pass the variable
file shipped by @fontsource-variable/geist, for example
`node_modules/@fontsource-variable/geist/files/geist-latin-wght-normal.woff2`.

    python3 generate.py --font /path/to/geist-latin-wght-normal.woff2

Geometry comes from OstrakonMark.dc.html (shard polygon, engraving paths,
dedicated grids for 32 and 16) and OstrakonWordmark.dc.html (Geist 600,
tracking 0.2em, optical kerning). Text is converted to outlines, so no SVG
file depends on a font.
"""

import argparse
import io
import subprocess
import tempfile
from pathlib import Path

import uharfbuzz as hb
from fontTools.pens.boundsPen import BoundsPen
from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.ttLib import TTFont
from fontTools.varLib.instancer import instantiateVariableFont

# ---- design tokens (Ostrakon Brand sheet) ---------------------------------

DARK = {"bg": "#15110e", "fg": "#e07a4f", "tx": "#efe6dc"}
LIGHT = {"bg": "#fbf7f2", "fg": "#b14d24", "tx": "#2a211b"}
THEMES = {"dark": DARK, "light": LIGHT}
MONO = {"black": "#000000", "white": "#ffffff"}

TAGLINE = "Count what matters. Self-hosted."

# Shape A is the main symbol. Detail grids come from the mark component.
DETAILS = {
    "full": {
        "size": 64,
        "pts": "9,12 38,2 58,15 62,41 44,62 13,59 2,33",
        "cuts": [("M22 21v22M29 21v22M36 21v22M43 21v22", 4), ("M15 38L50 25", 4)],
    },
    "32": {
        "size": 32,
        "pts": "4,6 19,1 29,7 31,20 22,31 6,30 1,16",
        "cuts": [
            ("M10 10v11M14.5 10v11M19 10v11M23.5 10v11", 2.5),
            ("M7 19.5L26.5 12", 2.5),
        ],
    },
    "16": {
        "size": 16,
        "pts": "2,3 10,0 15,4 16,10 11,16 3,15 0,8",
        "cuts": [("M4 4.5v7M8 4.5v7M12 4.5v7", 2), ("M3.5 11L13 5.8", 1.75)],
    },
}

# Wordmark: letter-spacing after each letter, in em (tracking 0.2em minus the
# optical kerning), none after the final N.
WORD = "OSTRAKON"
SPACING = [0.19, 0.18, 0.18, 0.13, 0.15, 0.16, 0.20, 0.0]


def num(v):
    s = ("%.2f" % v).rstrip("0").rstrip(".")
    return "0" if s in ("-0", "") else s


# ---- fonts -----------------------------------------------------------------


class Face:
    """A Geist instance at a fixed weight, with outline and shaping helpers."""

    def __init__(self, path, wght):
        font = instantiateVariableFont(TTFont(path), {"wght": wght})
        # Round-trip through bytes so glyph ids match what harfbuzz sees.
        font.flavor = None
        buf = io.BytesIO()
        font.save(buf)
        data = buf.getvalue()
        font = TTFont(io.BytesIO(data))
        self.font = font
        self.upm = font["head"].unitsPerEm
        self.glyphs = font.getGlyphSet()
        self.cmap = font.getBestCmap()
        self.hmtx = font["hmtx"]
        hhea = font["hhea"]
        # Chrome uses hhea (typo values are identical in Geist).
        self.asc = hhea.ascent / self.upm
        self.desc = -hhea.descent / self.upm
        self.hb_font = hb.Font(hb.Face(data))

    def outline(self, name, size, x, baseline):
        pen = SVGPathPen(self.glyphs, ntos=num)
        s = size / self.upm
        self.glyphs[name].draw(TransformPen(pen, (s, 0, 0, -s, x, baseline)))
        return pen.getCommands()

    def baseline(self, top, size, line_height=1.0):
        """Baseline of a line box of `line_height` em starting at `top`."""
        half_leading = (line_height - (self.asc + self.desc)) / 2
        return top + (half_leading + self.asc) * size

    def word(self, size, x, baseline):
        """OSTRAKON outlines. Returns (path data, box width) like the component."""
        d, cur = [], x
        for ch, gap in zip(WORD, SPACING):
            name = self.cmap[ord(ch)]
            d.append(self.outline(name, size, cur, baseline))
            cur += self.hmtx[name][0] / self.upm * size + gap * size
        return "".join(d), cur - x

    def text(self, string, size, x, baseline, tracking_em):
        """Shaped text (kerning on) with letter-spacing, as outlines."""
        buf = hb.Buffer()
        buf.add_str(string)
        buf.guess_segment_properties()
        hb.shape(self.hb_font, buf, {"kern": True})
        order = self.font.getGlyphOrder()
        d, cur = [], x
        for info, pos in zip(buf.glyph_infos, buf.glyph_positions):
            d.append(self.outline(order[info.codepoint], size, cur, baseline))
            cur += pos.x_advance / self.upm * size + tracking_em * size
        return "".join(d)


# ---- SVG building blocks -----------------------------------------------------

XMLNS = 'xmlns="http://www.w3.org/2000/svg"'


def cuts_markup(detail):
    return "".join(
        f'<path d="{d}" stroke-width="{num(w)}"/>' for d, w in DETAILS[detail]["cuts"]
    )


def mark_group(detail, fill, transform=""):
    """The shard with the engraving cut out through a mask (transparent hole)."""
    g = DETAILS[detail]
    size = g["size"]
    # Cuts that share a stroke width are merged into one path.
    cuts = {}
    for d, w in g["cuts"]:
        cuts[w] = cuts.get(w, "") + d
    paths = "".join(f'<path d="{d}" stroke-width="{num(w)}"/>' for w, d in cuts.items())
    inner = (
        f'<mask id="e"><rect width="{size}" height="{size}" fill="#fff"/>'
        f'<g stroke="#000" stroke-linecap="round" fill="none">{paths}</g></mask>'
        f'<polygon points="{g["pts"]}" fill="{fill}" mask="url(#e)"/>'
    )
    if transform:
        return f'<g transform="{transform}">{inner}</g>'
    return inner


def svg(w, h, body, title=None):
    w, h = num(w), num(h)
    if title:
        return (
            f'<svg {XMLNS} viewBox="0 0 {w} {h}" width="{w}" height="{h}" role="img" '
            f'aria-labelledby="t"><title id="t">{title}</title>{body}</svg>\n'
        )
    return f'<svg {XMLNS} viewBox="0 0 {w} {h}" width="{w}" height="{h}">{body}</svg>\n'


def symbol_svg(detail, fill, title="Ostrakon"):
    size = DETAILS[detail]["size"]
    return svg(size, size, mark_group(detail, fill), title)


def adaptive_favicon():
    return (
        f'<svg {XMLNS} viewBox="0 0 32 32" width="32" height="32">'
        "<style>polygon{fill:%s}@media (prefers-color-scheme:light){polygon{fill:%s}}</style>"
        % (DARK["fg"], LIGHT["fg"])
        + mark_group("32", DARK["fg"]).replace(f' fill="{DARK["fg"]}"', "")
        + "</svg>\n"
    )


def word_svg(face, color):
    # The size is arbitrary: the viewBox is the ink box of the word.
    size = 100
    baseline = 100
    # Ink box: measured on the outlines (see ink_box).
    x0, y0, x1, y1 = ink_box(face, size, baseline)
    w, h = x1 - x0, y1 - y0
    d, _ = face.word(size, -x0, baseline - y0)
    return (
        f'<svg {XMLNS} viewBox="0 0 {num(w)} {num(h)}" width="{num(w)}" height="{num(h)}" '
        f'role="img" aria-labelledby="t"><title id="t">Ostrakon</title>'
        f'<path d="{d}" fill="{color}"/></svg>\n'
    )


def ink_box(face, size, baseline):
    s = size / face.upm
    cur, xs, ys = 0.0, [], []
    for ch, gap in zip(WORD, SPACING):
        name = face.cmap[ord(ch)]
        bp = BoundsPen(face.glyphs)
        face.glyphs[name].draw(bp)
        bx0, by0, bx1, by1 = bp.bounds
        xs += [cur + bx0 * s, cur + bx1 * s]
        ys += [baseline - by1 * s, baseline - by0 * s]
        cur += face.hmtx[name][0] * s + gap * size
    return min(xs), min(ys), max(xs), max(ys)


def lockup_horizontal(face, c, theme_name=None):
    """Mark H=64, zone x=H/4, gap x, word size 0.42H, centred on the mark."""
    H = 64
    x = H / 4
    size = 0.42 * H
    top = x + H / 2 - size / 2
    baseline = face.baseline(top, size)
    wx = x + H + x
    d, ww = face.word(size, wx, baseline)
    W = wx + ww + x
    body = (
        mark_group("full", c, f"translate({num(x)} {num(x)})")
        + f'<path d="{d}" fill="{c}"/>'
    )
    return svg(W, H + 2 * x, body, "Ostrakon")


def lockup_vertical(face, c):
    """Mark H=64, zone x=H/4, gap x, word size 0.28H, centred under the mark."""
    H = 64
    x = H / 4
    size = 0.28 * H
    _, ww = face.word(size, 0, 0)
    W = ww + 2 * x
    top = x + H + x
    baseline = face.baseline(top, size)
    d, _ = face.word(size, x, baseline)
    mx = (W - H) / 2
    body = (
        mark_group("full", c, f"translate({num(mx)} {num(x)})")
        + f'<path d="{d}" fill="{c}"/>'
    )
    return svg(W, top + size + x, body, "Ostrakon")


# ---- raster sources (not versioned, rendered straight to PNG) ----------------


def avatar_svg(t):
    k = 400 * 0.6 / 64
    return svg(
        400,
        400,
        f'<rect width="400" height="400" fill="{t["bg"]}"/>'
        + mark_group("full", t["fg"], f"translate(80 80) scale({num(k)})"),
    )


def app_icon_svg(t, size=512, radius=115, mark=300):
    k = mark / 64
    off = (size - mark) / 2
    return svg(
        size,
        size,
        f'<rect width="{size}" height="{size}" rx="{radius}" fill="{t["bg"]}"/>'
        + mark_group(
            "full", t["fg"], f"translate({num(off)} {num(off)}) scale({num(k)})"
        ),
    )


def apple_touch_svg(t):
    # Opaque and square: iOS applies its own corner mask.
    k = 108 / 64
    return svg(
        180,
        180,
        f'<rect width="180" height="180" fill="{t["bg"]}"/>'
        + mark_group("full", t["fg"], f"translate(36 36) scale({num(k)})"),
    )


def social_svg(face500, face600, t):
    W, H, pad = 1280, 640, 112
    mark, word, tag, gap_row, gap_tag = 144, 60, 52, 36, 56
    tag_h = tag * 1.15
    block = mark + gap_tag + tag_h
    top = (H - block) / 2
    word_top = top + mark / 2 - word / 2
    wx = pad + mark + gap_row
    d_word, _ = face600.word(word, wx, face600.baseline(word_top, word))
    tag_top = top + mark + gap_tag
    d_tag = face500.text(TAGLINE, tag, pad, face500.baseline(tag_top, tag, 1.15), -0.02)
    k = mark / 64
    body = (
        f'<rect width="{W}" height="{H}" fill="{t["bg"]}"/>'
        + mark_group("full", t["fg"], f"translate({pad} {num(top)}) scale({num(k)})")
        + f'<path d="{d_word}" fill="{t["fg"]}"/>'
        + f'<path d="{d_tag}" fill="{t["tx"]}"/>'
    )
    return svg(W, H, body)


# ---- driver ------------------------------------------------------------------


def write(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")


def rsvg(src_svg, out_png, size=None):
    cmd = ["rsvg-convert", "--format=png"]
    if size:
        cmd += ["--width", str(size), "--height", str(size)]
    out_png.parent.mkdir(parents=True, exist_ok=True)
    subprocess.run(cmd + ["--output", str(out_png), str(src_svg)], check=True)


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("--font", required=True, help="Geist variable font (woff2 or ttf)")
    ap.add_argument(
        "--out", default=str(Path(__file__).parent), help="output directory"
    )
    args = ap.parse_args()
    out = Path(args.out)

    w600 = Face(args.font, 600)
    w500 = Face(args.font, 500)

    for name, t in THEMES.items():
        write(
            out / "symbol" / f"ostrakon-symbol-{name}.svg", symbol_svg("full", t["fg"])
        )
        write(
            out / "wordmark" / f"ostrakon-wordmark-{name}.svg", word_svg(w600, t["fg"])
        )
        write(
            out / "lockup" / f"ostrakon-lockup-horizontal-{name}.svg",
            lockup_horizontal(w600, t["fg"]),
        )
        write(
            out / "lockup" / f"ostrakon-lockup-vertical-{name}.svg",
            lockup_vertical(w600, t["fg"]),
        )
    for name, color in MONO.items():
        write(out / "symbol" / f"ostrakon-symbol-{name}.svg", symbol_svg("full", color))

    fav = out / "favicon"
    write(fav / "favicon.svg", adaptive_favicon())
    write(
        fav / "favicon-32.svg",
        symbol_svg("32", DARK["fg"], title=None).replace(
            ' role="img" aria-labelledby="t"', ""
        ),
    )
    write(
        fav / "favicon-16.svg",
        symbol_svg("16", DARK["fg"], title=None).replace(
            ' role="img" aria-labelledby="t"', ""
        ),
    )

    with tempfile.TemporaryDirectory() as tmp:
        tmp = Path(tmp)
        rsvg(fav / "favicon-16.svg", tmp / "16.png")
        rsvg(fav / "favicon-32.svg", tmp / "32.png")
        subprocess.run(
            [
                "magick",
                str(tmp / "16.png"),
                str(tmp / "32.png"),
                str(fav / "favicon.ico"),
            ],
            check=True,
        )
        write(tmp / "touch.svg", apple_touch_svg(DARK))
        rsvg(tmp / "touch.svg", fav / "apple-touch-icon.png")

        for name, t in THEMES.items():
            write(tmp / "a.svg", avatar_svg(t))
            rsvg(tmp / "a.svg", out / "social" / f"github-avatar-{name}.png")
            write(tmp / "s.svg", social_svg(w500, w600, t))
            rsvg(tmp / "s.svg", out / "social" / f"social-card-{name}.png")
            write(tmp / "i.svg", app_icon_svg(t))
            rsvg(tmp / "i.svg", out / "social" / f"app-icon-{name}-512.png")


if __name__ == "__main__":
    main()
