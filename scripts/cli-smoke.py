#!/usr/bin/env python3
"""Verify the packaged xggitctl against a running acceptance instance."""
import argparse
import json
from pathlib import Path
import subprocess
import uuid


def call(binary, args, expected=0):
    result = subprocess.run([str(binary), *args, "--json"], capture_output=True, text=True, timeout=25)
    if result.returncode != expected:
        raise SystemExit(f"xggitctl exited {result.returncode}; expected {expected}: {result.stderr}")
    return json.loads(result.stdout if expected == 0 else result.stderr)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", type=Path, required=True)
    parser.add_argument("--state-dir", type=Path, required=True)
    parser.add_argument("--instance", required=True)
    args = parser.parse_args()

    explicit = ["--state-dir", str(args.state_dir), "--instance", args.instance]
    brief = call(args.binary, [*explicit, "status", "--brief"])
    if (brief.get("instanceId") != args.instance or brief.get("protocol") != 3
            or not brief.get("runId") or not brief.get("build") or "repositories" in brief):
        raise SystemExit("Unexpected protocol 3 brief status")
    full = call(args.binary, [*explicit, "status"])
    if (any(full.get(k) != brief[k] for k in ("instanceId", "runId", "build", "protocol"))
            or not isinstance(full.get("repositories"), list)):
        raise SystemExit("Full status did not match the same running instance")
    wrong = call(args.binary, ["--state-dir", str(args.state_dir), "--instance", str(uuid.uuid4()), "status"], 3)
    if wrong["error"]["code"] != "instance_mismatch":
        raise SystemExit("Instance mismatch was not enforced")
    retired = call(args.binary, ["--context", "retired", "status"], 2)
    if retired["error"]["code"] != "context_removed":
        raise SystemExit("Legacy client contexts must be rejected")
    print(json.dumps({"build": brief["build"], "protocol": brief["protocol"],
                      "repositories": len(full["repositories"]), "sameRun": True}))


if __name__ == "__main__":
    main()
