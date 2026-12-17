"""Check tracked publication boundaries without printing credential values."""

import pathlib
import re
import subprocess
import sys

root = pathlib.Path(__file__).resolve().parent.parent
paths = subprocess.check_output(["git", "ls-files", "-z"], cwd=root).decode().split("\0")
problems = []
for name in filter(None, paths):
    path = pathlib.PurePosixPath(name)
    if (
        path.name == ".env"
        or path.suffix.lower() in {".db", ".sqlite", ".sqlite3", ".exe", ".msi", ".log"}
        or path.parts[0] in {"data", "release"}
        or "node_modules" in path.parts
        or "webview" in path.parts
    ):
        problems.append((name, "private data or generated output"))
        continue
    source = root / name
    if source.suffix.lower() not in {".go", ".py", ".js", ".vue", ".md", ".json", ".yml", ".ps1", ".wxs"}:
        continue
    text = source.read_text(encoding="utf-8")
    if re.search(r"eyJ[A-Za-z0-9_-]{12,}\.[A-Za-z0-9_-]{12,}\.[A-Za-z0-9_-]{20,}", text):
        problems.append((name, "literal JWT credential"))
if problems:
    for name, reason in problems:
        print(f"{name}: {reason}", file=sys.stderr)
    sys.exit(1)
print("Source publication boundary OK")
