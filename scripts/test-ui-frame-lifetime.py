#!/usr/bin/env python3
"""Run the file tree accessibility-frame regression against the pinned SDK."""
from pathlib import Path
import subprocess

root = Path(__file__).resolve().parent.parent
subprocess.run([root / "scripts/go.sh", "test", "./internal/filetreeui",
                "-run", "^TestFileTreeFrameLifetime$", "-count=1", "-v"],
               cwd=root, check=True)
