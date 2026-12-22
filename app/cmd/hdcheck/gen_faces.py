#!/usr/bin/env python3
# The faces of the check program's pages: the sizes the touch design uses
# (handover/hd/DESIGN.md, "Text sizes"), so that the text page shows the owner
# the real letters. Noto Sans and Noto Sans Mono, SIL Open Font License 1.1.
# Run: python3 gen_faces.py > faces.bin.gz
# ENGMODEL-OWNER-UNIT: FU-HD-HDCHECK
import gzip
import struct
import sys

from PIL import Image, ImageDraw, ImageFont

N = "/usr/share/fonts/google-noto/"
SANS, BOLD, MONO = "NotoSans-Medium.ttf", "NotoSans-SemiBold.ttf", "NotoSansMono-SemiCondensedSemiBold.ttf"
FACES = [("s14", SANS, 14), ("s16", SANS, 16), ("s20", SANS, 20), ("s28", BOLD, 28),
         ("m20", MONO, 20), ("m22", MONO, 22), ("m25", MONO, 25), ("m28", MONO, 28)]
RUNES = [chr(c) for c in range(32, 127)] + list("·×µ−–")


# TRLC-LINKS: REQ-HD-020
def glyph(font, ch, asc):
    adv = round(font.getlength(ch))
    im = Image.new("L", (adv + 16, asc + 20), 0)
    ImageDraw.Draw(im).text((4, 0), ch, font=font, fill=255)
    b = im.getbbox()
    if not b:
        return struct.pack("<Ibbbbb", ord(ch), adv, 0, 0, 0, 0)
    return struct.pack("<Ibbbbb", ord(ch), adv, b[0] - 4, b[1], b[2] - b[0], b[3] - b[1]) + im.crop(b).tobytes()


out = b""
for name, f, size in FACES:
    font = ImageFont.truetype(N + f, size)
    asc, desc = font.getmetrics()
    out += struct.pack("<3sBBH", name.encode(), asc, desc, len(RUNES))
    out += b"".join(glyph(font, ch, asc) for ch in RUNES)
sys.stdout.buffer.write(gzip.compress(out, 9, mtime=0))
