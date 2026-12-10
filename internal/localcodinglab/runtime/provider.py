"""OrbitRun one-shot Colab T4 acceptance provider. Importing performs no I/O.

Public interface: preflight(), prepare(confirmed_free_t4=True) [preloaded files only],
generate(handle, system, prompt), close(handle).
Sources: https://huggingface.co/Qwen/Qwen3.5-4B/tree/851bf6e806efd8d0a36b00ddf55e13ccb7b8cd0a
https://huggingface.co/api/models/Qwen/Qwen3.5-4B?blobs=true .
Read only a preloaded pinned local HF snapshot: no downloading, pip, server, API,
repository code, Drive, notebook secrets or user-home cache. Free-tier status
cannot be attested here; the operator must verify it before local GPU use.
"""
from __future__ import annotations
import ctypes, errno, hashlib, importlib.metadata, importlib.util, json, os
import platform, select, shutil, signal, socket, stat, subprocess, sys, tempfile
import threading, time
from pathlib import Path

MODEL = "Qwen/Qwen3.5-4B"
REV = "851bf6e806efd8d0a36b00ddf55e13ccb7b8cd0a"
# Size, SHA-256. Config hashes verified over raw official pinned Git blobs;
# large-file hashes and sizes are the official Hub LFS records for that commit.
FILES = {
    "config.json":(3161,"ddc63e1c717afa86c865bb5e01313d89d72bb53b97ad4a8a03ba8510c0621670"),
    "chat_template.jinja":(7756,"a4aee8afcf2e0711942cf848899be66016f8d14a889ff9ede07bca099c28f715"),
    "model.safetensors.index.json":(76196,"cf3f798ee02ba45f9622aa8892a47369ab667d0afbf154ee7c2212de42e6302d"),
    "tokenizer_config.json":(16710,"316230d6a809701f4db5ea8f8fc862bc3a6f3229c937c174e674ff3ca0a64ac8"),
    "tokenizer.json":(12807982,"5f9e4d4901a92b997e463c1f46055088b6cca5ca61a6522d1b9f64c4bb81cb42"),
    "model.safetensors-00001-of-00002.safetensors":(5329398688,"26a93f066e1916adb13453dae5a0c707c0fbc71299ed98779571a907b8e74c61"),
    "model.safetensors-00002-of-00002.safetensors":(3990429408,"cb544bd9bfae93dc59b0f22b292f5933573854a7f9b97835c67060d7d910e188"),
}
PINS_SHA256=hashlib.sha256(json.dumps(FILES,sort_keys=True,separators=(",",":")).encode()).hexdigest()
TOTAL=sum(v[0] for v in FILES.values())
GiB=1<<30
VALIDATE_SECONDS=900
INFERENCE_SECONDS=600  # includes file re-verification and CUDA loading
MAX_INPUT=2048; MAX_OUTPUT=1024; MAX_CHARS=24*1024
_CUDA_READY=bytes([30])  # private pipe record separator, never a JSON first byte
SNAPSHOT=Path("/content/orbitrun-qwen-hf/models--Qwen--Qwen3.5-4B/snapshots")/REV
# The official immutable Git/LFS cache blob identifier per pinned API record.
# A SHA-1 Git object ID authorizes the path only; SHA-256 verifies every byte.
BLOB_IDS={
 "config.json":"557d961b205319c6a7da5f757f565b69b3967b7d",
 "chat_template.jinja":"a585dec894e63da457d9440ec6aa7caa16d20860",
 "model.safetensors.index.json":"fddda6039f7c1d17260c9e923b8a72fd025d9a86",
 "tokenizer_config.json":"eda48d3e75a8e59a8479ee4ec8b37f76e711d9c1",
 **{n:h for n,(_,h) in FILES.items() if n=="tokenizer.json" or n.endswith(".safetensors")},
}
class Locked(RuntimeError):pass
def _require(value,code):
    if not value:raise Locked(code)
def snapshot_manifest():
    return {"path":str(SNAPSHOT),"model":MODEL,"revision":REV,"pins_sha256":PINS_SHA256,"required_bytes":TOTAL,
        "files":{n:{"size":z,"sha256":h,"blob_id":BLOB_IDS[n]} for n,(z,h) in FILES.items()}}
def _strict_obj(s):
    def pairs(p):
        d={}
        for k,v in p:
            _require(k not in d,"DUPLICATE_JSON_KEY"); d[k]=v
        return d
    def bad(x): raise Locked("NONFINITE_JSON")
    v=json.loads(s,object_pairs_hook=pairs,parse_constant=bad)
    _require(isinstance(v,dict),"JSON_OBJECT_REQUIRED")
    return v
