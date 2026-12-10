# SPDX-License-Identifier: AGPL-3.0-only
"""OrbitRun local Python fixture v2. Offline; no Go, installed packages, raw-code evaluation or shell."""
import ast
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import sys
import tempfile
import zlib

TOTAL = 24
instructions = """Write only def Covered(spans): in ordinary Python. Use one loop over sorted(spans). No list methods such as .append or .sort, no lambda, imports, type annotations, or helper functions. The only calls allowed are sorted, len, min, max, and ValueError.
Use None for 'no current end': starts and ends can be negative. Check each pair for reversal. Count the uncovered part of each valid interval, including when it overlaps but extends past the current covered end. Example: [(1,4),(3,7)] covers 6, not 3; the tail [4,7] still counts. Do not change spans. Return the whole function, optionally in one Python code fence."""

_BASE = b"""def Covered(spans):
    if not spans:
        return 0
    raise NotImplementedError("not implemented")
"""
_TASK = b"""# Sole file to edit: elapsed.py

Implement Covered(spans), where the input is a list of integer [start,end] pairs.
Return the total length covered by the union of the intervals, accepting unordered
and overlapping spans without counting the same length twice. Empty and zero-length
inputs contribute 0. Reject any interval whose end is earlier than its start with
ValueError. Preserve the caller's list and its order. No I/O, dependencies or imports.

Public checks:
- test_overlap: [(9,11),(1,4),(3,7),(6,8),(8,8)] must return 9.
- test_empty_and_zero: [] and [(2,2),(-4,-4)] must return 0.
- test_reversed: [(7,6)] must raise ValueError.
- test_no_mutation: [(7,8),(0,2),(4,4)] must return 3; caller data must stay identical.
"""
_TEST = b'''# Trusted, fixed fixture harness. Run under isolated, no-site Python.
import os
import sys
sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))
from elapsed import Covered

def check(points, wanted):
    data = [list(p) for p in points]
    before = [p[:] for p in data]
    try:
        got = Covered(data)
        answer = wanted is not None and type(got) is int and got == wanted
    except ValueError:
        answer = wanted is None
    except Exception:
        answer = False
    return bool(answer and before == data)

def reference(points):
    cells = set()
    for lo, hi in points:
        if hi < lo:
            return None
        cells.update(range(lo, hi))
    return len(cells)

def main():
    public = [
        ("test_overlap", check([(9,11),(1,4),(3,7),(6,8),(8,8)],9)),
        ("test_empty_and_zero", check([],0) and check([(2,2),(-4,-4)],0)),
        ("test_reversed", check([(7,6)],None)),
        ("test_no_mutation", check([(7,8),(0,2),(4,4)],3)),
    ]
    points = [
        [], [(-2,-2)], [(-5,-2)], [(0,4),(4,9)], [(9,11),(1,3)],
        [(-5,6),(-4,2),(1,3)], [(1,2),(1,2),(1,2)], [(4,6),(1,5),(2,4)],
        [(0,1),(4,5),(2,3)], [(-5,-1),(-3,2),(0,6)],
        [(1,2),(6,5)], [(6,5),(0,0)], [(-4,-4),(1,7),(3,3)],
        [(10,12),(-9,-6),(-8,-1),(15,15)], [(0,3),(3,3),(3,8)],
        [(5,9),(-2,0),(0,4),(1,6)], [(-5,-3),(-3,-3),(-8,-8)],
        [(3,0),(0,3)], [(-10,10),(10,-3),(1,1)], [(0,1),(3,5),(5,8),(2,7)],
    ]
    verdict = public + [("test_private_%02d" % (i+1), check(p,reference(p))) for i,p in enumerate(points)]
    for name, good in verdict:
        print(name + ": " + ("PASS" if good else "FAIL"))
    passed = sum(good for _,good in verdict)
    print(("OK" if passed == len(verdict) else "FAILED") + " %d/%d" % (passed,len(verdict)))
    return 0 if passed == len(verdict) else 1
if __name__ == "__main__":
    sys.exit(main())
'''
_SEED = {"README.md":_TASK,"elapsed.py":_BASE,"test_elapsed.py":_TEST}
def _sha(b):
    return hashlib.sha256(b).hexdigest()
