"""Prepare native scale-aware zone actions and their held animation frames."""
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[5]
WORK = ROOT / '任务区/死亡阴影定稿_20261113/area-candidates'
ACT = Path('passiveobject/equipmentpassiveobject/100lv_epic/armor/armorleather/death_shadow/action')
ANIMATION = ACT.parent / 'animation'
STAGES = {
    'shadow_land1_basic.act': 135,
    'shadow_land1_1.act': 160,
    'shadow_land1_2.act': 185,
    'shadow_land1_3.act': 220,
    'shadow_land1_4.act': 260,
    'shadow_land1_5.act': 310,
}
def prepare() -> None:
    for name, radius in STAGES.items():
        rel = ACT / name
        raw = (ROOT / 'script' / rel).read_bytes()
        text = raw.decode('utf-8-sig').replace('\r\n', '\n')
        old = re.findall(r'(?m)^\[DISTANCE(?: SCALE RELATIVE)?\]\s*\n\[(?:<=|>=)\]\s*\n\s*(-?\d+)', text)
        if not old or str(radius) not in old:
            raise ValueError(f'{rel}: expected native radius missing')
        text = text.replace('[DISTANCE]', '[DISTANCE SCALE RELATIVE]')
        # The native staged actions use the owner's stack count. Advance the
        # existing action on the next game tick so the visible stage and the
        # position predicate use the same stack count without a 500 ms lag.
        pattern = (r'(\[TRIGGER\]\n\[CHECK TIME\]\n)\s*500\s*\n'
                   r'(?=\[WHICH\]\n\[SUMMON MASTER\]\n\[/WHICH\]\n'
                   r'\[CHECKUP SCRIPT APPENDAGE\]\n\s*6590\b)')
        text = re.sub(pattern, r'\g<1>\t1\n', text)
        target = WORK / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes((b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b'') + text.encode('utf8'))

    for index in range(6):
        suffix = '' if index == 0 else f'_{index}'
        rel = ANIMATION / f'deathbottom_01{suffix}.ani'
        raw = (ROOT / 'script' / rel).read_bytes()
        text = raw.decode('utf-8-sig').replace('\r\n', '\n')
        # The original held frame ended after about 100 seconds. A one-hour
        # hold permits the accepted 999 once-per-second stages to be reached;
        # the explicit native exit action can still advance to frame 2.
        original = '[DELAY]\n\t99999\n'
        revised = '[DELAY]\n\t3600000\n'
        if text.count(original) != 1 and text.count(revised) != 1:
            raise ValueError(f'{rel}: expected held frame missing')
        text = text.replace(original, revised, 1)
        target = WORK / rel
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes((b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b'') + text.encode('utf8'))

    print(f'Prepared {len(STAGES)} scale-aware actions and held animations in {WORK}')


if __name__ == '__main__':
    prepare()