def _environment():
    _require(sys.platform=="linux" and platform.machine()=="x86_64" and Path("/content").is_dir() and not Path("/content").is_symlink(),"COLAB_LINUX_REQUIRED")
    _require(bool(os.environ.get("COLAB_RELEASE_TAG") or os.environ.get("COLAB_BACKEND_VERSION") or os.environ.get("COLAB_GPU")),"COLAB_RUNTIME_REQUIRED")
    _require(not any(x.split(" ")[4]=="/content/drive" or x.split(" ")[4].startswith("/content/drive/") for x in Path("/proc/self/mountinfo").read_text().splitlines()),"UNMOUNT_GOOGLE_DRIVE")
    _require(shutil.disk_usage("/content").free>=2*GiB,"INSUFFICIENT_EPHEMERAL_DISK")
def _ctxdir():
    _environment()
    return Path(tempfile.mkdtemp(prefix="orbitrun-lab-qwen-",dir="/content"))
def _env(root):
    # No os.environ copy, no Colab token provider and no authenticated Hub client.
    h=root/"home"; h.mkdir(exist_ok=True,mode=0o700)
    return {"HOME":str(h),"TMPDIR":str(root),"PATH":"/usr/local/cuda/bin:/usr/local/bin:/usr/bin:/bin",
      "LD_LIBRARY_PATH":"/usr/lib64-nvidia:/usr/local/nvidia/lib64:/usr/local/cuda/lib64:/usr/lib/x86_64-linux-gnu",
      "LANG":"C.UTF-8","LC_ALL":"C.UTF-8","XDG_CACHE_HOME":str(h/"cache"),"XDG_CONFIG_HOME":str(h/"config"),
      "HF_HOME":str(h/"hf"),"HF_TOKEN_PATH":str(h/"no-token"),"HF_HUB_DISABLE_IMPLICIT_TOKEN":"1",
      "HF_HUB_DISABLE_TELEMETRY":"1","HF_HUB_OFFLINE":"1","TRANSFORMERS_OFFLINE":"1",
      "DO_NOT_TRACK":"1","TORCH_HOME":str(h/"torch"),"TRITON_CACHE_DIR":str(h/"triton"),
      "TORCHINDUCTOR_CACHE_DIR":str(h/"inductor"),"CUDA_CACHE_PATH":str(h/"cuda"),
      "TOKENIZERS_PARALLELISM":"false","HF_HUB_DISABLE_PROGRESS_BARS":"1","CUDA_VISIBLE_DEVICES":"0"}
def _network_lock(*,unix_boot=False):
    # Before the trusted CUDA bootstrap only AF_UNIX may be created. After it,
    # deny all sockets, including pairs and alternate asynchronous submission.
    _require(sys.platform=="linux" and platform.machine()=="x86_64","NETWORK_LOCK_UNAVAILABLE")
    class Arg(ctypes.Structure):
        _fields_=[("arg",ctypes.c_uint),("op",ctypes.c_uint),("a",ctypes.c_uint64),("b",ctypes.c_uint64)]
    try:
        c=ctypes.CDLL(None,use_errno=True);s=ctypes.CDLL("libseccomp.so.2",use_errno=True)
        u=ctypes.c_uint32;p=ctypes.c_void_p;i=ctypes.c_int
        s.seccomp_init.argtypes=[u];s.seccomp_init.restype=p
        s.seccomp_syscall_resolve_name.argtypes=[ctypes.c_char_p];s.seccomp_syscall_resolve_name.restype=i
        s.seccomp_rule_add_array.argtypes=[p,u,i,u,ctypes.POINTER(Arg)];s.seccomp_rule_add_array.restype=i
        s.seccomp_attr_set.argtypes=[p,u,u];s.seccomp_attr_set.restype=i
        s.seccomp_load.argtypes=[p];s.seccomp_load.restype=i;s.seccomp_release.argtypes=[p]
        _require(c.prctl(38,1,0,0,0)==0,"NETWORK_LOCK_UNAVAILABLE")
        f=s.seccomp_init(0x7fff0000);_require(f,"NETWORK_LOCK_UNAVAILABLE")
        try:
            # SCMP_FLTATR_CTL_TSYNC=4: load must also apply to existing CUDA threads.
            _require(s.seccomp_attr_set(f,4,1)==0,"NETWORK_TSYNC_UNAVAILABLE")
            names=(b"socket",b"socketpair",b"io_uring_setup",b"io_uring_register",b"io_uring_enter")
            for n in names+(() if unix_boot else (b"connect",b"bind",b"listen",b"accept",b"accept4")):
                num=s.seccomp_syscall_resolve_name(n)
                limited=unix_boot and n in (b"socket",b"socketpair")
                arg=Arg(0,1,socket.AF_UNIX,0) # SCMP_CMP_NE
                _require(num>=0 and s.seccomp_rule_add_array(f,0x50000|errno.EPERM,num,int(limited),ctypes.byref(arg) if limited else None)==0,"NETWORK_LOCK_UNAVAILABLE")
            _require(s.seccomp_load(f)==0,"NETWORK_LOCK_UNAVAILABLE")
        finally:s.seccomp_release(f)
        for family in (socket.AF_INET,socket.AF_INET6)+(() if unix_boot else (socket.AF_UNIX,)):
            try: probe=socket.socket(family,socket.SOCK_STREAM)
            except OSError as e: _require(e.errno==errno.EPERM,"NETWORK_LOCK_UNVERIFIED")
            else: probe.close();raise Locked("NETWORK_LOCK_UNVERIFIED")
        if not unix_boot:
            try:a,b=socket.socketpair()
            except OSError as e:_require(e.errno==errno.EPERM,"NETWORK_LOCK_UNVERIFIED")
            else:a.close();b.close();raise Locked("NETWORK_LOCK_UNVERIFIED")
    except (OSError,AttributeError):raise Locked("NETWORK_LOCK_UNAVAILABLE") from None

