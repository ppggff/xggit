#!/usr/bin/env python3
"""Run every internal/app test in independent processes, using one test binary.

--compare runs the same binary without a filter first, checking subtests, results
and skip reasons as well. --all runs the other Go packages too. --cover includes
direct package tests and the recording and command-audit subprocesses.
"""
import argparse
import collections
import concurrent.futures
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
APP = ROOT / "internal/app"
GO = ROOT / "scripts/go.sh"
REPLAYS = {"TestRecorded" + case for case in (
    "History", "Reading", "Files", "Workspace", "Discussion", "OldWorkspace"
)}
SCOPE = ["./internal/" + name for name in (
    "feature/...", "cmdkernel", "cmdexec", "gitread", "selfupdate", "operation", "collaboration"
)]


def check(condition, message):
    if not condition:
        raise RuntimeError(message)


def read_results(log, top):
    runs = collections.Counter()
    results = {}
    messages = collections.defaultdict(list)
    with log.open() as output:
        for line in output:
            event = json.loads(line)
            name, action = event.get("Test"), event["Action"]
            if not name:
                continue
            if action == "run":
                runs[name] += 1
            elif action == "output":
                msg = event["Output"].strip()
                if msg and not msg.startswith(("=== ", "--- ")):
                    messages[name].append(msg)
            elif action in ("pass", "fail", "skip"):
                check(name not in results, f"duplicate result for {name}")
                if action == "fail":
                    print(name, *messages[name][-20:], sep="\n")
                results[name] = (action, tuple(messages[name]) if action == "skip" else ())
    check(runs == collections.Counter(results.keys()), "duplicate or unfinished test")
    actual = {name for name in results if "/" not in name}
    check(actual == set(top), f"top-level tests differ by {sorted(actual ^ set(top))[:10]}")
    return results


def add_profile(blocks, path):
    nonempty = False
    with path.open() as f:
        check(f.readline().strip() == "mode: set", f"expected set coverage in {path}")
        for line in f:
            key, count = line.rstrip().rsplit(" ", 1)
            check(count in ("0", "1"), f"invalid set count in {path}")
            blocks[key] = max(blocks.get(key, 0), int(count))
            nonempty = True
    check(nonempty, f"empty coverage in {path}")


def compare(old, new):
    before, after = old[0], new[0]
    changed = sorted(k for k in before.keys() | after.keys() if before.get(k) != after.get(k))
    check(not changed, f"test results or skip reasons differ for {len(changed)} tests {changed[:10]}")
    a, b = old[1], new[1]
    check(a.keys() == b.keys(), "coverage scopes differ")
    lost = sorted(k for k in a if a[k] > b[k])
    check(not lost, f"shards missed {len(lost)} covered blocks {lost[:10]}")
    print("Serial comparison passed", flush=True)


