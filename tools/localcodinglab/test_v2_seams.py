"""Offline v2 delta only. No GPU/model, no Go, downloads or users' caches."""
import hashlib, os, sys, tempfile
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parents[2]/"internal/localcodinglab/runtime"))
import verifier_payload as v, provider as p
def main():
    with tempfile.TemporaryDirectory(dir="/tmp",prefix="orbitrun-colab-job-") as tmp:
        work=Path(tmp); case=v.prepare_case(work)
        assert case.base_commit==v.BASE_COMMIT and case.red_exit==1 and "test_overlap: FAIL" in case.red_output
        bad=b'{"order":"none","code":[{"op":"return","expr":"0"}]}'
        result=v.evaluate_case(case,bad)
        assert result["status"]=="rejected" and result["total"]==v.TOTAL==24 and result["passed"]<24, result["reason"]
        assert result["green_exit"]==1 and result["green_ran"] is True and result["changed_files"]==["elapsed.py"]
        assert result["diff"].startswith("diff --git a/elapsed.py b/elapsed.py\n") and result["raw_sha256"]==hashlib.sha256(bad).hexdigest()
        print("PASS synthetic non-model wrong candidate: baseline red; real Git only elapsed.py; %d/24; not promoted."%result["passed"])
    pins,ids,total=p.FILES,p.BLOB_IDS,p.TOTAL
    try:
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp); content=root/"content"; repo=content/"orbitrun-qwen-hf"/p._REPO
            snap=repo/"snapshots"/p.REV; snap.mkdir(parents=True); blob=repo/"blobs";blob.mkdir()
            bs={k:bytes([65+i])*(i+3) for i,k in enumerate(pins)}
            p.FILES={k:(len(b),hashlib.sha256(b).hexdigest()) for k,b in bs.items()}
            p.BLOB_IDS={k:h for k,(_,h) in p.FILES.items()};p.TOTAL=sum(len(b) for b in bs.values())
            for i,(k,b) in enumerate(bs.items()):
                if i%2:
                    h=p.BLOB_IDS[k];(blob/h).write_bytes(b);(snap/k).symlink_to("../../blobs/"+h)
                else:(snap/k).write_bytes(b)
            staging=root/"valid";staging.mkdir()
            receipt=p._bind_preloaded(content,staging)
            assert receipt["verified_bytes"]==p.TOTAL and receipt["files"]==7
            for k,b in bs.items():
                f=staging/"model"/k;assert f.read_bytes()==b and os.path.samefile(f,snap/k)
            print("PASS tiny synthetic cache: mixed ordinary and HF symlink blobs accepted by identity, no copied shards.")
            (snap/"config.json").write_bytes(b"!"*len(bs["config.json"]));staging=root/"invalid";staging.mkdir()
            try:p._bind_preloaded(content,staging)
            except p.Locked as exc: assert str(exc).startswith("CACHE_BAD_SHA_OR_CHANGED"),str(exc)
            else:raise AssertionError("bad digest accepted")
            empty=root/"empty";empty.mkdir();staging=root/"none";staging.mkdir()
            try:p._bind_preloaded(empty,staging)
            except p.Locked as exc: assert str(exc).startswith("CACHE_NO_MODEL_BYTES"),str(exc)
            else:raise AssertionError("empty cache accepted")
            print("PASS same-size changed bytes rejected; empty cache separately identified; 0 model calls.")
    finally:p.FILES,p.BLOB_IDS,p.TOTAL=pins,ids,total
if __name__=="__main__":main()