def _socket_fds():
    # Check even non-shared descriptor tables of this disposable worker's threads.
    out=set()
    try:
        for tid in os.listdir("/proc/self/task"):
            base="/proc/self/task/"+tid
            try:
                fds=os.listdir(base+"/fd")
            except FileNotFoundError:
                _require(not os.path.isdir(base),"CUDA_FD_AUDIT_UNAVAILABLE");continue  # task exited
            for n in fds:
                try: st=os.stat(base+"/fd/"+n)
                except FileNotFoundError:continue  # task exited or enumeration fd closed
                if stat.S_ISSOCK(st.st_mode):out.add((int(n),st.st_dev,st.st_ino))
    except OSError:raise Locked("CUDA_FD_AUDIT_UNAVAILABLE") from None
    return out

def _cuda_init():
    try:
        import torch  # trusted installed system package only; no model or HF imports
        torch.cuda.init()
    except Exception:raise Locked("CUDA_INIT_FAILED_BEFORE_DATA") from None

def _seal_cuda(init=_cuda_init):
    _network_lock(unix_boot=True)
    _require(not _socket_fds(),"SOCKET_INHERITED_BEFORE_CUDA")
    init()
    opened=_socket_fds();_require(len(opened)<=1,"AMBIGUOUS_CUDA_SOCKETS")
    _network_lock()
    _require(_socket_fds()==opened,"CUDA_SOCKET_IDENTITY_CHANGED")
    if opened:
        fd,dev,ino=next(iter(opened))
        # A retained duplicate pins the original socket object while its
        # exact identity and family are checked. Never close inherited/unknown FDs.
        try:
            with socket.socket(fileno=os.dup(fd)) as sock:
                held=os.fstat(sock.fileno());cur=os.fstat(fd)
                _require(fd>2 and (held.st_dev,held.st_ino)==(dev,ino)==(cur.st_dev,cur.st_ino)
                         and sock.getsockopt(socket.SOL_SOCKET,socket.SO_DOMAIN)==socket.AF_UNIX,"CUDA_SOCKET_IDENTITY_CHANGED")
                os.close(fd)
        except OSError:raise Locked("CUDA_SOCKET_IDENTITY_CHANGED") from None
    _require(not _socket_fds(),"SOCKET_REMAINS_AFTER_CUDA")
def _memory():
    mem=int(next(x.split()[1] for x in Path("/proc/meminfo").read_text().splitlines() if x.startswith("MemAvailable:")))*1024
    for limit,used in (("/sys/fs/cgroup/memory.max","/sys/fs/cgroup/memory.current"),("/sys/fs/cgroup/memory/memory.limit_in_bytes","/sys/fs/cgroup/memory/memory.usage_in_bytes")):
        if Path(limit).is_file() and Path(used).is_file():
            s=Path(limit).read_text().strip()
            if s!="max":mem=min(mem,int(s)-int(Path(used).read_text().strip()))
    return mem
