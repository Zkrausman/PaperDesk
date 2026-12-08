#!/usr/bin/env python3
"""Optional offline sample export: installed Linux librsvg, cairo, Pillow, Node.

No browser or network is used. Browser and librsvg font rasterization can differ.
The exact same pixel quantizer module is used for the exported PNGs.
"""
import argparse
import ctypes as C
import io
from pathlib import Path
import subprocess
import tempfile
from PIL import Image

ROOT = Path(__file__).resolve().parents[1]
W, H = 800, 480
cairo = C.CDLL('libcairo.so.2')
rsvg = C.CDLL('librsvg-2.so.2')
gobject = C.CDLL('libgobject-2.0.so.0')
class Rectangle(C.Structure):
    _fields_ = [(key, C.c_double) for key in ('x', 'y', 'width', 'height')]
def bind(lib, name, restype, *args):
    fn = getattr(lib, name); fn.restype = restype; fn.argtypes = args; return fn
ptr = C.c_void_p
surface_create = bind(cairo, 'cairo_image_surface_create', ptr, C.c_int, C.c_int, C.c_int)
context_create = bind(cairo, 'cairo_create', ptr, ptr)
context_destroy = bind(cairo, 'cairo_destroy', None, ptr)
surface_destroy = bind(cairo, 'cairo_surface_destroy', None, ptr)
write_png = bind(cairo, 'cairo_surface_write_to_png', C.c_int, ptr, C.c_char_p)
new_svg = bind(rsvg, 'rsvg_handle_new_from_data', ptr, C.c_char_p, C.c_size_t, ptr)
render = bind(rsvg, 'rsvg_handle_render_document', C.c_int, ptr, ptr, C.POINTER(Rectangle), ptr)
unref = bind(gobject, 'g_object_unref', None, ptr)

def rasterize(svg):
    data = svg.read_bytes()
    if len(data) > 65536: raise ValueError('sample exceeds 64 KiB')
    handle = new_svg(data, len(data), None)
    if not handle: raise ValueError(f'could not parse {svg}')
    surface = surface_create(0, W, H)
    context = context_create(surface)
    try:
        if not render(handle, context, C.byref(Rectangle(0, 0, W, H)), None):
            raise ValueError(f'could not render {svg}')
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / 'raster.png'
            if write_png(surface, bytes(path)) != 0: raise OSError('cairo PNG export failed')
            with Image.open(path) as image:
                raw = image.convert('RGBA').tobytes()
        js = "import {quantizeRGBA} from './web/quantize.mjs'; import fs from 'node:fs'; process.stdout.write(quantizeRGBA(new Uint8ClampedArray(fs.readFileSync(0))));"
        quantized = subprocess.run(['node', '--input-type=module', '-e', js], cwd=ROOT, input=raw, capture_output=True, check=True).stdout
        if len(quantized) != W*H*4: raise ValueError('unexpected pixel count')
        result = Image.frombytes('RGBA',(W,H),quantized).convert('RGB')
        output = io.BytesIO(); result.save(output, format='PNG'); return output.getvalue()
    finally:
        context_destroy(context); surface_destroy(surface); unref(handle)

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('samples', nargs='+', type=Path)
    for svg in parser.parse_args().samples:
        result = rasterize(svg); destination=svg.with_suffix('.png')
        if destination.exists():
            if destination.read_bytes()!=result: raise FileExistsError(destination)
        else:
            with destination.open('xb') as output: output.write(result)
        print(destination)
if __name__ == '__main__': main()
