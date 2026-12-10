"""Linux CPU-only product-boundary checks; no torch, GPU, weights, accounts or model."""
import errno, os, socket, subprocess, sys, tempfile, threading
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parents[2]/"internal/localcodinglab/runtime"))
import provider as p, cell_main
def denied():
    for op in (lambda:socket.socket(socket.AF_INET),lambda:socket.socket(socket.AF_INET6),lambda:socket.socket(socket.AF_UNIX),socket.socketpair):
        try: op()
        except OSError as exc:assert exc.errno==errno.EPERM
        else:raise AssertionError("socket guard inactive")
def one_unix_fd():
    a,b=socket.socketpair();b.close();return a
def positive():
    go=threading.Event();ok=[]
    def worker():go.wait(5);denied();ok.append(True)
    t=threading.Thread(target=worker);t.start()
    cell_main.forbid_external_network()
    p._seal_cuda(lambda:one_unix_fd().detach())  # synthetic driver FD; not GPU
    denied();assert not p._socket_fds();go.set();t.join(5);assert ok==[True]
def inherited():
    s=one_unix_fd()
    try:p._seal_cuda(lambda:(_ for _ in ()).throw(AssertionError("must not bootstrap")))
    except p.Locked as exc:assert str(exc)=="SOCKET_INHERITED_BEFORE_CUDA"
    else:raise AssertionError("inherited FD accepted")
    assert s.getsockopt(socket.SOL_SOCKET,socket.SO_DOMAIN)==socket.AF_UNIX;s.close()
def ambiguous():
    def two():return [x.detach() for x in socket.socketpair()]
    try:p._seal_cuda(two)
    except p.Locked as exc:assert str(exc)=="AMBIGUOUS_CUDA_SOCKETS"
    else:raise AssertionError("ambiguous FDs accepted")
def pipe():
    # A local stand-in for the worker only; exercise the actual _invoke pump.
    with tempfile.TemporaryDirectory() as wd:
        root=Path(wd);src=root/"offline_probe.py";p.__file__=str(src)
        prefix='import json,select,sys\nassert not select.select([sys.stdin],[],[],0.15)[0]\n'
        src.write_text(prefix+'sys.stdout.buffer.write(b\'{"ok":false,"code":"\');sys.stdout.flush()\nassert sys.stdin.buffer.read()==b""\nprint(\'PROBE_BLOCKED"}\')')
        try:p._invoke(root,"generate",{"synthetic":"marker"},4)
        except p.Locked as exc:assert str(exc)=="PROBE_BLOCKED"
        else:raise AssertionError("failed child accepted")
        src.write_text(prefix+'sys.stdout.buffer.write(bytes([30]));sys.stdout.flush()\nassert json.load(sys.stdin)=={"synthetic":"marker"}\nprint(\'{"ok":true,"result":{"delivered_after_gate":true}}\')')
        assert p._invoke(root,"generate",{"synthetic":"marker"},4)=={"delivered_after_gate":True}
if __name__=="__main__":
    cases={"all-thread-seal":positive,"inherited":inherited,"ambiguous":ambiguous,"after-ready-only":pipe}
    if len(sys.argv)==2:cases[sys.argv[1]]()
    else:
        for n in cases:
            subprocess.run([sys.executable,"-I","-B",__file__,n],check=True,timeout=12)
            print("PASS "+n,flush=True)