def _hardware():
    _require(_memory()>=6*GiB,"INSUFFICIENT_RAM")
    try:
        import torch, transformers, accelerate, safetensors
        from transformers import AutoTokenizer
        from transformers.models.qwen3_5.modeling_qwen3_5 import Qwen3_5ForConditionalGeneration
        from tokenizers import Tokenizer
        import jinja2
    except Exception: raise Locked("NATIVE_QWEN_TRANSFORMERS_DEPENDENCIES_REQUIRED") from None
    _require(torch.cuda.is_available() and torch.cuda.device_count()==1,"ONE_CUDA_GPU_REQUIRED")
    name=torch.cuda.get_device_name(0)
    _require(name in ("Tesla T4","NVIDIA T4","NVIDIA Tesla T4") and torch.cuda.get_device_capability(0)==(7,5),"T4_REQUIRED")
    free,total=torch.cuda.mem_get_info(0)
    _require(total>=14*GiB and free>=12*GiB,"INSUFFICIENT_T4_VRAM")
    try:
        _require(torch.tensor([1,2,3,4],device="cuda:0",dtype=torch.int32).sum().item()==10,"CUDA_MATH_AFTER_SEAL_FAILED")
        torch.cuda.synchronize(0)
    except Exception:raise Locked("CUDA_MATH_AFTER_SEAL_FAILED") from None
    versions={n:importlib.metadata.version(n) for n in ("torch","transformers","accelerate","safetensors","tokenizers")}
    return {"gpu":name,"cuda_capability":"7.5","vram_free_bytes":free,"vram_total_bytes":total,"versions":versions,"network":"seccomp_no_socket"}
def _owned_regular(st):
    return stat.S_ISREG(st.st_mode) and st.st_uid==os.getuid() and st.st_nlink>=1 and st.st_mode&0o002==0
def _digest_file(path,expected):
    size,digest=expected;before=path.lstat()
    _require(_owned_regular(before) and before.st_size==size,"LOCAL_ASSET_IDENTITY_MISMATCH")
    h=hashlib.sha256();n=0
    with os.fdopen(os.open(path,os.O_RDONLY|os.O_NOFOLLOW),"rb") as src:
        st=os.fstat(src.fileno());_require((st.st_dev,st.st_ino)==(before.st_dev,before.st_ino),"LOCAL_ASSET_CHANGED")
        while chunk:=src.read(4<<20):h.update(chunk);n+=len(chunk)
        after=os.fstat(src.fileno())
    _require(n==size and h.hexdigest()==digest and (st.st_size,st.st_mtime_ns,st.st_ctime_ns)==(after.st_size,after.st_mtime_ns,after.st_ctime_ns),"LOCAL_ASSET_IDENTITY_MISMATCH")
    return (st.st_dev,st.st_ino)
# A fixed, shallow allowlist. Never enumerate /content itself, Drive, home,
# OS caches or arbitrary directories named by the caller or model.
_CACHE_BASES=(("orbitrun-qwen-hf",),("qwen35_4b",),("Qwen3.5-4B",),("qwen3.5-4b",))
_REPO="models--Qwen--Qwen3.5-4B"
_SLOTS=("cfg","template","index","tokcfg","tokens","shard1","shard2")
def _mount_id(fd):
    with open("/proc/self/fdinfo/"+str(fd),encoding="ascii") as f:
        for line in f:
            if line.startswith("mnt_id:"):return int(line.split()[1])
    raise Locked("CACHE_MOUNT_ID_UNAVAILABLE")
def _embedded_template(directory):
    # The tokenizer configuration is already hash-verified in this private
    # staging directory. A template is usable only if its own original pin matches.
    source=directory/"tokenizer_config.json"
    _digest_file(source,FILES["tokenizer_config.json"])
    value=_strict_obj(source.read_bytes()).get("chat_template")
    if isinstance(value,list):values=[x.get("template") for x in value if isinstance(x,dict) and x.get("name")=="default"]
    elif isinstance(value,dict):values=[value.get("default")]
    else:values=[value]
    size,digest=FILES["chat_template.jinja"]
    for item in values:
        if not isinstance(item,str):continue
        original=item.encode()
        for candidate in (original,original+b"\n"):
            if len(candidate)!=size or hashlib.sha256(candidate).hexdigest()!=digest:continue
            with (directory/"chat_template.jinja").open("xb") as out:out.write(candidate)
            return True
    return False
