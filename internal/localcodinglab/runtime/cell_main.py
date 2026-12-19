"""Product-bound isolated Case A worker. Private ID matching is correlation, not authorization.
Only the external Go product ledger can accept this evidence. No general/native Codex pass.
"""
from __future__ import annotations
import ctypes, errno, fcntl, hashlib, importlib.util, json, os, platform, re, secrets, signal, socket, stat, sys, tempfile, time
from pathlib import Path

SCHEMA = "orbitrun.product-python-evidence/v2"
CLASS = "product-local-python-fixture-not-original-go-A"
REV = "851bf6e806efd8d0a36b00ddf55e13ccb7b8cd0a"
MODEL = "Qwen/Qwen3.5-4B"

def sha(data):
    return hashlib.sha256(data).hexdigest()

def safe_root(p):
    s=p.lstat()
    if not stat.S_ISDIR(s.st_mode) or s.st_uid!=os.getuid() or stat.S_IMODE(s.st_mode)&0o077 or p.resolve()!=p:
        raise RuntimeError("private local directory identity not verified")
    return p

def atomic_json(path,d):
    data=(json.dumps(d,ensure_ascii=False,sort_keys=True,indent=2)+"\n").encode()
    if len(data)>180_000: raise RuntimeError("evidence too large")
    tmp=path.with_name("."+path.name+"."+secrets.token_hex(8))
    with tmp.open("xb") as f:
        f.write(data);f.flush();os.fsync(f.fileno())
    os.replace(tmp,path)
    return sha(data)

def optional_safe_string(val,n):
    if not isinstance(val,str) or len(val.encode("utf-8"))>n: raise RuntimeError("unexpected receipt string")
    return val

def import_shipped(name):
    target=Path(__file__).resolve().parent/(name+".py")
    spec=importlib.util.spec_from_file_location(name,target)
    module=importlib.util.module_from_spec(spec);sys.modules[name]=module;spec.loader.exec_module(module)
    return module

def forbid_external_network():
    # A hard kernel guard during model and test phases, not an application offline hint.
    # Local UNIX domain sockets for CUDA/toolchain remain allowed. No model-created code executes.
    if platform.system()!="Linux": raise RuntimeError("Linux guard unavailable")
    so_domain=getattr(socket,"SO_DOMAIN",39)
    for fd in (int(n) for n in os.listdir("/proc/self/fd") if n.isdigit()):
        try: mode=os.fstat(fd).st_mode
        except FileNotFoundError: continue
        except OSError: continue
        if stat.S_ISSOCK(mode):
            with socket.socket(fileno=os.dup(fd)) as probe:
                if probe.getsockopt(socket.SOL_SOCKET,so_domain)!=socket.AF_UNIX:
                    raise RuntimeError("open non-local socket before model")
    try: sc=ctypes.CDLL("libseccomp.so.2",use_errno=True)
    except OSError as exc: raise RuntimeError("libseccomp unavailable; inference not sent") from exc
    class Arg(ctypes.Structure):
        _fields_=[("arg",ctypes.c_uint),("op",ctypes.c_uint),("a",ctypes.c_uint64),("b",ctypes.c_uint64)]
    sc.seccomp_init.argtypes=[ctypes.c_uint32];sc.seccomp_init.restype=ctypes.c_void_p
    sc.seccomp_syscall_resolve_name.argtypes=[ctypes.c_char_p];sc.seccomp_syscall_resolve_name.restype=ctypes.c_int
    sc.seccomp_rule_add_array.argtypes=[ctypes.c_void_p,ctypes.c_uint32,ctypes.c_int,ctypes.c_uint,ctypes.POINTER(Arg)]
    sc.seccomp_attr_set.argtypes=[ctypes.c_void_p,ctypes.c_uint,ctypes.c_uint32]
    sc.seccomp_load.argtypes=[ctypes.c_void_p];sc.seccomp_release.argtypes=[ctypes.c_void_p]
    ctx=sc.seccomp_init(0x7fff0000)
    if not ctx: raise RuntimeError("cannot prepare offline syscall guard")
    deny=0x50000|errno.EPERM
    try:
        if sc.seccomp_attr_set(ctx,4,1)!=0: raise RuntimeError("cannot enable all-thread offline guard")
        for name in ["socket","socketpair","io_uring_setup","io_uring_register","io_uring_enter"]:
            num=sc.seccomp_syscall_resolve_name(name.encode("ascii"))
            if num<0: raise RuntimeError("syscall guard unsupported")
            # SCMP_CMP_NE = 1. Only AF_UNIX is allowed for socket/socketpair.
            arg=Arg(0,1,socket.AF_UNIX,0)
            limited=name in ("socket","socketpair")
            if sc.seccomp_rule_add_array(ctx,deny,num,int(limited),ctypes.byref(arg) if limited else None)!=0:
                raise RuntimeError("cannot install offline socket guard")
        if sc.seccomp_load(ctx)!=0: raise RuntimeError("offline kernel guard refused; inference not sent")
    finally:
        sc.seccomp_release(ctx)
    for family in (socket.AF_INET,socket.AF_INET6):
        try: s=socket.socket(family,socket.SOCK_STREAM)
        except OSError as exc:
            if exc.errno==errno.EPERM: continue
            raise RuntimeError("offline guard could not be confirmed") from exc
        else: s.close();raise RuntimeError("offline guard not active")
    for k in ("HF_HUB_OFFLINE","TRANSFORMERS_OFFLINE","HF_DATASETS_OFFLINE","HF_HUB_DISABLE_TELEMETRY"):
        os.environ[k]="1"