def default_jobs(cores, load):
    # A shard keeps about one core busy, mostly through the Git processes it
    # starts. Stay at three when other work already fills the machine.
    return 3 if load >= cores else min(6, max(3, cores * 3 // 5))


def test_environment():
    # Do not inherit recording, native QA, real SSH or benchmark opt-ins.
    env = {k: v for k, v in os.environ.items() if not k.startswith("XGGIT_") or k == "XGGIT_GO"}
    env.pop("GOCOVERDIR", None)
    # A nonempty test default also supersedes filters saved with go env -w.
    # Keep GOCACHE and all other toolchain settings unchanged.
    env.update(GOMAXPROCS="2", CGO_ENABLED="0", GOFLAGS="-count=1")
    return env


def run(args, tmp):
    env = test_environment()
    env["XGGIT_STATE_DIR"] = str(tmp / "setup")
    (tmp / "setup").mkdir()
    tool = json.loads(subprocess.check_output([GO, "env", "-json", "GOROOT", "GOCACHE"], cwd=ROOT, env=env))
    go = Path(tool["GOROOT"]) / "bin/go"
    binary = tmp / "app.test"
    start = time.monotonic()
    build = [GO, "test", "-c", "-o", binary]
    if args.cover:
        scope = "./internal/..." if args.all else ",".join(["./internal/app", *SCOPE])
        build += ["-covermode=set", "-coverpkg=" + scope]
    subprocess.run([*build, "./internal/app"], cwd=ROOT, env=env, check=True)
    listing = env.copy()
    if args.cover:
        listing["GOCOVERDIR"] = str(tmp / "setup")
    names = subprocess.check_output([binary, "-test.list=^(Test|Example|Fuzz)"], cwd=APP,
                                    env=listing, text=True).splitlines()
    check(names and len(names) == len(set(names)) and
          all(re.fullmatch(r"(Test|Example|Fuzz)\w*", n) for n in names), "invalid test list")
    check(REPLAYS.issubset(names), "missing a recorded behavior test")
    check(1 <= args.jobs <= len(names), "invalid number of shards")
    print(f"Built and listed {len(names)} tests in {time.monotonic()-start:.1f}s, "
          f"{args.jobs} app processes, GOCACHE={tool['GOCACHE']}", flush=True)

    def worker(task):
        label, group, filtered = task
        folder = tmp / label
        folder.mkdir()
        cmd = [go, "tool", "test2json", "-t", "-p", "xggit/internal/app", binary,
               "-test.v=test2json", "-test.count=1", "-test.parallel=2", "-test.timeout=45m"]
        if filtered:
            cmd.append("-test.run=^(" + "|".join(group) + ")$")
        profile = folder / "app.cover"
        if args.cover:
            (folder / "cov").mkdir()
            cmd.extend(["-test.gocoverdir=" + str(folder / "cov"), "-test.coverprofile=" + str(profile)])
        log = folder / "events.jsonl"
        start = time.monotonic()
        with log.open("w") as output:
            status = subprocess.run(cmd, cwd=APP, env=dict(env, XGGIT_STATE_DIR=str(folder)),
                                    stdout=output).returncode
        if status:
            # Show package-level failures even if no test started.
            with log.open() as output:
                tail = collections.deque((v.get("Output", "") for v in map(json.loads, output)
                                          if "Test" not in v), maxlen=20)
            print("".join(tail)[-2000:], flush=True)
        results = read_results(log, group)
        check(status == 0 and all(v[0] != "fail" for v in results.values()), f"{label} failed ({status})")
        if args.cover:
            expected = 1 + len(REPLAYS.intersection(group))
            counters = len(list((folder / "cov").glob("covcounters.*")))
            check(counters >= expected, f"{label} missing child coverage, found {counters} of {expected} counters")
        print(f"{label} {len(group)} top-level, {time.monotonic()-start:.1f}s", flush=True)
        return results, profile

    def direct():
        packages = [*SCOPE, "./internal/commandaudit"]
        if args.all:
            packages = subprocess.check_output([GO, "list", "./..."], cwd=ROOT, env=env, text=True).splitlines()
            check(packages.count("xggit/internal/app") == 1, "unexpected Go package list")
            packages.remove("xggit/internal/app")
        cmd = [GO, "test", "-count=1", "-timeout=30m", "-p", "2"]
        cover = tmp / "direct.cover"
        if args.cover:
            cmd += ["-covermode=set", "-coverprofile=" + str(cover)]
        subprocess.run([*cmd, *packages], cwd=ROOT, env=env, check=True)
        if args.cover:
            add_profile(shared, cover)
        print(f"Direct tests completed in {time.monotonic()-start:.1f}s including build", flush=True)

    def measure(tag, jobs):
        start = time.monotonic()
        tasks = [(f"{tag}-{i+1}", names[i::jobs], jobs > 1) for i in range(jobs)]
        cases, blocks = {}, shared.copy()
        with concurrent.futures.ThreadPoolExecutor(max_workers=jobs) as pool:
            for results, profile in pool.map(worker, tasks):
                check(not cases.keys() & results.keys(), "test ran in multiple shards")
                cases.update(results)
                if args.cover:
                    add_profile(blocks, profile)
        status = collections.Counter(v[0] for v in cases.values())
        summary = f"{tag} {time.monotonic()-start:.1f}s, including subtests {dict(status)}"
        if args.cover:
            statements = {k: int(k.rsplit(" ", 1)[1]) for k in blocks}
            hits = sum(statements[k] for k in blocks if blocks[k])
            summary += (f", {sum(blocks.values())}/{len(blocks)} blocks, "
                        f"{hits}/{sum(statements.values())} statements ({100*hits/sum(statements.values()):.3f}%)")
        print(summary, flush=True)
        return cases, blocks

    shared = {}
    # Independent packages can run alongside a normal app run. Keep the
    # serial comparison free of competing tests. Coverage uses their union.
    with concurrent.futures.ThreadPoolExecutor(max_workers=1) as pool:
        pending = None
        if args.cover or (args.all and args.compare):
            direct()
        elif args.all:
            pending = pool.submit(direct)
        control = measure("serial", 1) if args.compare else None
        result = measure("split", args.jobs)
        if pending:
            pending.result()
    if control:
        compare(control, result)
    print(f"Total including build {time.monotonic()-start:.1f}s", flush=True)
    if args.coverprofile:
        with args.coverprofile.open("x") as f:
            f.write("mode: set\n")
            for key, count in sorted(result[1].items()):
                f.write(f"{key} {count}\n")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("-j", "--jobs", type=int,
                        help="parallel app processes (default 3 to 6, by cores and current load)")
    parser.add_argument("--all", action="store_true", help="also test all other Go packages once")
    parser.add_argument("--compare", action="store_true", help="run the serial control and check for losses")
    parser.add_argument("--cover", action="store_true", help="measure the comparison packages or --all in set mode")
    parser.add_argument("--coverprofile", type=Path, help="write a new combined profile, implies --cover")
    args = parser.parse_args()
    if args.coverprofile:
        check(not args.coverprofile.exists(), "choose a new coverage output path")
        args.cover = True
    if args.jobs is None:
        args.jobs = default_jobs(os.cpu_count() or 1, os.getloadavg()[0])
    check(args.jobs > 0, "jobs must be positive")
    with tempfile.TemporaryDirectory(prefix="xggit-tests-") as folder:
        run(args, Path(folder).resolve())


if __name__ == "__main__":
    try:
        main()
    except (RuntimeError, subprocess.CalledProcessError) as error:
        raise SystemExit(str(error)) from None