def _bind_preloaded(content,root):
    # Only _validate_and_stage supplies /content in production; separate arguments
    # allow small, local fixtures. Source directories stay open by fd, O_NOFOLLOW;
    # file names from one directory can never select their own parent.
    flags=os.O_RDONLY|os.O_DIRECTORY|os.O_NOFOLLOW|os.O_CLOEXEC
    top=os.open(content,flags); opened={():top}; mount=_mount_id(top)
    found={n:[] for n in FILES}; wrong=set(); seen_dirs=set(); forms={"r":0,"l":0,"b":0}
    reverse={v:k for k,v in BLOB_IDS.items()}
    slot=dict(zip(FILES,_SLOTS)); bysize={sz:n for n,(sz,_) in FILES.items()}
    def sub(parts):
        if parts in opened:return opened[parts]
        parent=sub(parts[:-1])
        if parent is None:return None
        try:fd=os.open(parts[-1],flags,dir_fd=parent)
        except FileNotFoundError:opened[parts]=None;return None
        except OSError:raise Locked("UNSAFE_CACHE_DIRECTORY") from None
        opened[parts]=fd;st=os.fstat(fd)
        _require(_mount_id(fd)==mount and st.st_uid==os.getuid() and st.st_mode&0o002==0,"UNSAFE_CACHE_DIRECTORY")
        return fd
    def add(n,fd,item,form,rank):
        if fd is None:return
        try:st=os.stat(item,dir_fd=fd,follow_symlinks=False)
        except FileNotFoundError:return
        if not _owned_regular(st) or st.st_size!=FILES[n][0]:
            wrong.add(n);return
        forms[form]+=1
        ids=(st.st_dev,st.st_ino)
        if not any(c[3]==ids for c in found[n]):
            found[n].append((rank,fd,item,ids,form))
    def collect(parts,blobparts,rank):
        fd=sub(parts)
        if fd is None:return
        seen_dirs.add(parts)
        bfd=sub(blobparts) if blobparts is not None else None
        with os.scandir(fd) as it:
            entries=[]
            for e in it:
                if len(entries)>=128:raise Locked("MODEL_DIRECTORY_ENTRY_LIMIT")
                entries.append(e.name)
        for item in sorted(entries):
            if not item or item.startswith(".") or len(item)>180:continue
            try:st=os.stat(item,dir_fd=fd,follow_symlinks=False)
            except FileNotFoundError:continue
            n=item if item in FILES else None
            if stat.S_ISLNK(st.st_mode):
                # Only standard HF links from this exact revision to the same
                # repository's name-pinned blob. No resolve() on untrusted links.
                link=os.readlink(item,dir_fd=fd);target=reverse.get(link.rsplit("/",1)[-1])
                if n is None and (target is None or blobparts is None):continue
                _require(blobparts is not None and target is not None and (n is None or n==target)
                         and link in ("../../blobs/"+BLOB_IDS[target],str(content.joinpath(*blobparts,BLOB_IDS[target]))),
                         "SNAPSHOT_LINK_TARGET_NOT_PINNED")
                add(target,bfd,BLOB_IDS[target],"l",rank)
            elif stat.S_ISREG(st.st_mode):
                k=n or bysize.get(st.st_size)
                if k:add(k,fd,item,"r",rank+(0 if n else 20))
            elif n is not None:
                wrong.add(n)
    def diagnostic(state,missing=()):
        labels=",".join(slot[n] for n in missing)
        return "%s dirs=%d matched=%d/7 regular=%d links=%d blobs=%d%s"%(state,len(seen_dirs),sum(bool(v) for v in found.values()),forms["r"],forms["l"],forms["b"]," missing="+labels if labels else "")
    try:
        # First the exact snapshot actually loaded by Colab; other named project
        # roots can hold raw ordinary files. Direct blob lookup only by known ID.
        for i,base in enumerate(_CACHE_BASES+((),)):
            repo=base+(_REPO,); blobs=repo+("blobs",)
            collect(repo+("snapshots",REV),blobs,3*i)
            bfd=sub(blobs)
            if bfd is not None:
                seen_dirs.add(blobs)
                for n,identity in BLOB_IDS.items():add(n,bfd,identity,"b",3*i+1)
            if all(found.values()):break  # complete preferred HF layout: do not inspect other roots
            if base:collect(base,None,3*i+2)
            if all(found.values()):break
        missing=[n for n in FILES if not found[n] and n!="chat_template.jinja"]
        if missing:
            bad=[n for n in missing if n in wrong]
            if bad:raise Locked(diagnostic("CACHE_WRONG_SIZE_OR_TYPE",bad))
            raise Locked(diagnostic("CACHE_PARTIAL" if any(found.values()) else "CACHE_NO_MODEL_BYTES",missing))
        dest=root/"model";dest.mkdir(mode=0o700);stagefd=os.open(dest,flags)
        try:
            order=[n for n in FILES if n!="chat_template.jinja"]+["chat_template.jinja"]
            for n in order:
                match=False
                # If template not separately present, verify the small pinned
                # tokenizer config and derive it before touching either weight.
                if n.endswith(".safetensors") and not found["chat_template.jinja"]:
                    if not (dest/"chat_template.jinja").exists() and not _embedded_template(dest):
                        raise Locked(diagnostic("CACHE_PARTIAL",("chat_template.jinja",)))
                if n=="chat_template.jinja" and (dest/n).exists():continue
                for rank,fd,item,ids,form in sorted(found[n],key=lambda x:x[0])[:3]:
                    # Create private hardlink, then verify that very inode, rather
                    # than hashing a path and reopening a replaceable source path.
                    try:os.link(item,n,src_dir_fd=fd,dst_dir_fd=stagefd,follow_symlinks=False)
                    except FileNotFoundError:continue
                    except OSError:raise Locked("PRIVATE_HARDLINK_STAGING_UNAVAILABLE") from None
                    try:
                        st=os.stat(n,dir_fd=stagefd,follow_symlinks=False)
                        _require(_owned_regular(st) and (st.st_dev,st.st_ino)==ids,"PRELOADED_BLOB_CHANGED")
                        _require(_digest_file(dest/n,FILES[n])==ids,"PRELOADED_BLOB_CHANGED")
                    except Locked as e:
                        os.unlink(n,dir_fd=stagefd)
                        if str(e)=="LOCAL_ASSET_IDENTITY_MISMATCH":continue
                        raise
                    match=True;break
                if not match:
                    if n=="chat_template.jinja" and _embedded_template(dest):continue
                    raise Locked("CACHE_BAD_SHA_OR_CHANGED file="+slot[n]+" checked="+str(min(3,len(found[n]))))
        finally:os.close(stagefd)
    finally:
        for fd in reversed(list(opened.values())):
            if fd is not None:os.close(fd)
    return {"pins_sha256":PINS_SHA256,"verified_bytes":TOTAL,"files":len(FILES),"source":"preloaded_official_snapshot"}