BEFORE_SHA256 = _sha(_BASE)
def _git_objects():
    objects = {}
    def add(kind, body):
        data = (kind+" "+str(len(body))).encode("ascii")+b"\0"+body
        oid = hashlib.sha1(data).hexdigest()
        objects[".git/objects/"+oid[:2]+"/"+oid[2:]] = zlib.compress(data)
        return oid
    tree = b"".join(b"100644 "+n.encode()+b"\0"+bytes.fromhex(add("blob",b)) for n,b in sorted(_SEED.items()))
    tid = add("tree", tree)
    by = "OrbitRun Fixture <fixture@orbitrun.invalid> 946684800 +0000\n"
    cid = add("commit", ("tree "+tid+"\nauthor "+by+"committer "+by+"\nSeed isolated Python elapsed fixture\n").encode())
    return cid,objects
BASE_COMMIT,_OBJECTS = _git_objects()
_META = {**_OBJECTS, ".git/HEAD":b"ref: refs/heads/main\n",".git/refs/heads/main":(BASE_COMMIT+"\n").encode(),
         ".git/config":b"[core]\n\trepositoryformatversion = 0\n\tfilemode = false\n\tbare = false\n\tautocrlf = false\n"}
_TEST_NAMES = ("test_overlap","test_empty_and_zero","test_reversed","test_no_mutation")+tuple("test_private_%02d"%i for i in range(1,21))

_X = {f"x{i}":f"x{i}" for i in range(6)}
_B = {f"b{i}":f"b{i}" for i in range(3)}
_NAMES = {**_X,**_B,"count":"count","start":"lo","end":"hi","index":"ix","true":"True","false":"False"}
_CMP = {ast.Eq:"==",ast.NotEq:"!=",ast.Lt:"<",ast.LtE:"<=",ast.Gt:">",ast.GtE:">="}
class _Bad(ValueError):
    pass
def _require(ok):
    if not ok:
        raise _Bad("invalid_bounded_program")
def _expr(s, inloop):
    _require(type(s) is str and 0<len(s)<=160 and re.fullmatch(r"[a-zA-Z0-9+()<>=! \t-]+",s,re.ASCII))
    try:
        x=ast.parse(s.strip(),mode="eval").body  # parse only; no eval/exec or raw source emission.
    except (SyntaxError,ValueError,RecursionError):
        raise _Bad("invalid_bounded_program") from None
    left=[48]
    def get(z,depth=0):
        left[0]-=1;_require(depth<=12 and left[0]>=0)
        recur=lambda n:get(n,depth+1)
        if type(z) is ast.Name:
            name=z.id
            _require(name in _NAMES and (inloop or name not in ("start","end","index")))
            return ("bool" if name in _B or name in ("true","false") else "int"),_NAMES[name]
        if type(z) is ast.Constant:
            if type(z.value) is bool: return "bool",("True" if z.value else "False")
            _require(type(z.value) is int and 0<=z.value<=1024)
            return "int",str(z.value)
        if type(z) is ast.UnaryOp:
            t,v=recur(z.operand)
            if type(z.op) is ast.Not and t=="bool": return "bool","(not "+v+")"
            _require(type(z.op) is ast.USub and t=="int")
            return "int","(-"+v+")"
        if type(z) is ast.BinOp:
            a,av=recur(z.left);b,bv=recur(z.right)
            _require(a==b=="int" and type(z.op) in (ast.Add,ast.Sub))
            return "int","("+av+(" + " if type(z.op) is ast.Add else " - ")+bv+")"
        if type(z) is ast.BoolOp:
            _require(type(z.op) in (ast.And,ast.Or) and 2<=len(z.values)<=12)
            vals=[recur(v) for v in z.values];_require(all(t=="bool" for t,_ in vals))
            return "bool","("+(" and " if type(z.op) is ast.And else " or ").join(v for _,v in vals)+")"
        if type(z) is ast.Compare:
            _require(len(z.ops)==1 and len(z.comparators)==1 and type(z.ops[0]) in _CMP)
            a,av=recur(z.left);b,bv=recur(z.comparators[0])
            _require(a==b and (a=="int" or type(z.ops[0]) in (ast.Eq,ast.NotEq)))
            return "bool","("+av+" "+_CMP[type(z.ops[0])]+" "+bv+")"
        raise _Bad("invalid_bounded_program")
    return get(x)

