"""Rasterize PaperDesk's original SVG master (restricted rounded rectangles).

Python stdlib only, no external renderer/package download. 4x supersampling,
premultiplied-alpha averaging, PNG-in-ICO. Normal icons retain rounded
transparent corners; the maskable icon adds the full-bleed Carbon underlay.
"""
from pathlib import Path
import math
import struct
import xml.etree.ElementTree as ET
import zlib

ROOT = Path(__file__).resolve().parents[2]
DEST = ROOT / "frontend" / "public" / "icons"
MASTER = DEST / "paperdesk.svg"
BASE = 512
SAMPLES = 4
NS = "{http://www.w3.org/2000/svg}"


def rgba(hex_color):
    if len(hex_color) != 7 or hex_color[0] != "#":
        raise ValueError("expected six-digit SVG fill")
    return bytes(int(hex_color[i:i+2], 16) for i in (1, 3, 5)) + b"\xff"


def load_master():
    svg = ET.fromstring(MASTER.read_bytes())
    if svg.tag != NS + "svg" or svg.attrib.get("viewBox") != "0 0 512 512":
        raise ValueError("unexpected icon master geometry")
    rects = []
    for element in svg:
        if element.tag in (NS + "title", NS + "desc"):
            continue
        if element.tag != NS + "rect":
            raise ValueError("icon master supports only direct rounded rectangles")
        if set(element.attrib) != {"x", "y", "width", "height", "rx", "fill"}:
            raise ValueError("unsupported rect attributes")
        x, y, w, h, r = (float(element.attrib[k]) for k in ("x", "y", "width", "height", "rx"))
        if not (0 <= x < BASE and 0 <= y < BASE and 0 < w <= BASE-x and
                0 < h <= BASE-y and 0 <= r <= min(w, h)/2):
            raise ValueError("out-of-bounds icon rectangle")
        rects.append((x, y, w, h, r, rgba(element.attrib["fill"])))
    if not rects or rects[0][:4] != (0, 0, BASE, BASE):
        raise ValueError("icon requires full-size background")
    return rects


def draw_rect(canvas, high, rect):
    x, y, w, h, radius, fill = rect
    scale = high / BASE
    for iy in range(max(0, math.ceil(y*scale-.5)), min(high, math.ceil((y+h)*scale-.5))):
        cy = (iy+.5)/scale
        edge = min(cy-y, y+h-cy)
        offset = radius-math.sqrt(max(0, radius*radius-(radius-edge)**2)) if edge < radius else 0
        left = max(0, math.ceil((x+offset)*scale-.5))
        right = min(high, math.ceil((x+w-offset)*scale-.5))
        if right > left:
            start = (iy*high+left)*4
            canvas[start:start+(right-left)*4] = fill*(right-left)


def chunk(tag, data):
    return (struct.pack(">I", len(data)) + tag + data
            + struct.pack(">I", zlib.crc32(tag + data) & 0xffffffff))


def optical_rects(size, rects):
    # At 16px, align the same frame/tile/line silhouette to whole pixel
    # boundaries. Fractional 0.875px borders otherwise look muddy.
    if size != 16:
        return rects
    hinted = ((0, 0, 16, 16, 3), (2, 4, 12, 8, 1),
              (3, 5, 10, 6, 0), (4, 6, 4, 4, 0),
              (9, 6, 3, 1, 0), (9, 8, 3, 1, 0))
    # At this size two ordered lines preserve the silhouette better than
    # a third line touching the frame. Larger renditions retain all three.
    if len(hinted)+1 != len(rects):
        raise ValueError("update the 16px optical hint with the SVG master")
    return [tuple(v*BASE/16 for v in shape) + (rect[5],)
            for shape, rect in zip(hinted, rects[:-1])]


def icon(size, rects, maskable=False):
    high = size*SAMPLES
    # All drawing colors are opaque. The only partial alpha comes from
    # supersampling the rounded background against transparent corners.
    canvas = bytearray((rects[0][5] if maskable else b"\x00"*4)*(high*high))
    for rect in optical_rects(size, rects):
        draw_rect(canvas, high, rect)
    rows = bytearray()
    total = SAMPLES*SAMPLES
    for y in range(size):
        rows.append(0)  # no PNG row filter
        for x in range(size):
            channels = [0, 0, 0]
            alpha = 0
            for sy in range(SAMPLES):
                start = ((y*SAMPLES+sy)*high+x*SAMPLES)*4
                for sx in range(SAMPLES):
                    i = start+sx*4
                    a = canvas[i+3]
                    alpha += a
                    for c in range(3):
                        channels[c] += canvas[i+c]*a
            if alpha:
                rows.extend((c+alpha//2)//alpha for c in channels)
            else:
                rows.extend(b"\x00\x00\x00")
            rows.append((alpha+total//2)//total)
    return (b"\x89PNG\r\n\x1a\n"
            + chunk(b"IHDR", struct.pack(">IIBBBBB", size, size, 8, 6, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(bytes(rows), 9))
            + chunk(b"IEND", b""))


def ico(images):
    header = struct.pack("<HHH", 0, 1, len(images))
    entries, payload = bytearray(), bytearray()
    offset = len(header) + 16*len(images)
    for size, png in images:
        side = size % 256
        entries.extend(struct.pack("<BBBBHHII", side, side, 0, 0, 1, 32, len(png), offset))
        payload.extend(png)
        offset += len(png)
    return header + bytes(entries) + bytes(payload)


def main():
    rects = load_master()
    cache = {}

    def render(size):
        if size not in cache:
            cache[size] = icon(size, rects)
        return cache[size]

    for name, size in (("icon-192.png", 192),
                       ("icon-256.png", 256), ("icon-512.png", 512)):
        (DEST / name).write_bytes(render(size))
    (DEST / "touch-180.png").write_bytes(icon(180, rects, maskable=True))
    (DEST / "maskable-512.png").write_bytes(icon(512, rects, maskable=True))
    favicon = ico([(size, render(size)) for size in (16, 32, 48, 64, 128, 256)])
    (DEST / "favicon.ico").write_bytes(favicon)
    # The classic root remains unchanged except for the same generated
    # browser favicon assets.
    (ROOT / "web" / "paperdesk.svg").write_bytes(MASTER.read_bytes())
    (ROOT / "web" / "favicon.ico").write_bytes(favicon)


if __name__ == "__main__":
    main()