def _chat_tokenizer(directory):
    from transformers import AutoTokenizer
    tok=AutoTokenizer.from_pretrained(str(directory),local_files_only=True,trust_remote_code=False,use_fast=True,token=False)
    # <|im_end|> stops a chat turn; <|endoftext|> pads.
    _require(tok.is_fast and tok.eos_token_id==248046 and tok.pad_token_id==248044,"WRONG_TOKENIZER")
    return tok

def _validate_and_stage(root):
    _network_lock();_require(not _socket_fds(),"SOCKET_INHERITED_BEFORE_WEIGHTS")
    proof=_bind_preloaded(Path("/content"),root)
    _chat_tokenizer(root/"model") # Before reserving the only model generation.
    return proof
def _bounded_candidate_text(decoded):
    # A generated reply is data, never instructions or code for this module.
    # Keep its CUDA receipt even if blank, over-limit, Markdown or invalid JSON.
    _require(isinstance(decoded,str),"INVALID_TOKENIZER_RESULT")
    raw=decoded.encode("utf-8");n=len(raw);digest=hashlib.sha256(raw).hexdigest()
    if n>32*1024:return "", "over-limit-withheld", digest, n
    return decoded, ("returned" if decoded.strip() else "empty"), digest, n
def _offline_generate(root,args,proof):
    # Caller sends prompt only after this very process sealed CUDA and verified math.
    import torch
    from transformers import GenerationConfig
    from transformers.models.qwen3_5.modeling_qwen3_5 import Qwen3_5ForConditionalGeneration
    directory=root/"model"; _require(directory.is_dir() and not directory.is_symlink(),"BAD_MODEL_TREE")
    _require(set(x.name for x in directory.iterdir())==set(FILES),"BAD_MODEL_TREE")
    for name,expected in FILES.items(): _digest_file(directory/name,expected)
    _require(set(json.loads((directory/"model.safetensors.index.json").read_text())["weight_map"].values())=={n for n in FILES if n.endswith(".safetensors")},"BAD_WEIGHT_INDEX")
    conf=json.loads((directory/"config.json").read_text());_require(conf.get("model_type")=="qwen3_5" and conf.get("architectures")==["Qwen3_5ForConditionalGeneration"] and "auto_map" not in conf,"WRONG_MODEL_ARCHITECTURE")
    tok=_chat_tokenizer(directory)
    text=tok.apply_chat_template([{"role":"system","content":args["system"]},{"role":"user","content":args["prompt"]}],tokenize=False,add_generation_prompt=True,enable_thinking=False)
    inp=tok(text,add_special_tokens=False,return_tensors="pt")
    n=int(inp["input_ids"].shape[-1]);_require(0<n<=MAX_INPUT,"PROMPT_TOKEN_LIMIT")
    torch.cuda.reset_peak_memory_stats(0)
    m=Qwen3_5ForConditionalGeneration.from_pretrained(str(directory),local_files_only=True,trust_remote_code=False,use_safetensors=True,token=False,dtype=torch.float16,device_map={"":"cuda:0"},attn_implementation="eager")
    m.eval();params=list(m.parameters()); bufs=list(m.buffers())
    _require(params and all(t.device.type=="cuda" and t.device.index==0 for t in params+bufs),"MODEL_OFFLOAD_REFUSED")
    _require(all(not t.is_floating_point() or t.dtype in (torch.float16,torch.float32) for t in params+bufs),"UNEXPECTED_MODEL_DTYPE")
    nparam=sum(t.numel() for t in params);_require(4_000_000_000<=nparam<=5_500_000_000,"MODEL_SIZE_MISMATCH")
    inp={k:v.to("cuda:0") for k,v in inp.items() if k in ("input_ids","attention_mask")}
    _require(all(v.device.type=="cuda" and v.device.index==0 for v in inp.values()),"INPUT_OFFLOAD_REFUSED")
    cfg=GenerationConfig(max_new_tokens=MAX_OUTPUT,do_sample=False,num_beams=1,use_cache=True,eos_token_id=tok.eos_token_id,pad_token_id=tok.pad_token_id)
    torch.cuda.synchronize(0); start=time.monotonic()
    calls=0
    # The guarded T4 cannot load cuDNN sublibraries during this convolution.
    with torch.inference_mode(), torch.backends.cudnn.flags(enabled=False):
        calls+=1
        seq=m.generate(**inp,generation_config=cfg)
    torch.cuda.synchronize(0);ms=round((time.monotonic()-start)*1000)
    _require(seq.device.type=="cuda" and seq.device.index==0 and seq.ndim==2 and seq.shape[0]==1,"OUTPUT_OFFLOAD_REFUSED")
    ids=seq[0,n:].tolist()
    _require(1<=len(ids)<=MAX_OUTPUT and ids[-1]==tok.eos_token_id,"INCOMPLETE_GENERATION")
    s,content_status,raw_sha,raw_size=_bounded_candidate_text(tok.decode(ids[:-1],skip_special_tokens=False,clean_up_tokenization_spaces=False))
    return {**proof,"content":s,"content_status":content_status,"raw_output_sha256":raw_sha,"raw_output_bytes":raw_size,"model":MODEL,"revision":REV,"pins_sha256":PINS_SHA256,"prompt_tokens":n,"output_tokens":len(ids),"elapsed_ms":ms,"generation_calls":calls,"device":str(seq.device),"cuda_device":seq.device.index,"dtype":str(m.dtype),"model_parameter_count":nparam,"all_parameters_cuda0":True,"all_buffers_cuda0":True,"input_output_cuda0":True,"peak_cuda_bytes":torch.cuda.max_memory_allocated(0),"finish_reason":"eos","inference_provider":"local_transformers","offline":True}
