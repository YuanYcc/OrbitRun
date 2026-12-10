"""Create a portable local Linux test client. Never downloads/executes a model at build time."""
import hashlib,base64,zlib,sys
from pathlib import Path
if len(sys.argv)!=2: raise SystemExit("usage: package_v2.py <build-directory>")
here=Path(sys.argv[1]).resolve()
exe=(here/"orbitrun-local-agent-final").read_bytes()
template=Path(__file__).with_name("colab_v2.py.in").read_text()
S=lambda b:hashlib.sha256(b).hexdigest()
enc=base64.b85encode(zlib.compress(exe,9)).decode()
src=template.replace("@@EXE@@",S(exe)).replace("@@SOURCE@@",(here/"evidence/frozen-source.txt").read_text().strip()).replace("@@DATA@@","(\n"+"\n".join(" "+repr(enc[i:i+120]) for i in range(0,len(enc),120))+"\n)")
f=here/"OrbitRun-A-v2-Colab.py";f.write_text(src)
digest=S(f.read_bytes())
cell=f'''from google.colab import files
from pathlib import Path
import hashlib, tempfile
p=Path("/content/OrbitRun-A-v2-Colab.py"); b=p.read_bytes() if p.is_file() and not p.is_symlink() else b""
if hashlib.sha256(b).hexdigest()!="{digest}": b=next(iter(files.upload().values()))
if hashlib.sha256(b).hexdigest()!="{digest}": raise ValueError("请选择本次 OrbitRun-A-v2-Colab.py")
p=Path(tempfile.mkdtemp())/"orbitrun.py"; p.write_bytes(b)
get_ipython().run_line_magic("run",str(p)+" --run-once-confirmed-free-t4")
'''
(here/"exact-cell.txt").write_text(cell); print(f.name,len(src.encode()),digest)
