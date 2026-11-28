"""Round positive native offensive amounts without rebudgeting equipment.

The script tree is authoritative. Conditional selectors, unique IDs, weapon
base panels, negative costs, timers and non-offensive scalars stay byte-exact.
Run after an equipment author/normalizer; the shared custom-option policy owns
round-half-up and the player-facing offensive labels.
"""
from pathlib import Path
from decimal import Decimal
import argparse, collections, json, re, sys, zipfile

sys.path.insert(0, str(Path(__file__).resolve().parent.parent / 'custom-options'))
from integer_effects import TARGET_STATS, whole, effect_description

HEAD = re.compile(r'(?m)^\[([^\]\r\n]+)\][ \t]*\r?$')
NUMBER = r'[-+]?\d+(?:\.\d+)?'
STAT = re.compile(r'^\s*(?:\d+\s+)?`?(' + '|'.join(
    re.escape(k) for k in sorted(TARGET_STATS, key=len, reverse=True)) +
    r')`?\s+`?[+%]`?\s+(' + NUMBER + r')\s*$', re.S)
PERCENT = re.compile(r'^\s*(?:(?:\d+|`(?:all|fire|water|light|dark)`|(?:all|fire|water|light|dark))\s+)?'
                     r'`?%`?\s+(' + NUMBER + r')\s*$', re.S)
DIRECT = frozenset(('unique increase damage', 'unique increase critical damage',
    'increase damage', 'increase critical damage', 'add increase damage',
    'add increase critical damage', 'add absolute damage',
    'add absolute damage buff', 'additional damage', 'all attack bonus rate',
    'skill attack bonus rate'))
ELEMENT = frozenset(('fire attack', 'water attack', 'light attack',
                     'dark attack', 'all elemental attack'))
DESCRIPTION = frozenset(('basic explain', 'detail explain', 'explain'))
# These existing descriptions claimed a different stat/linear step than their
# native branches. Bind prose to the same original stages after rounding;
# effects, appendage lifetimes and trigger conditions are not rebuilt here.
PROSE_REPAIRS = {
 100220717: {'技能伤害 +9.5%%': '最终伤害 +33%%'},
 102000136: {
  '攻击时， 增加2%%的物理攻击力、 魔法攻击力和独立攻击力， 同时减少2%%的防御力， 效果持续60秒。 (效果可重叠， 但增加或减少的上限为60%%； 冷却时间0.1秒)':
  '攻击时， 叠加物理、 魔法和独立攻击力增益， 同时每层减少2%%的物理和魔法防御力， 效果持续60秒。\\n三攻增益：第1、 2层均为 +1%%， 此后每两层提高1%%， 第30层最多 +15%%。\\n防御降低最多30层、 -60%%； 冷却时间0.1秒。'},
 102030477: {
  '攻击时， 有10%%的几率增加12%%的最终伤害， 效果持续100秒。':
  '攻击时， 有10%%的几率叠加三攻与速度增益， 效果持续100秒。\\n第1～4层物理、 魔法和独立攻击力分别 +5%%、 +9%%、 +14%%、 +18%%； 每层攻击、 移动和施放速度 +8%%。'},
 114020123: {
  '暴击攻击时， 额外增加5%%的暴击伤害， 效果持续100秒。':
  '攻击命中时， 叠加额外暴击伤害增益， 效果持续100秒。\\n第1～8层额外暴击伤害分别 +4%%、 +8%%、 +11%%、 +15%%、 +19%%、 +23%%、 +26%%、 +30%%。',
  '(最多增加40%%， 冷却时间0.1秒)': '(最多叠加8层， 额外暴击伤害最多 +30%%， 冷却时间0.1秒)'},
 109040307: {
  '每提升1点强化或增幅等级， 攻击时额外增加3%%的伤害。':
  '强化或增幅等级为1～10时， 攻击时额外增加的伤害分别为2%%、 4%%、 5%%、 7%%、 9%%、 10%%、 12%%、 14%%、 16%%、 17%%。',
  '(最多增加30%%)': '(强化或增幅等级达到10及以上时， 最多额外增加17%%的伤害)',
  '(最多增加9.5%%)': '(最多增加10%%)'},
}

def description(text):
    text = effect_description(text)
    # EQU prose uses these native Chinese orders in addition to the custom
    # options' "攻击力 +N". Match the offensive label, never an arbitrary %.
    text = re.sub(r'((?:属性强化|攻击力|伤害)增幅提高至)(\d+\.\d+)',
                  lambda m: m[1]+str(whole(m[2])), text)
    text = re.sub(r'((?:增加|附加)\s*)(\d+\.\d+)(?=%%?的(?:物理|魔法|独立|最终|暴击)?(?:攻击力|伤害))',
                  lambda m: m[1]+str(whole(m[2])), text)
    return text

