"""Project the title vending design to the live script source."""
import argparse
import json
import re
import sys
import zipfile
from pathlib import Path

from effects import rebuild

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT / 'script'
sys.path.insert(0, str(HERE.parent / 'town-supplies'))
from town_supplies import KANNA_POTION_IDS, POTIONS, STACKABLE_LIST, potion_updates
COIN = 50021739
BOX = 199990119
FRAGMENT = 199990120
FRAGMENT_PATH = 'stackable/titlevending/title_fragment.stk'
COIN_PATH = 'stackable/dfo/cash/2017/0117/renewal/premium_token.stk'
SHOP_PATH = 'itemshop/84_kanna.shp'
KEEP_SHOP = {1150,1151,1153,1154,1156,1157,1159,1160,1162,1163,1165,1166,1168,1169,1192,1193,1020,1021,1022,1023}
REMOVE_SHOP = {10357413,10307660,10307661,10400470,10400471,10400472}


def value(text):
    return chr(96) + text + chr(96)


def field(tag, *lines):
    return f'[{tag}]\n' + ''.join(f'\t{line}\n' for line in lines)


def swap(text, key, before, after):
    expression = re.compile(r'(?m)^(' + re.escape(key) + r')([^\r\n]*)')
    match, = expression.finditer(text)
    if match[2] not in (before, after):
        raise ValueError((key, match[2]))
    return text[:match.start(2)] + after + text[match.end(2):]


def selection(titles):
    return '#PVF_File\n' + ''.join((
        field('name', value('称号自选礼盒')),
        field('explain', value('开启后， 可以从称号售货机的称号中选择获得1个。')),
        field('grade', 1),
        field('rarity', 2),
        field('usable job', '[all]'), '[/usable job]\n',
        field('attach type', '[account]'),
        field('minimum level', 1),
        field('icon', 'Item/stackable/cash_japan.img', 1158),
        field('stackable type', '[booster selection]', 0),
        field('move wav', 'CLOTH_TOUCH'),
        field('need material', f'{FRAGMENT}\t300'), '[/need material]\n',
        field('booster category num', 0),
        field('booster selection num', 1),
        field('booster select category', '0\t0'),
        field('equipment', *(f'{row["id"]}\t1' for row in titles)), '[/equipment]\n',
        '[/booster select category]\n',
        field('booster category name', value('请选择1个称号。')), '[/booster category name]\n',
        field('disable random drop'),
    ))


def shop(text, offers):
    original = set()
    def remove(match):
        index = int(re.search(r'\[index\]\s+(\d+)', match[0])[1])
        original.add(index)
        if index in REMOVE_SHOP or index in KANNA_POTION_IDS or index in offers:
            return ''
        return match[0]
    result = re.sub(r'(?ms)^\[item\].*?^\[/item\]\n', remove, text)
    if original - REMOVE_SHOP - KANNA_POTION_IDS - set(offers) != KEEP_SHOP:
        raise ValueError(('unexpected Kanna shop rows', original))
    rows = []
    potion_slots = iter(range(1551, 1559))
    for template in offers:
        slot = 1559 if template == BOX else next(potion_slots)
        rows.extend((field('item', slot), field('index', template), '[/item]\n'))
    return result.replace('[/sell item list]\n', ''.join(rows) + '[/sell item list]\n', 1)


def world(text):
    header, digits, tail = re.fullmatch(r'(.*?\[world drop\]\n)([\s\d-]+)(\[/world drop\]\s*)', text, re.S).groups()
    remaining = list(map(int, digits.split()))
    rows = []
    cursor = 0
    while cursor < len(remaining):
        end = next(i for i in range(cursor + 2, len(remaining), 2) if remaining[i] == -1)
        level, column, *pairs = remaining[cursor:end]
        if level != len(rows) + 1 or column != 0:
            raise ValueError(('unexpected world row', level, column))
        rate = 1000
        kept = []
        for i in range(0, len(pairs), 2):
            item, weight = pairs[i:i + 2]
            if item != COIN:
                kept.extend((item, weight))
        if sum(kept[1::2]) + rate > 100000:
            raise ValueError(('world weights saturate', level))
        rows.append('\t' + '\t'.join(map(str, [level, column, *kept, COIN, rate, -1])))
        cursor = end + 1
    if len(rows) != 200:
        raise ValueError(('incomplete world drop levels', len(rows)))
    return header + '\n'.join(rows) + '\n' + tail