def _parse(raw):
    def pairs(pairs):
        d={}
        for k,val in pairs:
            _require(k not in d)
            d[k]=val
        return d
    try:
        obj=json.loads(raw.decode("utf-8","strict"),object_pairs_hook=pairs,parse_constant=lambda _:(_require(False)))
    except (ValueError,UnicodeDecodeError,RecursionError):
        raise _Bad("invalid_bounded_program") from None
    _require(type(obj) is dict and set(obj)=={"order","code"} and type(obj["order"]) is str)
    order=obj["order"];body=obj["code"]
    _require(order in ("none","start","end") and type(body) is list and 1<=len(body)<=96)
    lines=["# Rendered from the validated local model program.","def Covered(spans):",
           "    x0 = x1 = x2 = x3 = x4 = x5 = 0","    b0 = b1 = b2 = False",
           {"none":"    items = list(spans)","start":"    items = sorted(spans, key=lambda pair: pair[0])",
            "end":"    items = sorted(spans, key=lambda pair: pair[1])"}[order],"    count = len(items)"]
    stack=[]; loops=0; last=""
    for row in body:
        _require(type(row) is dict and type(row.get("op")) is str)
        op=row["op"]
        fields={"set":{"op","dst","expr"},"if":{"op","expr"},"return":{"op","expr"}}
        _require(set(row)==fields.get(op,{"op"}))
        inloop="loop" in stack
        def emit(txt):
            lines.append("    "*(1+len(stack))+txt)
        if op=="for_each":
            _require(not inloop and loops<4);loops+=1
            emit("for ix, (lo, hi) in enumerate(items):");stack.append("loop");emit("pass")
        elif op=="if":
            t,val=_expr(row["expr"],inloop);_require(t=="bool")
            emit("if "+val+":");stack.append("if");emit("pass")
        elif op=="else":
            _require(stack and stack[-1]=="if")
            stack.pop();emit("else:");stack.append("else");emit("pass")
        elif op=="end":
            _require(stack);stack.pop()
        elif op=="set":
            dst=row["dst"];_require(type(dst) is str and (dst in _X or dst in _B))
            t,val=_expr(row["expr"],inloop);_require(t==("int" if dst in _X else "bool"))
            emit(_NAMES[dst]+" = "+val)
        elif op in ("break","continue"):
            _require(inloop);emit("break" if op=="break" else "continue")
        elif op=="return":
            t,val=_expr(row["expr"],inloop);_require(t=="int")
            emit("return "+val)
        elif op=="reject":
            emit('raise ValueError("invalid interval")')
        else:
            raise _Bad("invalid_bounded_program")
        _require(len(stack)<=8);last=op
    _require(not stack and last in ("return","reject"))
    src=("\n".join(lines)+"\n").encode("ascii")
    _require(len(src)<=32768)
    # Independent check on rendered output. No attribute, import, arbitrary helper,
    # while, comprehension, globals, f-string, dotted call, keyword expansion, etc.
    try: tree=ast.parse(src,mode="exec")
    except (SyntaxError,RecursionError): raise _Bad("invalid_bounded_program") from None
    allowed={ast.Module,ast.FunctionDef,ast.arguments,ast.arg,ast.Assign,ast.Name,ast.Store,ast.Load,ast.Constant,
             ast.Call,ast.keyword,ast.Lambda,ast.Subscript,ast.For,ast.Tuple,ast.If,ast.Pass,ast.Return,ast.Raise,
             ast.Break,ast.Continue,ast.UnaryOp,ast.USub,ast.Not,ast.BinOp,ast.Add,ast.Sub,ast.Compare,
             ast.BoolOp,ast.And,ast.Or,*_CMP}
    safe_calls={"len","list","sorted","enumerate","ValueError"}
    names={*_X,*_B,"items","count","lo","hi","ix","pair","spans",*safe_calls}
    _require(len(tree.body)==1 and type(tree.body[0]) is ast.FunctionDef and tree.body[0].name=="Covered")
    for n in ast.walk(tree):
        _require(type(n) in allowed)
        if type(n) is ast.Name: _require(n.id in names)
        if type(n) is ast.Call: _require(type(n.func) is ast.Name and n.func.id in safe_calls)
    return src

