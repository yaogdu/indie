#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

python3 - "${ROOT_DIR}" <<'PY'
from pathlib import Path
import re
import sys

root = Path(sys.argv[1]).resolve()
scan_roots = [root]
allowed_dirs = {root / 'docs', root / 'docs' / 'releases'}
md_files = []
for path in root.rglob('*.md'):
    if path.parent == root or any(parent == path.parent or parent in path.parents for parent in allowed_dirs):
        md_files.append(path)
md_files = sorted(set(md_files))
pat = re.compile(r'!?\[[^\]]*\]\(([^)]+)\)')
missing = []
for md in md_files:
    text = md.read_text(encoding='utf-8')
    for raw in pat.findall(text):
        target = raw.strip()
        if not target or target.startswith(('http://', 'https://', 'mailto:', '#')):
            continue
        target = target.split('#', 1)[0]
        resolved = (md.parent / target).resolve()
        if not resolved.exists():
            missing.append((md.relative_to(root), raw, resolved))
if missing:
    print('FAIL: markdown link check found missing targets')
    for md, raw, resolved in missing:
        print(f'  {md}: {raw} -> {resolved}')
    raise SystemExit(1)
print(f'PASS: markdown link check ({len(md_files)} files)')
for md in md_files:
    print(f'  - {md.relative_to(root)}')
PY