def plan(titles):
    updates = {}
    def read(path):
        return (SCRIPT / path).read_text(encoding='utf-8-sig')
    def put(path, text):
        updates[path] = text.encode('utf-8-sig')
    def block(text, key, replacement):
        text, count = re.subn(r'(?m)^\[' + key + r'\]\n\t[^\n]*\n', lambda _: field(key, value(replacement)), text)
        if count != 1:
            raise ValueError(key)
        return text
    npc = 'npc/vendingmachine_pc.npc'
    npc_text = block(read(npc), 'name', '称号售货机')
    put(npc, block(npc_text, 'field name', '称号售货机'))
    coin_text = block(read(COIN_PATH), 'name', '黑钻硬币')
    put(COIN_PATH, block(coin_text, 'explain', '可在称号售货机抽取称号。'))
    put(FRAGMENT_PATH, '#PVF_File\n' + ''.join((
        field('name', value('称号碎片')),
        field('explain', value('分解称号时可以获得。 可在卡妮娜处兑换称号自选礼盒。')),
        field('grade', 1), field('rarity', 2),
        field('usable job', '[all]'), '[/usable job]\n',
        field('attach type', '[account]'), field('minimum level', 1),
        field('icon', 'Item/stackable/material.img', 316),
        field('field image', 'Item/FieldImage.img', 30),
        field('stackable type', '[material]', 0),
        field('stack limit', 10000), field('move wav', 'CUBE_TOUCH'),
        field('disable random drop'),
    )))
    put('etc/worlddrop.etc', world(read('etc/worlddrop.etc')))
    offers = {ident: values[0] for ident, values in POTIONS.items()}
    potions = potion_updates()
    registry = potions.pop(STACKABLE_LIST)
    for path, text in potions.items():
        put(path, text)
    if titles:
        rewards = [row for row in titles if row['pool']]
        if len({row['id'] for row in titles}) != len(titles) or not rewards:
            raise ValueError('invalid title catalogue')
        for row in titles:
            put(row['path'], rebuild(read(row['path']), row))
        offers[BOX] = 'stackable/titlevending/title_selection.stk'
        put(offers[BOX], selection(rewards))
        # VM rows use template, relative weight, amount, reserved.
        weight = {2: 2, 3: 1}
        put('etc/pcroom.vm', '#PVF_File\n[item group]\n' + field('group num', 1) +
            field('material', f'{COIN}\t1') +
            field('output', *(f'{row["id"]}\t{weight[row.get("rarity", 2)]}\t1\t0' for row in rewards)) +
            '[/output]\n[/item group]\n')
    put(SHOP_PATH, shop(read(SHOP_PATH), offers))
    extra = []
    for ident, path in {**offers, FRAGMENT: FRAGMENT_PATH}.items():
        matches = re.findall(rf'(?mi)^\s*{ident}\s*\n\s*(\S+)', registry)
        if matches and matches != [path]:
            raise ValueError(('occupied template ID', ident, matches))
        if not matches:
            extra.append(f'\t{ident}\n\t{path}\n')
    put(STACKABLE_LIST, registry.rstrip('\n') + '\n' + ''.join(extra))
    path = 'string/dnf.uv.str'
    uv = (SCRIPT / path).read_bytes().decode('utf-16le')
    updated = swap(uv, '60490>', 'NEO高级自动售货机', '称号售货机')
    updated = swap(updated, '101032087>', '抽取 x10', '抽取11次')
    updates[path] = updated.encode('utf-16le')
    return updates


def apply(updates, work):
    changed = {}
    for path, after in updates.items():
        target = SCRIPT / path
        before = target.read_bytes() if target.is_file() else None
        if before != after:
            changed[path] = (before, after)
    if changed:
        with zipfile.ZipFile(work / 'script-before.zip', 'x', zipfile.ZIP_DEFLATED) as before_zip:
            for path, (before, _) in changed.items():
                if before is not None:
                    before_zip.writestr(path, before)
        for path, (before, after) in changed.items():
            target = SCRIPT / path
            if (target.read_bytes() if target.exists() else None) != before:
                raise ValueError(('source changed before write', path))
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(after)
    (work / 'paths.txt').write_text(''.join(path + '\n' for path in changed), encoding='utf-8')
    print(f'{len(changed)} source changes / {len(updates)} explicit paths')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--apply', action='store_true')
    parser.add_argument('--titles-only', action='store_true',
                        help='write title definitions and the two reward lists only')
    parser.add_argument('--recycling-only', action='store_true',
                        help='write only the recycling material, registry, coin description and selection cost')
    args = parser.parse_args()
    titles_path = HERE / 'titles.json'
    titles = json.loads(titles_path.read_text('utf-8'))
    updates = plan(titles)
    if args.titles_only:
        paths = {row['path'] for row in titles} | {'etc/pcroom.vm', 'stackable/titlevending/title_selection.stk'}
        updates = {path: data for path, data in updates.items() if path in paths}
    if args.recycling_only:
        paths = {FRAGMENT_PATH, COIN_PATH, STACKABLE_LIST, 'stackable/titlevending/title_selection.stk'}
        updates = {path: data for path, data in updates.items() if path in paths}
    if args.apply:
        args.work.mkdir(parents=True, exist_ok=True)
        apply(updates, args.work)
    else:
        print(f"{sum(row['pool'] for row in titles)} title rewards / {len(updates)} script paths")


if __name__ == '__main__':
    main()
