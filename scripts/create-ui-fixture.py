#!/usr/bin/env python3
"""Create disposable Git repositories for native UI acceptance; never takes an existing repo."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
import sys

parser=argparse.ArgumentParser(description=__doc__)
parser.add_argument("--object-format",choices=("sha1","sha256"),default="sha1",help="object format for all owned fixture repositories")
parser.add_argument("--paged",action="store_true",help="add 225 commits and an old-topic branch beyond the first page")
parser.add_argument("--inspectors",action="store_true",help="add tag objects, submodules and an oversized binary")
parser.add_argument("--controlled-git",action="store_true",help="create a local gate wrapper for delay/failure acceptance")
parser.add_argument("--complex",action="store_true",help="add a closed nested merge graph for native folding acceptance")
parser.add_argument("--viewer",action="store_true",help="add byte/line-ending and metadata-only changes for viewer acceptance")
args=parser.parse_args()

root = Path(tempfile.mkdtemp(prefix="xggit-ui-"))
repo, worktree = root / "repo", root / "other-worktree"
repo.mkdir()
env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_")}
env.update(GIT_CONFIG_GLOBAL="/dev/null", GIT_CONFIG_NOSYSTEM="1", GIT_AUTHOR_NAME="UI Fixture", GIT_AUTHOR_EMAIL="ui@example.test", GIT_COMMITTER_NAME="UI Fixture", GIT_COMMITTER_EMAIL="ui@example.test")
def git(*args):
    return subprocess.check_output(["git", "-C", str(repo), "-c", "commit.gpgsign=false", *args], env=env, text=True).strip()
def write(path, text):
    p = repo / path
    p.parent.mkdir(parents=True, exist_ok=True)
    p.write_text(text)
def commit(message, day):
    env["GIT_AUTHOR_DATE"] = env["GIT_COMMITTER_DATE"] = f"2025-01-{day:02}T12:00:00Z"
    git("add", ".")
    git("commit", "-m", message)
    return git("rev-parse", "HEAD")
git("init", "-b", "main", "--object-format=" + args.object_format)
write("src/demo.go", 'package demo\n\nfunc Value() string {\n\treturn "root"\n}\n')
write("README.md", "# UI fixture\n\nRead-only native acceptance.\n")
base = commit("ROOT initial source", 1)
git("checkout", "-b", "feature")
write("feature.txt", "side branch\n")
side = commit("SIDE add feature", 2)
git("checkout", "main")
write("src/demo.go", 'package demo\n\nfunc Value() string {\n\treturn "main"\n}\n')
main = commit("MAIN update source", 3)
env["GIT_AUTHOR_DATE"] = env["GIT_COMMITTER_DATE"] = "2025-01-04T12:00:00Z"
git("merge", "--no-ff", "feature", "-m", "MERGE feature into main")
merge = git("rev-parse", "HEAD")
git("tag", "v0.9-merge")
long_path = "src/very-long-directory-for-native-layout/nested-module-with-a-long-name/历史文件与长路径/source_version_with_long_filename.go"
(repo / long_path).parent.mkdir(parents=True)
git("mv", "src/demo.go", long_path)
write(long_path, 'package demo\n\nfunc Value() string {\n\treturn "tip"\n}\n')
tip = commit("TIP rename source and update value — long subject for truncation and ref labels", 5)
git("tag", "-a", "v1.0-ui", "-m", "Annotated UI acceptance tag")
git("update-ref", "refs/remotes/origin/main", tip)
git("update-ref", "refs/remotes/origin/release/native-ui-long-reference-name", tip)
old_tip = tip
if args.paged:
    git("update-ref", "refs/heads/old-topic", old_tip)
    tree = git("rev-parse", "HEAD^{tree}")
    for i in range(225):
        env["GIT_AUTHOR_DATE"] = env["GIT_COMMITTER_DATE"] = f"{1738400000+i} +0000"
        message = f"PAGED {i:03} newer commit"
        if i == 224:
            message += "\n\n完整提交信息验收：正文第一段。\n\nSecond paragraph with details.\n\nReviewed-by: UI Fixture"
        tip = git("commit-tree", tree, "-p", tip, "-m", message)
    git("update-ref", "refs/heads/main", tip)
complex_graph = {}
if args.complex:
    tree = git("rev-parse", "HEAD^{tree}")
    def graph_commit(label, parents):
        options = []
        for parent in parents:
            options += ["-p", parent]
        return git("commit-tree", tree, *options, "-m", label)
    side_base = graph_commit("GRAPH side base", [tip])
    side_main = graph_commit("GRAPH side main", [side_base])
    side_tip = graph_commit("GRAPH inner side", [side_base])
    inner = graph_commit("GRAPH inner merge", [side_main, side_tip])
    mainline = graph_commit("GRAPH main line", [tip])
    outer = graph_commit("GRAPH outer merge", [mainline, inner])
    git("update-ref", "refs/heads/main", outer)
    git("update-ref", "refs/heads/graph-inner", inner)
    complex_graph = dict(base=tip, side_base=side_base, side_main=side_main, side_tip=side_tip, inner=inner, mainline=mainline, outer=outer)
    tip = outer
inspection = {}
if args.inspectors:
    child = root / "module-source"
    child.mkdir()
    def childgit(*values):
        return subprocess.check_output(["git", "-C", str(child), "-c", "commit.gpgsign=false", *values], env=env, text=True).strip()
    childgit("init", "-b", "main", "--object-format=" + args.object_format)
    (child / "module.txt").write_text("one\n")
    childgit("add", "."); childgit("commit", "-m", "MODULE one")
    module_one = childgit("rev-parse", "HEAD")
    (child / "module.txt").write_text("two\n")
    childgit("add", "."); childgit("commit", "-m", "MODULE two")
    module_two = childgit("rev-parse", "HEAD")
    git("-c", "protocol.file.allow=always", "submodule", "add", str(child), "modules/demo")
    (repo / "large.bin").write_bytes(b"\0" * (13 << 20))
    with (repo / ".gitmodules").open("a") as f:
        f.write('\n[submodule "uninitialized"]\n\tpath = modules/uninitialized\n\turl = ' + str(child) + '\n')
    git("add", ".")
    git("update-index", "--add", "--cacheinfo", "160000," + module_two + ",modules/uninitialized")
    git("commit", "-m", "INSPECTORS add modules and large binary")
    tip = git("rev-parse", "HEAD")
    git("-C", str(repo / "modules/demo"), "checkout", module_one)
    (repo / "modules/demo/module.txt").write_text("local dirty\n")
    blob = git("rev-parse", "HEAD:README.md")
    tree = git("rev-parse", "HEAD^{tree}")
    git("tag", "blob-object", blob)
    git("tag", "-a", "tree-object", "-m", "Annotated tree target", tree)
    inspection = dict(module_one=module_one,module_two=module_two,blob=blob,tree=tree)
viewer = {}
if args.viewer:
    (repo / ".gitattributes").write_text("* -text\nforced.txt diff\n")
    samples = {
        "crlf.txt": (b"one\r\nold\r\ntail\r\n", b"one\r\nnew\r\ntail\r\n"),
        "no-eof.txt": (b"one\nold", b"one\nnew"),
        "add-eof.txt": (b"same", b"same\n"),
        "remove-eof.txt": (b"same\n", b"same"),
        "invalid-old.txt": (b"bad\xff\n", b"valid\n"),
        "binary.bin": (b"old\0\n", b"new\0\n"),
        "forced.txt": (b"old\0\n", b"new\0\n"),
        "mode.sh": (b"echo same\n", b"echo same\n"),
        "long.txt": (b"x" * 65536 + b"old\n", b"x" * 65536 + b"new\n"),
        "sparse.txt": (b"unchanged\r\n" * 40 + b"old\r\n" + b"unchanged\r\n" * 80 + b"last", b"unchanged\r\n" * 40 + b"new\r\n" + b"unchanged\r\n" * 80 + b"last"),
    }
    for name, (old, _) in samples.items():
        (repo / name).write_bytes(old)
    (repo / "before.txt").write_bytes(b"keep rename identity\n" * 40)
    viewer["base"] = commit("VIEWER base", 8)
    for name, (_, new) in samples.items():
        (repo / name).write_bytes(new)
    git("mv", "before.txt", "renamed.txt")
    git("add", ".")
    # commit() stages again, so persist the executable bit in the worktree too.
    (repo / "mode.sh").chmod(0o755)
    viewer["tip"] = commit("VIEWER byte and line matrix", 9)
    viewer["paths"] = list(samples) + ["renamed.txt"]
    tip = viewer["tip"]
git("worktree", "add", str(worktree), "feature")
write("README.md", "# UI fixture\n\nStaged documentation.\n")
git("add", "README.md")
write("README.md", "# UI fixture\n\nWorking documentation.\n")
write("untracked.txt", "untracked fixture\n")
manifest = dict(root=str(root), repo=str(repo), worktree=str(worktree), state=str(root / "state"), object_format=args.object_format, path=long_path, commits=dict(root=base, side=side, main=main, merge=merge, tip=tip, old_tip=old_tip))
git_bin = ""
if args.controlled_git:
    wrapper_dir = root / "bin"
    wrapper_dir.mkdir()
    wrapper = wrapper_dir / "git"
    wrapper.write_text("#!" + sys.executable + "\n" + "import os,sys,time,pathlib\nroot=pathlib.Path(__file__).parent.parent\ngate=root/'gate'\nargs=sys.argv[1:]\ncommand=next((x for x in args if x in {'rev-parse','log','diff','cat-file','diff-tree','blame','grep'}),'')\nif gate.exists() and command:\n mode=gate.read_text().strip()\n if mode=='fail-'+command:\n  sys.stderr.write('Controlled fixture: temporary '+command+' read failure\\n');sys.exit(128)\n if mode=='delay':\n  with (root/'delayed-reads.log').open('a') as f:f.write(str(os.getpid())+' '+command+'\\n')\n  while gate.exists() and gate.read_text().strip()=='delay':time.sleep(.05)\nos.execv('/usr/bin/git',['git',*args])\n")
    wrapper.chmod(0o755)
    git_bin = str(wrapper_dir)
manifest["git_bin"] = git_bin
manifest["inspection"] = inspection
manifest["complex_graph"] = complex_graph
manifest["viewer"] = viewer
manifest["baseline"] = {name: hashlib.sha256((repo / ".git" / name).read_bytes()).hexdigest() for name in ("HEAD", "index", "config")}
(root / "manifest.json").write_text(json.dumps(manifest, ensure_ascii=False, indent=2))
print(json.dumps(manifest, ensure_ascii=False))