def no_drive():
    # Read mount names only. Never list or read Drive, cloud credentials or browser data.
    with open("/proc/self/mountinfo","rb") as f:
        for line in f:
            parts=line.split(b" ")
            if len(parts)<6: continue
            label=parts[4].lower()
            if label==b"/content/drive" or label.startswith(b"/content/drive/") or b"drivefs" in line.lower() or b"colab/drive" in line.lower():
                raise RuntimeError("Drive is mounted; use a fresh runtime without Drive")

PINS = "f9e070be07b619ba8e10e631ce97e26d1c3783571fa4eed10aa9635af3597000"
SEED_HEAD = "a4e5cb2d63b5200cb7979b61f49b34da5434b572"
SEED_BEFORE = "2c11e40bd6ae67e840b7c8fa0f201f309b33b3a12bbcf590d94c95f8727a0419"

def product_binding(env):
    fields = {}
    for env_key, key, size in (("ORBITRUN_PRODUCT_TASK_ID","task_id",32),
                               ("ORBITRUN_PRODUCT_RUN_ID","run_id",32),
                               ("ORBITRUN_PRODUCT_SCOPE","scope",64)):
        val = env.get(env_key)
        if not isinstance(val,str) or re.fullmatch("[0-9a-f]{"+str(size)+"}", val, re.ASCII) is None:
            raise ValueError("missing or invalid product identity")
        fields[key] = val
    return fields

def _bounded_int(value,lo,hi):
    return type(value) is int and lo <= value <= hi

def raw_generation_receipt(result):
    if not isinstance(result,dict):
        raise RuntimeError("invalid local model receipt")
    if (result.get("model") != MODEL or result.get("revision") != REV or result.get("pins_sha256") != PINS
        or result.get("inference_provider") != "local_transformers" or result.get("finish_reason") != "eos"
        or result.get("network") != "seccomp_no_socket" or result.get("offline") is not True
        or result.get("gpu") not in ("Tesla T4","NVIDIA T4","NVIDIA Tesla T4") or result.get("cuda_capability")!="7.5"
        or result.get("device")!="cuda:0" or not _bounded_int(result.get("cuda_device"),0,0)
        or result.get("dtype")!="torch.float16"
        or not all(result.get(k) is True for k in ("all_parameters_cuda0","all_buffers_cuda0","input_output_cuda0"))
        or not _bounded_int(result.get("generation_calls"),1,1)
        or not _bounded_int(result.get("prompt_tokens"),1,2048) or not _bounded_int(result.get("output_tokens"),1,1024)
        or not _bounded_int(result.get("model_parameter_count"),4000000000,5500000000)
        or not _bounded_int(result.get("peak_cuda_bytes"),1,64<<30)
        or not _bounded_int(result.get("elapsed_ms"),0,600000)):
        raise RuntimeError("local model receipt does not match pinned offline CUDA generation")
    # Copy only evidence from the returning provider. Never turn a fence or an arbitrary
    # response dict into evidence of a model call, or include raw model text as metadata.
    keys=("model","revision","pins_sha256","inference_provider","offline","network","gpu","cuda_capability","dtype",
          "device","cuda_device","generation_calls","prompt_tokens","output_tokens","elapsed_ms",
          "all_parameters_cuda0","all_buffers_cuda0","input_output_cuda0","finish_reason","model_parameter_count","peak_cuda_bytes")
    return {k:result[k] for k in keys}

def checked_fixture_repo(case,job):
    repo=case.repo
    if not isinstance(repo,Path) or repo.resolve(strict=True)!=repo or not repo.is_dir():
        raise RuntimeError("fixture repository path is not canonical")
    rel=repo.relative_to(job)
    if len(rel.parts)!=2 or re.fullmatch(r"orbitrun-a-[a-z0-9_]{8,32}",rel.parts[0],re.ASCII) is None or rel.parts[1]!="case-a":
        raise RuntimeError("fixture repository outside private job")
    return rel.as_posix()

