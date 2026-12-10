#!/usr/bin/env python3
# SPDX-License-Identifier: AGPL-3.0-only
"""Real X11 overlay acceptance on an isolated display; sends test pointer input."""
import ctypes as C
import os,re,subprocess,sys,time

X=C.CDLL('libX11.so.6')
T=C.CDLL('libXtst.so.6')
S=C.CDLL('libXext.so.6')
D=C.c_void_p; U=C.c_ulong; I=C.c_int
def sig(lib,n,args,ret):
    f=getattr(lib,n);f.argtypes=args;f.restype=ret;return f
display=sig(X,'XOpenDisplay',[C.c_char_p],D)(None)
assert display,'Test requires an isolated X11 DISPLAY'
sync=sig(X,'XSync',[D,I],I)
motion=sig(T,'XTestFakeMotionEvent',[D,I,I,I,U],I)
button=sig(T,'XTestFakeButtonEvent',[D,C.c_uint,I,U],I)
free=sig(X,'XFree',[D],I)
class Rect(C.Structure):
    _fields_=[('x',C.c_short),('y',C.c_short),('w',C.c_ushort),('h',C.c_ushort)]
regions=sig(S,'XShapeGetRectangles',[D,U,I,C.POINTER(I),C.POINTER(I)],C.POINTER(Rect))
def coords(wid):
    x=subprocess.check_output(['xwininfo','-id',wid],text=True,stderr=subprocess.DEVNULL)
    def one(pattern):
        return int(re.search(pattern,x).group(1))
    return (one(r'Absolute upper-left X:\s*(-?\d+)'),one(r'Absolute upper-left Y:\s*(-?\d+)'),
            one(r'Width:\s*(\d+)'),one(r'Height:\s*(\d+)'))
def window_for(pid):
    out=subprocess.check_output(['xwininfo','-root','-tree'],text=True)
    lst=re.findall(r'(0x[0-9a-f]+)\s+"OrbitRun Pet - [^"]+"',out)
    for wid in lst:
        value=subprocess.check_output(['xprop','-id',wid,'_NET_WM_PID'],text=True)
        if re.search(r'=\s*'+str(pid)+r'\s*$',value):return wid
def wait(fn,delay=5):
    until=time.monotonic()+delay
    while time.monotonic()<until:
        out=fn()
        if out:return out
        time.sleep(.085)
    raise AssertionError('Timed out waiting for desktop state')
def body(wid):
    x,y,w,h=coords(wid);n=I();order=I()
    rs=regions(display,int(wid,16),2,C.byref(n),C.byref(order))
    assert rs and n.value>1, (wid,n.value,'input was rectangular or empty')
    rect=max((rs[i] for i in range(n.value)),key=lambda r:r.w*r.h)
    result=(x+rect.x+rect.w//2,y+rect.y+rect.h//2)
    free(rs)
    return result
def move(x,y):
    motion(display,-1,x,y,0);sync(display,0)
def click(wid,key=1):
    move(*body(wid));button(display,key,1,0);button(display,key,0,0);sync(display,0)
def changed(wid):
    start=coords(wid)
    def next_position():
        c=coords(wid)
        return c if c[0]!=start[0] else None
    nxt=wait(next_position,3)
    assert abs(nxt[0]-start[0])>0
def stationary(wid,duration=.45):
    a=coords(wid);time.sleep(duration);b=coords(wid)
    assert a==b,(a,b,'not stationary')
def gesture_sig(wid):
    # Inspect actual rendered pixels. An arm moving inside a costume outline
    # can change its pixels without changing the X11 input region.
    return subprocess.check_output(['import','-window',wid,'-depth','8','rgba:-'])
def main():
    binary,*packs=sys.argv[1:]
    assert len(packs)>=2
    for q,pack in enumerate(packs):
        p=subprocess.Popen([binary,'desktop-pet',pack],stdout=subprocess.PIPE,stderr=subprocess.PIPE,text=True)
        try:
            wid=wait(lambda:window_for(p.pid))
            assert coords(wid)[2]>=180 and coords(wid)[3]>=200
            changed(wid)
            for loop in range(3):
                click(wid);time.sleep(.1);stationary(wid)
                click(wid);changed(wid)
            click(wid);time.sleep(.1);stationary(wid)
            prev=gesture_sig(wid);click(wid,2);time.sleep(.54)
            assert gesture_sig(wid)!=prev, 'middle-click did not change the silhouette'
            time.sleep(1.3)
            wait(lambda:gesture_sig(wid)==prev,3)
            x,y=body(wid);old=coords(wid)
            move(x,y);button(display,1,1,0);sync(display,0)
            dy=-83;dx=72 if old[0]<width_from_root()//2 else -72
            for i in range(1,11):
                move(x+dx*i//10,y+dy*i//10);time.sleep(.015)
            button(display,1,0,0);sync(display,0);time.sleep(.2)
            new=coords(wid)
            assert abs(new[0]-old[0])>=55 and abs(new[1]-old[1])>=65,(old,new,'drag did not move native X11 window')
            stationary(wid)
            if q==0:
                # Reproduce a user leaving it alone after resume: rest must
                # actually end, without clicking to wake GTK.
                click(wid);changed(wid)
                time.sleep(4.5);stationary(wid)
                baseline=coords(wid)
                wait(lambda:coords(wid)!=baseline,35)
                if os.getenv('ORBIT_PET_SCREEN'):
                    subprocess.run(['import','-window','root',os.environ['ORBIT_PET_SCREEN']],check=True)
            click(wid,3);assert p.wait(timeout=4)==0
            print(q+1,'OK launch, move, 3x pause/resume, gesture/return, native drag, close', flush=True)
        finally:
            if p.poll() is None:p.terminate();p.wait(timeout=4)
            err=p.stderr.read()
            assert 'CRITICAL' not in err and 'panic:' not in err,err
def width_from_root():
    r=subprocess.check_output(['xwininfo','-root'],text=True)
    return int(re.search(r'Width:\s*(\d+)',r).group(1))
if __name__=='__main__':main()
