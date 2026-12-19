#!/usr/bin/env python3
# SPDX-License-Identifier: AGPL-3.0-only
"""Exercise the product executable in fresh processes against isolated synthetic endpoints."""
import datetime
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


def main():
    if len(sys.argv) != 2:
        raise SystemExit("usage: relay-fixture-smoke.py /absolute/path/to/onwatch")
    binary = Path(sys.argv[1]).resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix="orbitrun-relay-smoke-") as temp:
        top = Path(temp).resolve()
        home = top / "home"
        fixture_dir = top / "fixture"
        normal_dir = top / "normal"
        for folder in (home, fixture_dir, normal_dir):
            folder.mkdir(mode=0o700)
        env = {"HOME": str(home), "USERPROFILE": str(home), "PATH": os.defpath, "LANG": "C.UTF-8"}
        if os.name == "nt":
            env["SystemRoot"] = os.environ["SystemRoot"]

        def raw(action, *args, fixture=True, ok=True, path=None):
            opts = [str(binary), "handoff", "relay", action, *map(str, args)]
            if action != "example":
                opts.extend(("--state-dir", str(path or fixture_dir)))
            if fixture:
                opts.append("--fixture")
            p = subprocess.run(opts, capture_output=True, text=True, encoding="utf-8", timeout=30,
                               env=env, cwd=home, check=False)
            assert (p.returncode == 0) == ok, (action, p.returncode, p.stdout, p.stderr)
            return p.stdout

        def call(action, *args, **kwargs):
            result = raw(action, *args, **kwargs)
            return json.loads(result) if result else {}

        spec = top / "spec.json"
        example = call("example")
        spec.write_text(json.dumps(example), encoding="utf-8")
        assert not list(fixture_dir.iterdir()), "example must not write state"

        provider_spec = top / "provider-spec.json"
        provider_spec.write_text(json.dumps({**example, "mode": "provider"}), encoding="utf-8")

        def draft(**opts):
            return call("draft", "--file", spec if opts.get("fixture", True) else provider_spec, **opts)

        def approve(view, which, digest=None, **opts):
            key = which + "Approval"
            return call("approve", "--id", view["id"], "--role", which, "--digest", digest or view[key], **opts)

        def allow(view, **opts):
            return call("allow-auto-api", "--id", view["id"], "--digest", view["apiPermission"], **opts)

        v = draft()
        id_ = v["id"]
        assert len(v["sourceApproval"]) == len(v["destinationApproval"]) == len(v["apiPermission"]) == 64
        assert not v.get("sourceApproved") and not v.get("destinationApproved") and not v.get("apiAllowed")
        assert call("status", "--id", id_)["id"] == id_
        imagined = top / "hypothetical.json"
        now = datetime.datetime.now(datetime.timezone.utc)
        delta = datetime.timedelta
        thresholds = [
            {"window": c["window"], "previousBps": c["belowBps"] + 1, "currentBps": c["belowBps"],
             "previousAt": (now - delta(seconds=3)).isoformat(), "currentAt": (now - delta(seconds=2)).isoformat(),
             "previousReset": (now + delta(minutes=10)).isoformat(), "currentReset": (now + delta(minutes=10)).isoformat()}
            for c in example["rules"]["conditions"] if c["kind"] == "quota-crossing"
        ]
        imagined.write_text(json.dumps({
            "source": example["source"], "observedAt": (now - delta(seconds=1)).isoformat(), "state": "running",
            "milestones": [c["name"] for c in example["rules"]["conditions"] if c["kind"] == "milestone"],
            "quota": thresholds,
        }), encoding="utf-8")
        hypothetical = call("dry-run", "--id", id_, "--event", imagined)
        assert hypothetical["hypothetical"] is True and hypothetical["matched"] is True, hypothetical
        actual = call("preview", "--id", id_)
        assert not actual["hypothetical"] and not actual["matched"], actual
        assert not (fixture_dir / "fixture-provider.sqlite3").exists(), "preview/dry-run opened provider state"
        approve(v, "source", "0" * 64, ok=False)
        approve(v, "source")
        target_ok = approve(v, "destination")
        assert target_ok["sourceApproved"] and target_ok["destinationApproved"]
        assert not target_ok.get("apiAllowed")
        call("run", "--id", id_, ok=False)
        assert allow(v)["apiAllowed"]
        view = call("run", "--id", id_)
        # Run may advance one stage per command. Each invocation is a fresh process.
        for _ in range(5):
            if view["phase"] == "completed":
                break
            view = call("run", "--id", id_)
        assert view["phase"] == "completed" and view.get("checkpointDigest") and view.get("resultDigest"), view
        assert call("status", "--id", id_)["resultDigest"] == view["resultDigest"]
        assert call("run", "--id", id_)["resultDigest"] == view["resultDigest"], "terminal task was not read back"
        for format_ in ("text", "markdown", "json"):
            data = raw("render", "--id", id_, "--format", format_)
            assert "synthetic frontend" in data.lower(), format_
            if format_ == "json":
                assert isinstance(json.loads(data), dict) and not data.endswith("\n"), "canonical stdout altered"
        assert isinstance(call("preview", "--id", id_), dict)

        revise = draft()
        approve(revise, "source")
        approve(revise, "destination")
        allow(revise)
        rules = top / "rules.json"
        rules.write_text(json.dumps({"match": "all", "conditions": [{"kind": "source-stopped"}]}), encoding="utf-8")
        edited = call("edit-rules", "--id", revise["id"], "--file", rules)
        assert edited["sourceApproval"] != revise["sourceApproval"]
        assert edited["destinationApproval"] != revise["destinationApproval"]
        assert edited["apiPermission"] != revise["apiPermission"]
        assert not edited["sourceApproved"] and not edited["destinationApproved"] and not edited["apiAllowed"]
        approve(revise, "source", ok=False)
        allow(revise, ok=False)
        call("cancel", "--id", revise["id"])

        abort = draft()
        approve(abort, "source")
        approve(abort, "destination")
        allow(abort)
        cancelled = call("cancel", "--id", abort["id"])
        assert cancelled["phase"] in ("cancelled", "canceled")
        replay_cancelled = call("run", "--id", abort["id"])
        assert replay_cancelled["phase"] == cancelled["phase"] and not replay_cancelled.get("runId"), replay_cancelled

        watch_spec = top / "watch-spec.json"
        watch_spec.write_text(json.dumps({**example, "rules": {"match": "all", "conditions": [
            {"kind": "milestone", "name": "not-observed-while-testing-cancel"}
        ]}}), encoding="utf-8")
        active = call("draft", "--file", watch_spec)
        approve(active, "source")
        approve(active, "destination")
        allow(active)
        lasting = call("watch", "--id", active["id"], "--timeout", "3s", ok=False)
        assert lasting["phase"] == "running" and lasting["sourceReceipt"]["accepted"]
        ended = call("cancel", "--id", active["id"])
        assert ended["phase"] in ("cancelled", "canceled") and not ended["apiAllowed"]
        assert ended["sourceReceipt"]["stopAcknowledged"] and not ended.get("destinationReceipt")

        opts = {"fixture": False, "path": normal_dir}
        standard = draft(**opts)
        approve(standard, "source", **opts)
        approve(standard, "destination", **opts)
        denied = allow(standard, ok=False, **opts)
        assert not denied["apiAllowed"] and denied["reason"] == "no_supported_provider_contract"
        blocked = call("run", "--id", standard["id"], ok=False, **opts)
        assert blocked["id"] == standard["id"] and blocked["phase"] != "completed"
        assert not (normal_dir / "fixture-provider.sqlite3").exists()
        assert not (fixture_dir / "relay.sqlite3").exists()
        assert sorted(p.name for p in fixture_dir.glob("*.sqlite3")) == ["fixture-provider.sqlite3", "fixture-relay.sqlite3"]
        if os.name != "nt":
            assert all(p.stat().st_mode & 0o077 == 0 for p in (*fixture_dir.glob("*.sqlite3"), *normal_dir.glob("*.sqlite3")))
        assert not list(home.iterdir()), "CLI touched the fixture HOME"
        print("PASS: actual CLI fresh processes, role decisions + separate API grant, stale approval rejected, persisted synthetic 2-stage completion, typed rule edit voids stale grants, dry-run cannot dispatch, three report formats, pending and active cancel, no production route, modes isolated.")


if __name__ == "__main__":
    main()
