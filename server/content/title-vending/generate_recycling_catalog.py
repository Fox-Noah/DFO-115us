"""Generate the exact registered title whitelist for the native disjoint adapter."""
import re
import subprocess
from pathlib import Path

ROOT = Path(__file__).resolve().parents[4]
SCRIPT = ROOT / 'script'
registry = (SCRIPT / 'list/equipment.lst').read_text('utf-8-sig')
ids = {path.lower(): int(ident) for ident, path in re.findall(r'(?m)^\s*(\d+)\s*\n\s*(\S+)', registry)}
found = subprocess.run(['rg', '-l', '-F', '[title name]', str(SCRIPT / 'equipment'), '--glob', '*.equ'],
                       capture_output=True, text=True, encoding='utf-8', check=True)
titles = []
for name in found.stdout.splitlines():
    path = Path(name)
    relative = path.relative_to(SCRIPT).as_posix().lower()
    if relative not in ids:
        continue
    text = path.read_text('utf-8-sig')
    kind = re.search(r'(?m)^\[equipment type\]\s*(\[[^\]]+\])', text)
    if kind and kind[1] == '[title name]':
        titles.append(ids[relative])
titles = sorted(set(titles))
if not titles:
    raise ValueError('no registered titles')
target = ROOT / '补丁合集/title-recycling/title_catalog.h'
target.parent.mkdir(parents=True, exist_ok=True)
target.write_text('#pragma once\n#include <cstdint>\nnamespace title_recycling {\n'
                  'inline constexpr std::uint32_t TitleIds[]{\n' +
                  ''.join('    ' + ','.join(map(str, titles[i:i+12])) + ',\n' for i in range(0,len(titles),12)) +
                  '};\n}\n', encoding='utf-8')
print(f'{len(titles)} registered title IDs -> {target}')
