"""Deterministic original PaperDesk PWA icon rasterization, Python stdlib only."""
from pathlib import Path
import struct
import zlib

DEST = Path(__file__).resolve().parents[1] / "public" / "icons"
PAPER, GREEN, INK, RED, YELLOW, BLUE = ((247,245,239),(49,87,81),(32,32,30),(216,80,69),(240,200,75),(57,118,155))

def chunk(tag, data):
    return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag+data) & 0xffffffff)

def icon(size, maskable):
    rows = bytearray()
    # A small paper rectangle and ink bars, inside the maskable safe circle.
    for y in range(size):
        rows.append(0)
        v=(y+.5)/size
        for x in range(size):
            u=(x+.5)/size
            rgb=GREEN
            if not maskable and (u<.04 or u>.96 or v<.04 or v>.96): rgb=INK
            if .25<=u<=.75 and .26<=v<=.74:
                rgb=PAPER
                if .31<=u<=.39 and .35<=v<=.65: rgb=INK
                if .39<u<=.58 and .35<=v<=.43: rgb=INK
                if .50<=u<=.58 and .43<v<=.52: rgb=INK
                if .39<u<=.58 and .51<=v<=.57: rgb=INK
                if .63<=u<=.69 and .35<=v<=.42: rgb=RED
                if .63<=u<=.69 and .46<=v<=.53: rgb=YELLOW
                if .63<=u<=.69 and .57<=v<=.64: rgb=BLUE
            rows.extend(rgb)
    return (b"\x89PNG\r\n\x1a\n"+chunk(b"IHDR",struct.pack(">IIBBBBB",size,size,8,2,0,0,0))
            +chunk(b"IDAT",zlib.compress(bytes(rows),9))+chunk(b"IEND",b""))
DEST.mkdir(parents=True,exist_ok=True)
for name,size,maskable in [("icon-192.png",192,False),("icon-512.png",512,False),("maskable-512.png",512,True)]:
    (DEST/name).write_bytes(icon(size,maskable))