def check_candidate(a, baseline):
    if not isinstance(a,dict) or a.get("status") not in ("passed","rejected"):
        raise RuntimeError("unrecognized fixture result")
    if a["status"]!="passed": return False
    if (not _bounded_int(a.get("red_exit"),1,1) or not _bounded_int(a.get("green_exit"),0,0)
        or a.get("green_ran") is not True or not _bounded_int(a.get("passed"),24,24)
        or not _bounded_int(a.get("total"),24,24) or a.get("changed_files")!=["elapsed.py"]
        or a.get("base_commit")!=SEED_HEAD or a.get("before_sha256")!=SEED_BEFORE
        or not isinstance(a.get("after_sha256"),str) or not re.fullmatch("[0-9a-f]{64}",a["after_sha256"],re.ASCII)
        or a["before_sha256"]==a["after_sha256"] or a.get("red_output")!=baseline["red_output"]
        or not a.get("green_output") or not isinstance(a.get("diff"),str)
        or not a["diff"].startswith("diff --git a/elapsed.py b/elapsed.py\n")):
        raise RuntimeError("missing independent test or exact one-file change")
    return True

def blank(binding):
    return {"schema":SCHEMA,"classification":CLASS,**binding,"route":"orbitrun-product-local-python-case-v2","fixture_language":"python","formerly_system_go_required":False,"original_go_acceptance":False,
            "model_id":MODEL,"model_revision":REV,
            "reservation_issued":False,"inference_returned":False,"generation_status":"not-started",
            "native_A_pass":False,"native_B_C_D_E_pass":False,"native_provider_receipt":False,
            "native_stop_confirmed":False,"provider_calls_attempted":0,"status":"preflight",
            "utc_start":int(time.time()),"paid_api_used":False,"free_t4_attested_not_remotely_verified":True}