def segments(text):
    strings = [(m.start(), m.end()) for m in re.finditer(r'`[^`]*`', text)]
    tags = [m for m in HEAD.finditer(text)
            if not any(a <= m.start() < b for a, b in strings)]
    for i, m in enumerate(tags):
        end = tags[i+1].start() if i+1 < len(tags) else len(text)
        yield m[1], m.end(), end, text[m.end():end]

def amount_cells(text):
    """Yield only audited single-amount grammars; never a last-number guess."""
    for tag, start, end, payload in segments(text):
        match = None
        if tag in ('stat', 'stat by condition', 'unique stat by condition'):
            match = STAT.fullmatch(payload)
        elif tag in DIRECT:
            match = PERCENT.fullmatch(payload)
        elif tag in ELEMENT:
            match = re.fullmatch(r'\s*(' + NUMBER + r')\s*', payload)
        if match:
            group = match.lastindex
            token = match[group]
            if Decimal(token) > 0 and Decimal(token) != whole(token):
                yield dict(tag=tag, start=start+match.start(group),
                    end=start+match.end(group), before=token,
                    after=str(whole(token)))

def normalize(text, item_id=0):
    changes = list(amount_cells(text))
    edits = [(r['start'], r['end'], r['after']) for r in changes]
    # Only explanations belonging to this equipment are touched. Do not run
    # text substitutions over flavor/name, encoded references or trigger data.
    for tag, start, end, payload in segments(text):
        if tag not in DESCRIPTION: continue
        after = payload
        for before, replacement in PROSE_REPAIRS.get(item_id, {}).items():
            after = after.replace(before, replacement)
        after = description(after)
        if after != payload:
            edits.append((start, end, after))
    for start, end, after in sorted(edits, reverse=True):
        text = text[:start] + after + text[end:]
    return text, changes

def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--root', type=Path, required=True)
    p.add_argument('--paths', type=Path, required=True,
                   help='Explicit script-relative registered EQU paths')
    p.add_argument('--work', type=Path, required=True)
    p.add_argument('--apply', action='store_true')
    a = p.parse_args(); a.work.mkdir(parents=True, exist_ok=True)
    paths = [s.strip().replace('\\', '/') for s in
             a.paths.read_text('utf-8-sig').splitlines()
             if s.strip() and not s.lstrip().startswith('#')]
    assert len(paths) == len(set(paths)), 'duplicate paths'
    pending = []; records = []
    for rel in paths:
        assert rel.startswith('equipment/') and rel.endswith('.equ')
        file = a.root / 'script' / rel
        assert file.resolve().is_relative_to((a.root / 'script' / 'equipment').resolve())
        raw = file.read_bytes(); text = raw.decode('utf-8-sig')
        item_id = int(Path(rel).stem) if Path(rel).stem.isdigit() else 0
        after, fields = normalize(text, item_id)
        assert normalize(after, item_id)[0] == after, 'non-idempotent: ' + rel
        if after == text: continue
        result = ((b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b'') +
                  after.encode('utf8'))
        pending.append((rel, raw, result))
        records.append(dict(path=rel, fields=fields))
    if a.apply and pending:
        archive = a.work / 'equipment-integers-before.zip'
        if archive.exists(): raise RuntimeError('Refusing to overwrite recovery inputs')
        with zipfile.ZipFile(archive, 'x', zipfile.ZIP_DEFLATED) as z:
            for rel, raw, _ in pending: z.writestr(rel, raw)
        for rel, raw, after in pending:
            file = a.root / 'script' / rel
            if file.read_bytes() != raw: raise RuntimeError('source changed: ' + rel)
            file.write_bytes(after)
    summary = dict(scanned=len(paths), changed=len(pending),
        amounts=sum(len(r['fields']) for r in records), applied=a.apply,
        by_tag=dict(collections.Counter(f['tag'] for r in records for f in r['fields'])))
    if not pending and (a.work / 'equipment-integers-before.zip').exists():
        (a.work / 'equipment-integer-recheck.json').write_text(
            json.dumps(summary, ensure_ascii=False, indent=2), 'utf8')
        print(json.dumps(summary, ensure_ascii=False)); return
    (a.work / 'equipment-integer-changes.json').write_text(
        json.dumps(records, ensure_ascii=False, indent=2), 'utf8')
    (a.work / 'equipment-integer-summary.json').write_text(
        json.dumps(summary, ensure_ascii=False, indent=2), 'utf8')
    (a.work / 'paths-equipment.txt').write_text(
        ''.join(rel+'\n' for rel, _, _ in pending), 'utf8')
    print(json.dumps(summary, ensure_ascii=False))

if __name__ == '__main__': main()
