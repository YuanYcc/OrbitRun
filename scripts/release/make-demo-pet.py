# SPDX-License-Identifier: AGPL-3.0-only
"""Build a neutral original robot .opet fixture with no optional dependencies."""
from pathlib import Path
import math
import json
import struct
import zlib

width,height,columns,frames=64,88,8,16
w,h=width*columns,height*2
image=bytearray(w*h*4)
def put(x,y,r,g,b,a=255):
    image[(y*w+x)*4:(y*w+x)*4+4]=bytes((r,g,b,a))
for i in range(frames):
    ox,oy=i%columns*width,i//columns*height
    ph=math.tau*i/frames
    offset=round(1.5*math.cos(2*ph))
    for y in range(17,63):
        for x in range(15,50):
            if ((x-32)/18)**2+((y-40-offset)/25)**2 <= 1:
                put(ox+x,oy+y,round(73+85*x/50),182,225)
    for ey in range(31+offset,36+offset):
        for ex in list(range(23,28))+list(range(35,40)):
            put(ox+ex,oy+ey,23,41,53)
    for s in (0,1):
        phase=ph+s*math.pi
        dx=round(7*math.cos(phase)); lift=round(8*max(0.,math.sin(phase)))
        neutral=26+12*s
        for y in range(59,79-lift):
            x=round(neutral+dx*(y-59)/20)
            for k in range(-3,4):put(ox+x+k,oy+y,64,122,153)
        for y in range(78-lift,82-lift):
            for x in range(neutral+dx-5,neutral+dx+9):put(ox+x,oy+y,229,246,251)
def chunk(typ,payload):
    return struct.pack('>I',len(payload))+typ+payload+struct.pack('>I',zlib.crc32(typ+payload))
data=b''.join(b'\x00'+image[y*w*4:(y+1)*w*4] for y in range(h))
png=b'\x89PNG\r\n\x1a\n'+chunk(b'IHDR',struct.pack('>2I5B',w,h,8,6,0,0,0))+chunk(b'IDAT',zlib.compress(data,9))+chunk(b'IEND',b'')
meta=json.dumps(dict(name='OrbitRun Orbit Bot',width=width,height=height,columns=columns,frames=frames,period=1100,step=34),separators=(',',':')).encode()
root=Path(__file__).resolve().parents[2]
(root/'tests/fixtures/pets/Orbit-Bot.opet').write_bytes(b'OPET1\n'+struct.pack('<I',len(meta))+meta+png)