def _plain_python(raw):
    # The fixture permits pure interval math only, not arbitrary model code.
    try:
        src=raw.decode("ascii").strip()+"\n"
        tree=ast.parse(src)
    except (SyntaxError,UnicodeError,RecursionError):
        raise _Bad("invalid_bounded_program") from None
    _require(len(tree.body)==1 and type(tree.body[0]) is ast.FunctionDef)
    fn=tree.body[0]
    _require(fn.name=="Covered" and not fn.decorator_list and fn.returns is None
             and not getattr(fn,"type_params",[]) and fn.type_comment is None)
    _require(ast.dump(fn.args)==ast.dump(ast.parse("def Covered(spans): pass").body[0].args))
    calls={"sorted","len","min","max","ValueError","range"}
    allowed={ast.Assign,ast.AugAssign,ast.Name,ast.Store,ast.Load,ast.Constant,
             ast.Call,ast.For,ast.Tuple,ast.List,ast.If,ast.Pass,ast.Return,ast.Raise,
             ast.Break,ast.Continue,ast.UnaryOp,ast.USub,ast.Not,ast.BinOp,ast.Add,ast.Sub,
             ast.Compare,ast.Is,ast.IsNot,ast.BoolOp,ast.And,ast.Or,ast.Subscript,*_CMP}
    for stmt in fn.body:
        for n in ast.walk(stmt):
            _require(type(n) in allowed)
            if type(n) is ast.Name:
                _require(re.fullmatch(r"[A-Za-z][A-Za-z0-9_]{0,30}",n.id) is not None)
                if type(n.ctx) is ast.Store: _require(n.id not in calls)
            elif type(n) is ast.Call:
                _require(type(n.func) is ast.Name and n.func.id in calls and not n.keywords)
                if n.func.id=="range":
                    # Iterating over the length of a fixture list is bounded.
                    _require(len(n.args)==1 and type(n.args[0]) is ast.Call and type(n.args[0].func) is ast.Name
                             and n.args[0].func.id=="len" and len(n.args[0].args)==1 and type(n.args[0].args[0]) is ast.Name)
            elif type(n) is ast.Subscript: _require(type(n.ctx) is ast.Load)
            elif type(n) is ast.Constant: _require(n.value is None or type(n.value) in (int,bool,str))
    try: compile(src,"elapsed.py","exec")
    except (SyntaxError,RecursionError): raise _Bad("invalid_bounded_program") from None
    return src.encode()

class _Case:
    pass
def _fail(code):
    raise RuntimeError(code)
def _dirid(p):
    st=p.lstat()
    if (not stat.S_ISDIR(st.st_mode) or p!=p.resolve(strict=True) or
            st.st_uid!=os.getuid() or st.st_mode&0o077): _fail("private_fixture_directory_unverified")
    return st.st_dev,st.st_ino
def _fresh(path,data):
    fd=os.open(path,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_NOFOLLOW|os.O_CLOEXEC,0o600)
    with os.fdopen(fd,"wb") as f: f.write(data)
def _read(path,cap):
    fd=os.open(path,os.O_RDONLY|os.O_NOFOLLOW|os.O_NONBLOCK|os.O_CLOEXEC)
    with os.fdopen(fd,"rb") as f:
        st=os.fstat(f.fileno())
        if not stat.S_ISREG(st.st_mode) or st.st_uid!=os.getuid() or st.st_nlink!=1 or st.st_size>cap:
            _fail("private_fixture_file_unverified")
        data=f.read(cap+1)
        if len(data)!=st.st_size: _fail("private_fixture_file_changed")
        return data
def _run(c,argv,timeout=8):
    # No shell, model arguments, external PATH, user profile, network provider or
    # detached process group. The imported harness is exact fixed synthetic bytes.
    try:
        cp=subprocess.run(argv,cwd=c.repo,env=c._env,stdin=subprocess.DEVNULL,
                stdout=subprocess.PIPE,stderr=subprocess.STDOUT,close_fds=True,
                start_new_session=False,timeout=timeout,check=False)
    except (OSError,subprocess.TimeoutExpired):
        _fail("isolated_fixture_process_unavailable_or_timed_out")
    if len(cp.stdout)>131072: _fail("fixture_output_limit")
    return cp.returncode,cp.stdout
