"""Bundle the xggit license and third-party notices with the macOS app."""
import json
from pathlib import Path
import shutil
import subprocess


ROOT = Path(__file__).resolve().parent.parent
GO = ROOT / "scripts/go.sh"
CONTENTS = ROOT / "build/xggit.app/Contents"
MERMAID = ROOT / "internal/previewrender/assets"


def go(*args):
    return subprocess.check_output([GO, *args], cwd=ROOT, text=True)


def module_notices(label, directory):
    # Preserve the terms verbatim, including any separate patent grant.
    names = ("LICENSE", "LICENCE", "COPYING", "NOTICE", "PATENTS")
    files = [path for path in sorted(directory.iterdir())
             if path.is_file() and path.name.upper().startswith(names)]
    if not files:
        raise ValueError(f"No module notices found for {label} in {directory}")
    return "\n".join(f"--- {label} / {path.name} ---\n{path.read_text(encoding='utf-8')}"
                     for path in files)


def main():
    modules = {}
    versions = set()
    for name in ("xggit", "xggitctl"):
        info = json.loads(go("version", "-m", "-json", CONTENTS / "MacOS" / name))
        versions.add(info["GoVersion"])
        for dep in info.get("Deps", []):
            modules[dep["Path"]] = dep.get("Replace", dep)

    goroot = Path(go("env", "GOROOT").strip())
    sections = [module_notices("Go " + ", ".join(sorted(versions)), goroot)]
    for name, dep in sorted(modules.items()):
        # go list resolves module paths (including replacements) in the same
        # environment as the build. Use its directory rather than guessing cache paths.
        directory = Path(go("list", "-m", "-f", "{{.Dir}}", name).rstrip("\n"))
        if not directory.is_absolute():
            raise ValueError(f"Cannot locate source for {name}")
        label = f"{dep['Path']} {dep['Version']}" if dep.get("Version") else f"{name} (local replacement)"
        sections.append(module_notices(label, directory))

    resources = CONTENTS / "Resources"
    notices = resources / "ThirdParty"
    notices.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(ROOT / "LICENSE", resources / "LICENSE.txt")
    (notices / "Go-LICENSES.txt").write_text("\n\n".join(sections), encoding="utf-8")
    shutil.copyfile(MERMAID / "MERMAID-LICENSE", notices / "Mermaid-LICENSE.txt")
    bundle = (MERMAID / "mermaid.min.js").read_text(encoding="utf-8")
    start = bundle.index("/*! Bundled license information:")
    end = bundle.index("*/", start) + 2
    (notices / "Mermaid-bundled-notices.txt").write_text(bundle[start:end] + "\n", encoding="utf-8")


if __name__ == "__main__":
    main()
