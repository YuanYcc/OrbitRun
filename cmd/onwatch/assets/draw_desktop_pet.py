#!/usr/bin/env python3
# SPDX-License-Identifier: AGPL-3.0-only
"""Render OrbitRun's original desktop companions. Requires Pillow."""
import math
from pathlib import Path
from PIL import Image, ImageDraw

W, H, N = 110, 116, 8
SCALE = 3
D = Path(__file__).parent


def sprite(kind, frame):
    styles = {
        "frost": ("#293b64", "#7b96d7", "#d7e5ff", "#fff6e7", "#4764a3"),
        "ember": ("#582a48", "#a6473a", "#ed885d", "#ffe4cc", "#702b51"),
        "orbit": ("#302f68", "#6265c3", "#a9c0fe", "#faebfa", "#4c43ac"),
        "deepwater": ("#1a4b59", "#468eac", "#a4eced", "#e6fcfa", "#226786"),
        "moon": ("#273055", "#413e79", "#9994dd", "#fff1de", "#333e66"),
        "lattice": ("#244343", "#4d9886", "#a7dfbf", "#fff2dc", "#286866"),
        "rosette": ("#452853", "#934fba", "#d9aafa", "#fff1f6", "#712c97"),
    }
    ink, shade, tint, skin, cloth = styles[kind]
    image = Image.new("RGBA", (W * SCALE, H * SCALE))
    d = ImageDraw.Draw(image)
    p = lambda xy: tuple(round(v * SCALE) for v in xy)
    def ellipse(box, fill, outline=None, width=1):
        d.ellipse(p(box), fill, outline, round(width*SCALE))
    def poly(points, fill, outline=None, width=1):
        d.polygon([p(point) for point in points], fill)
        if outline:
            line(points + points[:1], outline, width)
    def line(points, color, width):
        d.line([p(point) for point in points], color, round(width*SCALE), joint="curve")
    gait = math.sin(frame * math.pi / 4)
    bob = round(abs(gait) * 2)
    cy = lambda y: y - bob
    ellipse((17, 103, 95, 113), (24,38,61,44))
    # Tail is silhouette-specific. These are fresh OrbitRun designs, not copied assets.
    if kind == "frost":
        poly([(32,80),(18,77),(11,70),(11,61),(21,67),(25,63),(26,77),(37,74)], tint, ink, 2)
        poly([(40,78),(16,72),(15,52),(26,59),(29,56),(31,66)], "#f5f7ff", ink, 2)
    elif kind == "deepwater":
        poly([(37,83),(23,88),(12,85),(4,77),(3,67),(15,72),(20,65),(24,78),(37,74)], tint, ink, 2)
        line([(14,80),(24,82),(34,79)], "#e9ffff", 2)
    elif kind == "ember":
        ellipse((17,43,57,89), shade, ink, 2)
        poly([(31,54),(18,54),(16,45),(24,44),(33,49)], "#ffbd74", ink, 1.4)
    elif kind == "orbit":
        # Orbit marks and twin stars recognize a sky navigator.
        d.arc(p((12,48,77,91)), 55, 241, "#beacf8", round(2*SCALE))
        for ox,oy,sz in [(16,67,6),(22,48,4),(93,42,5)]:
            poly([(ox,oy-sz),(ox+2,oy-2),(ox+sz,oy),(ox+2,oy+2),(ox,oy+sz),(ox-2,oy+2),(ox-sz,oy),(ox-2,oy-2)], "#d7d1ff", "#6964b9", 0.7)
    elif kind == "moon":
        poly([(35,63),(19,80),(25,94),(59,94),(75,90),(72,62)], "#586390", ink, 2)
        ellipse((25,78,30,83), "#ffdd84")
        ellipse((29,84,32,87), "#ffdd84")
    elif kind == "lattice":
        poly([(30,74),(17,78),(19,98),(37,95)], "#aeebd9", ink, 2)
        for x in (21,26,31):
            line([(x,81),(x,91)], "#338477", 1)
        for y in (84,88):
            line([(20,y),(34,y)], "#338477", 1)
    elif kind == "rosette":
        poly([(39,66),(21,74),(12,91),(24,86),(46,83)], "#c77ce0", ink, 1.5)
        poly([(66,68),(85,72),(100,87),(85,85),(67,80)], "#e099ea", ink, 1.5)
        poly([(38,87),(47,97),(71,97),(80,87)], "#a451c3", ink, 2)
    # Little animated shoes travel in opposite directions.
    for base, swing in [(47,-gait),(65,gait)]:
        dx = round(swing * 9)
        dy = round(max(0, swing) * 6)
        line([(base,cy(88)),(base+dx,102-dy)], ink, 6)
        ellipse((base+dx-6,99-dy,base+dx+10,106-dy), cloth, ink, 1.6)
    # Torso, collar and arms.
    poly([(35,cy(66)),(69,cy(64)),(78,cy(88)),(67,cy(94)),(40,cy(93)),(33,cy(86))], cloth, ink, 2)
    line([(39,cy(70)),(31,cy(83)),(35,cy(89))], ink, 7)
    line([(40,cy(71)),(32,cy(83)),(35,cy(88))], tint, 4)
    line([(71,cy(68)),(80,cy(79)),(77,cy(86))], ink, 7)
    line([(71,cy(70)),(79,cy(79)),(77,cy(86))], tint, 4)
    poly([(48,cy(68)),(59,cy(74)),(66,cy(67)),(65,cy(77)),(59,cy(81)),(48,cy(75))], tint)
    # Head, ears/fin, fringe, facial details.
    ellipse((27,cy(22),83,cy(72)), shade, ink, 2.4)
    if kind == "frost":
        poly([(31,cy(35)),(29,cy(15)),(44,cy(25)),(45,cy(38))], tint, ink, 2)
        poly([(64,cy(28)),(79,cy(16)),(79,cy(39)),(65,cy(40))], tint, ink, 2)
        line([(32,cy(18)),(36,cy(29))], "#f3faff", 2)
    elif kind == "deepwater":
        poly([(43,cy(26)),(48,cy(12)),(61,cy(17)),(57,cy(29))], tint, ink, 2)
        ellipse((20,cy(44),40,cy(60)), tint, ink, 2)
        ellipse((50,cy(8),54,cy(12)), "#a8edf8")
        ellipse((57,cy(3),61,cy(9)), "#b9efff")
    elif kind == "ember":
        ellipse((21,cy(39),44,cy(54)), "#e26145", ink, 1.5)
        poly([(71,cy(29)),(83,cy(25)),(81,cy(36))], "#ffcf86", ink, 1.2)
    elif kind == "orbit":
        poly([(55,cy(27)),(59,cy(13)),(73,cy(10)),(67,cy(27))], "#b8abf9", ink, 1.5)
        poly([(35,cy(24)),(41,cy(12)),(49,cy(23)),(43,cy(32))], "#bae5ff", ink, 1.5)
    elif kind == "moon":
        # The overlap forms a crescent, not a letter or a stock brand mark.
        ellipse((25,cy(12),43,cy(32)), "#ffd882", ink, 1)
        ellipse((32,cy(10),45,cy(25)), (0,0,0,0))
        ellipse((27,cy(36),43,cy(50)), "#5f608d", ink, 1)
    elif kind == "lattice":
        poly([(26,cy(29)),(31,cy(18)),(45,cy(23)),(41,cy(35))], tint, ink, 1.5)
        line([(32,cy(22)),(38,cy(28)),(32,cy(32))], "#ecfdd8", 1.6)
    elif kind == "rosette":
        ellipse((20,cy(25),43,cy(56)), shade, ink, 1.5)
        ellipse((75,cy(20),88,cy(50)), shade, ink, 1.5)
        for dx,dy in [(0,-5),(5,-2),(4,4),(-4,4),(-5,-2)]:
            ellipse((79+dx-4,cy(23+dy-4),79+dx+4,cy(23+dy+4)), "#edb4ed", "#752b90", 1)
        ellipse((76,cy(20),82,cy(26)), "#fbd38b")
    ellipse((42,cy(35),79,cy(67)), skin, ink, 1.4)
    poly([(38,cy(36)),(46,cy(27)),(60,cy(26)),(73,cy(31)),(79,cy(42)),(70,cy(42)),
          (60,cy(36)),(55,cy(44)),(53,cy(39)),(45,cy(48)),(39,cy(55))], tint, ink, 1.5)
    ellipse((48,cy(49),53,cy(57)), ink)
    ellipse((67,cy(48),72,cy(56)), ink)
    ellipse((49,cy(49),51,cy(51)), "#ffffff")
    ellipse((68,cy(48),70,cy(50)), "#ffffff")
    ellipse((44,cy(57),51,cy(61)), "#efa3ab")
    ellipse((70,cy(57),77,cy(60)), "#efa3ab")
    line([(58,cy(58)),(61,cy(59)),(64,cy(57))], ink, 1.3)
    if kind == "lattice":
        line([(44,cy(49)),(44,cy(56)),(56,cy(56)),(56,cy(48)),(44,cy(48))], "#2b7371", 1.4)
        line([(63,cy(49)),(63,cy(55)),(76,cy(55)),(76,cy(47)),(63,cy(47)),(63,cy(49)),(56,cy(49))], "#2b7371", 1.4)
    if kind == "rosette":
        ellipse((42,cy(61),46,cy(66)), "#f6c877")
        ellipse((77,cy(55),81,cy(60)), "#f6c877")
    return image.resize((W,H), Image.Resampling.LANCZOS)


for name in ("frost", "ember", "orbit", "deepwater", "moon", "lattice", "rosette"):
    strip = Image.new("RGBA", (W * N, H))
    for frame in range(N):
        strip.paste(sprite(name, frame), (W*frame,0))
    strip.save(D / f"desktop-pet-{name}.png", optimize=True)