def _git(c,*args):
    rc,out=_run(c,[c._git,"--no-pager","--no-optional-locks","-c","core.hooksPath=/dev/null",
        "-c","core.fsmonitor=false","-c","core.attributesfile=/dev/null","-c","core.excludesfile=/dev/null",
        "-c","core.untrackedcache=false","-c","diff.autoRefreshIndex=false","-c","gc.auto=0",*args])
    if rc: _fail("pinned_synthetic_git_check_failed")
    return out
def _scope(c,after,index=True):
    if _dirid(c._root)!=c._id or _dirid(c.repo)!=c._repoid: _fail("fixture_directory_replaced")
    expected={**_META,**_SEED}
    if index: expected[".git/index"]=c._index
    dirs={""}
    for n in expected:
        parts=n.split("/")[:-1]
        dirs.update("/".join(parts[:i]) for i in range(1,len(parts)+1))
    paths=dirs|set(expected)
    for n in sorted(dirs):
        d=c.repo/n;_dirid(d)
        children={s.rsplit("/",1)[-1] for s in paths if s and s.rpartition("/")[0]==n}
        if set(os.listdir(d))!=children: _fail("unexpected_fixture_entry")
    for n,b in expected.items():
        value=_read(c.repo/n,65536)
        if n=="elapsed.py":
            if _sha(value)!=after: _fail("current_target_digest_changed")
        elif value!=b: _fail("pinned_fixture_or_git_metadata_changed")
    if _git(c,"rev-parse","--verify","HEAD").strip()!=BASE_COMMIT.encode():
        _fail("pinned_git_commit_changed")
def _tests(c):
    rc,out=_run(c,[c._python,"-I","-S","-B",str(c.repo/"test_elapsed.py")])
    try: txt=out.decode("ascii","strict")
    except UnicodeDecodeError: _fail("invalid_fixed_python_test_output")
    lines=txt.splitlines()
    if len(lines)!=TOTAL+1: _fail("incomplete_fixed_python_test_output")
    states={}
    for n,l in zip(_TEST_NAMES,lines[:-1]):
        if l not in (n+": PASS",n+": FAIL"): _fail("unexpected_fixed_python_test_event")
        states[n]=l.endswith(": PASS")
    passed=sum(states.values())
    want=0 if passed==TOTAL else 1
    if rc!=want or lines[-1]!=(("OK" if not want else "FAILED")+" %d/%d"%(passed,TOTAL)):
        _fail("missing_fixed_python_test_terminal")
    return rc,passed,txt,states
def prepare_case(work):
    """Seed the real private Git checkout, then run its immutable Python test program red."""
    work=Path(work)
    if (os.name!="posix" or not hasattr(os,"O_NOFOLLOW") or not work.is_absolute()
            or work.parent!=Path("/tmp") or not re.fullmatch(r"orbitrun-colab-job-[a-z0-9_]{8,64}",work.name)):
        _fail("private_job_in_tmp_required")
    _dirid(work)
    git=next((str(Path(p).resolve()) for p in ("/usr/bin/git","/bin/git") if Path(p).is_file() and os.access(p,os.X_OK)),None)
    py=Path(sys.executable).resolve(strict=True)
    if not git or py.parent not in (Path("/usr/local/bin"),Path("/usr/bin")) or not re.fullmatch(r"python3(?:\.\d+)?",py.name): _fail("system_python_and_git_required")
    c=_Case(); c._root=Path(tempfile.mkdtemp(dir=work,prefix="orbitrun-a-"));c._id=_dirid(c._root)
    c.repo=c._root/"case-a";c.repo.mkdir(mode=0o700);c._repoid=_dirid(c.repo);c._git=git;c._python=str(py)
    hom=c._root/"home";hom.mkdir(mode=0o700);c._env={
        "HOME":str(hom),"TMPDIR":str(c._root),"PATH":"/usr/bin:/bin","LC_ALL":"C","TZ":"UTC",
        "GIT_CONFIG_NOSYSTEM":"1","GIT_CONFIG_SYSTEM":"/dev/null","GIT_CONFIG_GLOBAL":"/dev/null",
        "GIT_ALLOW_PROTOCOL":"","GIT_OPTIONAL_LOCKS":"0","GIT_TERMINAL_PROMPT":"0","GIT_ATTR_NOSYSTEM":"1",
        "GIT_CEILING_DIRECTORIES":str(c._root),
    }
    # Create the six deterministic loose synthetic Git objects and refs. No user repository,
    # git init template, remotes, hooks, local credentials or network are consulted.
    files={**_META,**_SEED}
    parents=sorted({pr for k in files for pr in (c.repo/k).parents if pr!=c.repo and c.repo in pr.parents},key=lambda v:len(v.parts))
    for parent in parents: parent.mkdir(mode=0o700)
    for name,b in files.items(): _fresh(c.repo/name,b)
    _scope(c,BEFORE_SHA256,index=False)
    _git(c,"read-tree","HEAD")
    _git(c,"update-index","--refresh")  # canonical initial stat cache, never an implicit rewrite after edits
    c._index=_read(c.repo/".git/index",16384);_scope(c,BEFORE_SHA256)
    if _git(c,"status","--porcelain=v1","-z","--untracked-files=all")!=b"": _fail("fixture_not_clean_at_baseline")
    rc,passed,output,events=_tests(c)
    if rc!=1 or events["test_overlap"] or passed==TOTAL: _fail("expected_python_baseline_not_red")
    _scope(c,BEFORE_SHA256)
    c.red_output=output;c.red_exit=rc;c.base_commit=BASE_COMMIT;c.instructions=instructions
    c.prompt=_TASK.decode()+"\n--- elapsed.py (original) ---\n"+_BASE.decode()
    c._used=False
    return c
