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
    parser.add_argument("--context", action="append", default=[])
    args = parser.parse_args()

    explicit = ["--state-dir", str(args.state_dir), "--instance", args.instance]
    identity = call(args.binary, [*explicit, "status"])
    if identity["instanceId"] != args.instance or identity["authenticated"] or "repositories" in identity:
        raise SystemExit("Unexpected unauthenticated status scope")
    wrong = call(args.binary, ["--state-dir", str(args.state_dir), "--instance", str(uuid.uuid4()), "status"], 3)
    if wrong["error"]["code"] != "instance_mismatch":
        raise SystemExit("Instance mismatch was not enforced")

    authors = []
    for context in args.context:
        status = call(args.binary, ["--context", context, "status"])
        if not status["authenticated"] or status["instanceId"] != args.instance or status["runId"] != identity["runId"]:
            raise SystemExit(f"Unexpected connection for {context}")
        if not status["author"]:
            raise SystemExit(f"No author registered for {context}")
        authors.append(status["author"])
    if len({a["id"] for a in authors}) != len(authors) or len({a["number"] for a in authors}) != len(authors):
        raise SystemExit("Contexts did not produce distinct authors")
    print(json.dumps({"instanceId": identity["instanceId"], "runId": identity["runId"],
                      "build": identity["build"], "protocol": identity["protocol"], "authors": authors}))


if __name__ == "__main__":
    main()