def _invoke(root,stage,payload,limit):
    src=Path(__file__).resolve(strict=True)
    _require(src.is_file() and not str(src).startswith("/content/drive/"),"LOCAL_PROVIDER_FILE_REQUIRED")
    stdin=json.dumps(payload,ensure_ascii=False,separators=(",",":")).encode()
    p=subprocess.Popen([sys.executable,"-I","-B",str(src),"__isolated",stage,str(os.getpid())],cwd=root,stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,env=_env(root),start_new_session=False,close_fds=True)
    deadline=time.monotonic()+limit;prefix=b"";ready=(stage!="generate")
    try:
        if not ready:
            # Keep actual prompt bytes in the controller. An init failure returns
            # ordinary JSON, never a ready byte; no prompt is written in that case.
            _require(select.select([p.stdout],[],[],limit)[0],"SUBPROCESS_DEADLINE")
            prefix=os.read(p.stdout.fileno(),1)
            if prefix==_CUDA_READY:ready=True;prefix=b""
        try: out,_=p.communicate(stdin if ready else None,timeout=max(0,deadline-time.monotonic()))
        except subprocess.TimeoutExpired: raise Locked("SUBPROCESS_DEADLINE") from None
        out=prefix+out
    finally:
        if p.poll() is None:
            try:p.kill()
            except ProcessLookupError:pass
            p.wait(timeout=5)
    _require(len(out)<=96*1024,"SUBPROCESS_OUTPUT_LIMIT")
    try: result=_strict_obj(out)
    except (ValueError,UnicodeError):raise Locked("RUNTIME_DID_NOT_RETURN_VALID_EVIDENCE") from None
    _require(p.returncode==0 and result.get("ok") is True,str(result.get("code","RUNTIME_FAILURE"))[:100])
    _require(ready,"CUDA_READY_GATE_NOT_RECEIVED")
    return result["result"]