def main():
    if len(sys.argv)!=2: return 1
    try: binding=product_binding(os.environ)
    except ValueError: return 3  # No synthetic fallback or evidence under an unbound identity.
    os.umask(0o077)
    job=safe_root(Path(sys.argv[1]))
    if job.parent!=Path("/tmp") or Path.cwd()!=job or job.name!="orbitrun-colab-job-"+binding["run_id"]: return 1
    evfile=job/"evidence.json"; stagefile=job/"stage.json"
    if os.path.lexists(evfile) or os.path.lexists(stagefile): return 3
    v=blank(binding)
    def stage(s):
        v["status"]=s;atomic_json(stagefile,{"stage":s,**binding,"utc":int(time.time()),"reservation_issued":v["reservation_issued"],"inference_returned":v["inference_returned"]});print(s,flush=True)
    def finish():
        v["utc_finish"]=int(time.time());v["sha256_encoding"]="hash the UTF-8 file bytes";print("evidence.json SHA256",atomic_json(evfile,v),flush=True)
    lock=None
    try:
        if sys.platform!="linux" or os.environ.get("ORBITRUN_CHECKED_FREE_T4")!="yes" or not Path("/content").is_dir():
            raise RuntimeError("free Colab T4 confirmation/environment absent")
        no_drive()
        stable=Path("/tmp")/("orbitrun-product-python-single-turn-v2-"+str(os.getuid()))
        try: stable.mkdir(mode=0o700)
        except FileExistsError: pass
        safe_root(stable)
        lock=os.open(stable/"owner.lock",os.O_RDWR|os.O_CREAT|os.O_CLOEXEC|os.O_NOFOLLOW,0o600)
        fst=os.fstat(lock)
        if not stat.S_ISREG(fst.st_mode) or fst.st_uid!=os.getuid() or fst.st_nlink!=1: raise RuntimeError("invalid owner lock")
        fcntl.flock(lock,fcntl.LOCK_EX|fcntl.LOCK_NB)
        # The product ledger forbids replay of old task IDs. Keep the same
        # exclusive runtime lock, but do not block a separately approved task.
        reservation=stable/(binding["task_id"]+".json")
        if os.path.lexists(reservation):
            raise RuntimeError("task already fenced in this runtime; never retry it")
        stage("verifying-red-baseline")
        verifier=import_shipped("verifier_payload");case=verifier.prepare_case(job)
        v["fixture_repo"]=checked_fixture_repo(case,job)
        if not _bounded_int(case.red_exit,1,1) or case.base_commit!=SEED_HEAD:
            raise RuntimeError("pinned test baseline not verified")
        v["baseline"]={"red_output":optional_safe_string(case.red_output,8192),"red_exit":case.red_exit,"base_commit":case.base_commit}
        stage("checking-T4-and-already-downloaded-pinned-model")
        provider=import_shipped("provider")
        if (provider.MODEL,provider.REV,provider.PINS_SHA256)!=(MODEL,REV,PINS):
            raise RuntimeError("pinned local provider changed")
        handle=provider.prepare(confirmed_free_t4=True)
        stage("installing-offline-guard")
        forbid_external_network() # no prompts have been sent
        v["generation_network"]="new internet sockets denied by Linux seccomp, all process threads"
        fence={**binding,"model_revision":REV,"pins_sha256":PINS,"utc":int(time.time())}
        fd=os.open(reservation,os.O_WRONLY|os.O_CREAT|os.O_EXCL|os.O_CLOEXEC|os.O_NOFOLLOW,0o600)
        # A reservation is durable before the first model call. A lost return is
        # unknown, not "zero", "one", proof of execution, or permission to resubmit.
        v["reservation_issued"]=True;v["provider_calls_attempted"]=None;v["generation_status"]="reserved-outcome-unknown"
        with os.fdopen(fd,"wb") as f:f.write(json.dumps(fence).encode());f.flush();os.fsync(f.fileno())
        dfd=os.open(stable,os.O_RDONLY|os.O_DIRECTORY|os.O_CLOEXEC)
        try: os.fsync(dfd)
        finally: os.close(dfd)
        stage("one-generation-fenced")
        result=provider.generate(handle,verifier.instructions,case.prompt)
        receipt=raw_generation_receipt(result)
        v["in_process_generation"]=receipt;v["provider_calls_attempted"]=receipt["generation_calls"]
        v["inference_returned"]=True;v["generation_status"]="returned-with-pinned-provider-receipt"
        content=optional_safe_string(result.get("content"),32*1024).encode()
        kind=result.get("content_status"); digest=result.get("raw_output_sha256"); size=result.get("raw_output_bytes")
        if (not isinstance(digest,str) or not re.fullmatch("[0-9a-f]{64}",digest)
            or type(size) is not int or size < 0
            or kind not in ("returned","empty","over-limit-withheld")):
            raise RuntimeError("bad raw output identity")
        if kind=="over-limit-withheld":
            if content or size<=32*1024: raise RuntimeError("bad withheld output identity")
        elif len(content)!=size or sha(content)!=digest or (kind=="empty")!=(not bool(result["content"].strip())):
            raise RuntimeError("raw response digest inconsistent")
        v["raw_sha256"]=digest
        stage("independently-checking-model-output")
        if kind=="over-limit-withheld":
            a={"status":"rejected","reason":"oversized_model_program_withheld","passed":0,"total":0,
               "red_output":case.red_output,"red_exit":case.red_exit,"green_exit":None,"green_ran":False,
               "green_output":"","diff":"","changed_files":[],"base_commit":SEED_HEAD,
               "before_sha256":SEED_BEFORE,"after_sha256":SEED_BEFORE,"raw_sha256":digest}
        else:
            # Keep the bounded synthetic proposal locally to explain a rejection.
            if kind=="returned" and 0<len(content)<=16384:
                with (job/"model-proposal.txt").open("xb") as f:f.write(content)
            a=verifier.evaluate_case(case,content)
        keys={"status","passed","total","red_output","green_output","changed_files","diff","base_commit","before_sha256","after_sha256","raw_sha256","reason","red_exit","green_exit","green_ran"}
        v["case_result"]={k:a[k] for k in keys if k in a}
        if v["case_result"].get("raw_sha256")!=digest: raise RuntimeError("raw response digest inconsistent")
        passed=check_candidate(a,v["baseline"])
        if checked_fixture_repo(case,job)!=v["fixture_repo"]: raise RuntimeError("fixture repository moved")
        if passed:
            # A bounded accepted proposal and its actual diff can be reviewed;
            # the notebook never evaluates this text as code or shell.
            with (job/"accepted-program.txt").open("xb") as f:f.write(content)
            with (job/"candidate.diff").open("xb") as f:f.write(a["diff"].encode())
            stage("isolated-case-passed-not-native-A")
        else:
            stage("model-proposal-did-not-pass")
        finish();return 0 if passed else 2
    except (Exception,KeyboardInterrupt) as exc:
        typ=type(exc).__name__
        # Only bounded plain-text descriptions; do not print remote response data, URLs with query tokens,
        # raw model output, arbitrary library reprs, environment or account credentials.
        reason=str(exc) if isinstance(exc,(RuntimeError,ValueError,FileNotFoundError)) else typ
        if not re.fullmatch(r"[A-Za-z0-9 _.,:\-/()=;]{1,240}",reason) or ("http" in reason) or ("token=" in reason.lower()):reason=typ
        v["stop_reason"]=reason;v["last_verified_stage"]=v["status"]
        stage("blocked-after-fence-no-retry" if v["reservation_issued"] else "blocked-before-generation")
        finish();return 3
    finally:
        if lock is not None: os.close(lock)

if __name__=="__main__":sys.exit(main())