def evaluate_case(case,raw):
    """One bounded model-authored proposal, one real run of the original immutable tests."""
    if type(case) is not _Case: _fail("unknown_case")
    c=case
    r={"status":"rejected","passed":0,"total":0,"reason":"","red_exit":c.red_exit,"green_exit":None,
       "green_ran":False,"red_output":c.red_output,"green_output":"","changed_files":[],"diff":"",
       "base_commit":BASE_COMMIT,"before_sha256":BEFORE_SHA256,"after_sha256":None,"raw_sha256":None}
    if c._used:
        r["reason"]="one_shot_already_used";return r
    _scope(c,BEFORE_SHA256)
    try: _fresh(c._root/"evaluation-reserved",b"one response only\n")
    except FileExistsError:
        r["reason"]="one_shot_already_used";return r
    c._used=True;r["after_sha256"]=BEFORE_SHA256
    if type(raw) is not bytes or len(raw)>65536:
        r["reason"]="invalid_or_oversized_model_program";return r
    r["raw_sha256"]=_sha(raw)
    if not 0<len(raw)<=16384:
        r["reason"]="invalid_or_oversized_model_program";return r
    # Preserve the original reply digest; allow a single exact code fence.
    proposal=raw.strip()
    outer=re.fullmatch(rb"```(?:python|py|json)\r?\n(.+?)\r?\n```",proposal,re.DOTALL)
    if outer and b"```" not in outer[1]: proposal=outer[1].strip()
    try: candidate=_parse(proposal) if proposal.startswith(b"{") else _plain_python(proposal)
    except _Bad:
        r["reason"]="invalid_bounded_program";return r
    digest=_sha(candidate)
    if digest==BEFORE_SHA256: _fail("unchanged_rendered_artifact")
    _scope(c,BEFORE_SHA256)
    stage=c._root/"validated-source";_fresh(stage,candidate);os.replace(stage,c.repo/"elapsed.py")
    _scope(c,digest)
    if (_git(c,"diff","--name-only","-z","--no-ext-diff","--no-textconv","HEAD","--")!=b"elapsed.py\0"
            or _git(c,"status","--porcelain=v1","-z","--untracked-files=all")!=b" M elapsed.py\0"):
        _fail("actual_git_scope_not_exactly_elapsed_py")
    diff=_git(c,"diff","--no-color","--no-ext-diff","--no-textconv","--no-renames","HEAD","--","elapsed.py").decode("ascii","strict")
    if not diff.startswith("diff --git a/elapsed.py b/elapsed.py\n") or diff.count("diff --git ")!=1:
        _fail("missing_actual_single_file_git_diff")
    rc,passed,output,events=_tests(c);_scope(c,digest)
    r.update(after_sha256=digest,changed_files=["elapsed.py"],diff=diff,green_ran=True,green_exit=rc,green_output=output,passed=passed,total=TOTAL)
    if rc==0 and passed==TOTAL: r["status"]="passed"
    else: r["reason"]="original_python_fixture_not_green"
    return r