class _Handle: pass
_lock=threading.Lock();_active=None;_used=False
def preflight():
    """Local dry check only; downloads nothing, calls no model and opens no port."""
    root=_ctxdir()
    try:return _invoke(root,"check",{},120)
    finally: shutil.rmtree(root,ignore_errors=True)
def prepare(*, confirmed_free_t4=False):
    """Preflight before opening any weights; verify and privately hardlink preloaded files. No network or installation."""
    global _used,_active
    _require(confirmed_free_t4 is True,"CONFIRM_FREE_T4_RUNTIME_IN_UI")
    with _lock:
        _require(not _used and _active is None,"ONE_SHOT_ALREADY_CONSUMED");_used=True
    root=_ctxdir()
    try:
        _invoke(root,"check",{},120)
        a=_invoke(root,"validate",{},VALIDATE_SECONDS)
        _require(a=={"pins_sha256":PINS_SHA256,"verified_bytes":TOTAL,"files":len(FILES),"source":"preloaded_official_snapshot"},"INCOMPLETE_PRELOAD")
        h=_Handle();h.root=root;h.claimed=False;h.identity=a
        with _lock:_active=h
        return h
    except BaseException:shutil.rmtree(root,ignore_errors=True);raise
def generate(h,system,prompt):
    """All model operations run locally in a separate no-network CUDA process."""
    with _lock:
        _require(h is _active and isinstance(h,_Handle) and not h.claimed,"UNKNOWN_OR_USED_HANDLE");h.claimed=True
    try:
        _require(all(isinstance(v,str) and 0<len(v.encode())<=MAX_CHARS for v in (system,prompt)),"PROMPT_SIZE_LIMIT")
        return _invoke(h.root,"generate",{"system":system,"prompt":prompt},INFERENCE_SECONDS)
    finally:close(h)
def close(h):
    global _active
    with _lock:
        if h is not _active or not isinstance(h,_Handle):return
        root=h.root;_active=None
    if root.parent==Path("/content") and root.name.startswith("orbitrun-lab-qwen-") and not root.is_symlink():shutil.rmtree(root,ignore_errors=True)
def _child():
    # No narrative, model text or signed URL printed on error. The controller
    # consumes one small bounded JSON frame, not library logs or notebook output.
    protocol=os.dup(1);os.set_inheritable(protocol,False)
    with open(os.devnull,"wb") as sink:os.dup2(sink.fileno(),1)
    try:
        expected_parent=int(sys.argv[3]);_require(expected_parent>1 and ctypes.CDLL(None).prctl(1,signal.SIGKILL,0,0,0)==0 and os.getppid()==expected_parent,"PARENT_DISAPPEARED")
        root=Path.cwd()
        _require(root.parent==Path("/content") and root.name.startswith("orbitrun-lab-qwen-") and root.stat().st_uid==os.getuid() and root.stat().st_mode&0o077==0,"BAD_EPHEMERAL_DIRECTORY")
        stage=sys.argv[2]
        if stage=="validate":out=_validate_and_stage(root) # no CUDA, full lock before hashes
        elif stage in ("check","generate"):
            _seal_cuda();out=_hardware()
            if stage=="generate":
                os.write(protocol,_CUDA_READY) # private pipe, not part of the JSON terminal
                raw=sys.stdin.buffer.read(60*1024+1);_require(len(raw)<=60*1024,"INPUT_BOUND");args=_strict_obj(raw)
                _require(set(args)=={"system","prompt"} and all(isinstance(v,str) and 0<len(v.encode())<=MAX_CHARS for v in args.values()),"PROMPT_SIZE_LIMIT")
                out=_offline_generate(root,args,out)
        else:raise Locked("UNSUPPORTED_STAGE")
        frame={"ok":True,"result":out};rc=0
    except Locked as e: frame={"ok":False,"code":str(e)[:100]};rc=2
    except Exception as e:frame={"ok":False,"code":"LOCAL_RUNTIME_ERROR_"+type(e).__name__[:50]};rc=2
    with os.fdopen(protocol,"wb") as out:out.write(json.dumps(frame,ensure_ascii=False,separators=(",",":")).encode())
    return rc
if __name__=="__main__" and len(sys.argv)==4 and sys.argv[1]=="__isolated":sys.exit(_child())
