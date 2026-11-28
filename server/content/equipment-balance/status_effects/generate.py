"""Generate the equipment status-effect rules consumed by DNFUI."""
from pathlib import Path
import json

root = Path(__file__).resolve().parents[5]
data = json.loads(Path(__file__).with_name('rules.json').read_text(encoding='utf-8'))
lines = [
    '#pragma once',
    '#include <array>',
    'namespace equipment_status_data {',
    'struct AttackPowerStatus { unsigned item; unsigned block; float percent; };',
    'struct Vulnerability { std::array<unsigned,13> members; unsigned minimum; double percent; unsigned maximum; };',
    f'inline constexpr std::array<AttackPowerStatus,{len(data["attack_power_status"])}> AttackPowerStatuses{{{{',
]
for rule in data['attack_power_status']:
    lines.append(f'    {{{rule["item"]},{rule["block"]},{rule["percent"]:.6f}f}},')
lines += ['}};', f'inline constexpr std::array<Vulnerability,{len(data["status_vulnerability"])}> Vulnerabilities{{{{']
for rule in data['status_vulnerability']:
    members = rule['members'] + [0] * (13 - len(rule['members']))
    lines.append('    {{{' + ','.join(map(str, members)) + '}},' +
                 f'{rule["minimum_pieces"]},{rule["percent_per_status"]:.6f},{rule["maximum_statuses"]}' + '},')
lines += ['}};', '}', '']
target = root / '补丁合集/equipment-status-effects/data.h'
target.parent.mkdir(parents=True, exist_ok=True)
target.write_text('\n'.join(lines), encoding='utf-8', newline='\n')
