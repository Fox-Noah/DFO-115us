"""Overwrite one short, readable TXT. Internal protocol JSON is not persisted."""
import datetime
import json
from pathlib import Path


def load_copy():
    return json.loads(Path(__file__).with_name('ui-copy.json').read_text(encoding='utf-8'))


def change_counts(report):
    counts = {}
    for row in report.get('legacy', {}).get('changes', []):
        name = row.get('repair') or row.get('field') or row.get('table') or 'legacy'
        counts[name] = counts.get(name, 0) + 1
    for key, label in (('attributes', 'missing-growth-attributes'), ('g_series', 'female-g-series'),
                       ('mythic_ranks', 'death-shadow-mythic-ranks')):
        if report.get(key, {}).get('changes'):
            counts[label] = len(report[key]['changes'])
    counts.update(report.get('native', {}).get('applied', {}))
    if report.get('retired_sources', {}).get('removed'):
        counts['retired-sources'] = len(report['retired_sources']['removed'])
    settings = sum(item['common_added'] for item in report.get('settings', []))
    if settings:
        counts['client-settings'] = settings
    return counts


def write_report(root, report):
    copy = load_copy()
    labels = copy.get('step_labels', {})
    templates = copy['report_copy']
    status = copy['messages'].get({'updated': 'upgrade_success', 'verified': 'upgrade_success', 'restored': 'restore_success',
              'not_applied': 'upgrade_not_applied', 'failed': 'upgrade_failed'}.get(report.get('status')),
              templates['organized'])
    if report.get('status') in ('updated', 'verified') and (report.get('pending') or report.get('warnings')):
        status = copy['messages']['upgrade_partial_success']
    lines = [templates['time'].format(time=datetime.datetime.now().strftime('%Y-%m-%d %H:%M:%S')),
             templates['result'].format(result=status)]
    if report.get('backup_created'):
        lines.append(templates['backup_created'])
    for name, count in change_counts(report).items():
        if count and (report.get('status') == 'updated' or name in ('retired-sources', 'client-settings')):
            lines.append(templates['changed'].format(changed=templates['count'].format(step=labels.get(name, name), count=count)))
    seen = set()
    for item in report.get('pending', []):
        name = labels.get(item.get('step') or item.get('repair'), item.get('step') or item.get('repair') or '更新')
        reason = ' '.join(str(item.get('reason') or '').split())
        owner = templates['character'].format(id=item['character_id']) if item.get('character_id') else ''
        text = templates['pending_item'].format(owner=owner,step=name,reason=reason)
        if text not in seen:
            seen.add(text)
            lines.append(templates['pending'].format(pending=text))
    for warning in report.get('warnings', []):
        if report.get('pending') and warning.endswith('详见处理记录。'):
            continue
        if warning not in seen:
            seen.add(warning)
            lines.append(warning)
    path = root / '存档备份/处理记录.txt'
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text('\n'.join(lines) + '\n', encoding='utf-8-sig')
    return path
