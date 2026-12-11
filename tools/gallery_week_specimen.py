#!/usr/bin/env python3
"""Offline illustrative 800x480 board from the exported weekly plan and actual native frames."""
import json
from pathlib import Path
from PIL import Image, ImageDraw, ImageFont

root = Path(__file__).resolve().parents[1] / 'samples' / 'gallery-designer'
plan = json.loads((root / 'week-plan.json').read_text())
W, H = 800,480
inks = [(32,32,30),(247,245,239),(216,80,69),(240,200,75),(88,132,105),(57,118,155)]
# Heading, rules and labels use only black and white. Bitmap text uses no antialiasing.
im = Image.new('RGB',(W,H),inks[1])
draw = ImageDraw.Draw(im)
draw.fontmode = "1"
font = ImageFont.load_default(size=13)
names = {'red-fuji-full':'Red Fuji','rose-curator-mat':'Rose study','blaeu-globe-framed':'Celestial globe'}
draw.text((17,13),'WEEKLY GALLERY  /  7-13 DEC 2026',font=font,fill=inks[0])
draw.text((17,30),'Simulated schedule · UTC · current representative frames',font=font,fill=inks[0])
draw.line((16,48,784,48), fill=inks[0],width=2)
for i, day in enumerate(plan['days']):
    x = 16 + i*110
    draw.text((x,58),day['date'][5:],font=font,fill=inks[0])
    for j,slot in enumerate(day['slots']):
        y=86+j*118
        draw.text((x,y),slot['time'],font=font,fill=inks[0])
        with Image.open(root / (slot['pageId']+'.png')) as src:
            thumb=src.convert('RGB').resize((102,61),Image.Resampling.NEAREST)
        im.paste(thumb,(x,y+18))
        draw.rectangle((x,y+18,x+101,y+78),outline=inks[0],width=1)
        draw.text((x,y+83),names[slot['pageId']],font=font,fill=inks[0])
draw.line((16,448,784,448),fill=inks[0])
draw.text((16,459),'Illustrative desktop planner · not a display scene or physical refresh forecast',font=font,fill=inks[0])
# Reject rather than silently remap artwork or UI pixels.
assert set(im.getdata()).issubset(inks)
dest=root/'week-board.png'
if dest.exists():
    import io
    b=io.BytesIO();im.save(b,format='PNG')
    if dest.read_bytes()!=b.getvalue():raise FileExistsError(dest)
else:
    im.save(dest)
print(dest)
