"""Generate the approved equipment definitions for guarded PVF injection."""
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[5]
OUT = ROOT / '任务区/死亡阴影定稿_20261113/equipment-candidates'
sys.path.insert(0, str(ROOT / 'Server/server/content/talent-skills'))
from sp_anchor_effects import Engine

COMMON = Path('equipment/character/common')
FILES = {
    'coat': COMMON / 'jacket/leather/100060758.equ',
    'pants': COMMON / 'pants/leather/100110745.equ',
    'shoulder': COMMON / 'shoulder/leather/100160681.equ',
    'belt': COMMON / 'belt/leather/100210705.equ',
    'shoe': COMMON / 'shoes/leather/100260725.equ',
    'myth': COMMON / 'jacket/leather/100060773.equ',
}
ZONE, OWN_ZONE = 963142, 963145
MARKERS = {'coat': 6580, 'pants': 6581, 'shoulder': 6582,
           'belt': 6583, 'shoe': 6584, 'myth': 6580, 'set5': 6591}
LEAVE = {'coat': 963146, 'pants': 963147, 'shoulder': 963148,
         'belt': 963149, 'shoe': 963150, 'myth': 963146, 'set5': 963151}
COOLDOWN = {'coat': 963152, 'pants': 963153, 'shoulder': 963154,
            'belt': 963155, 'shoe': 963156, 'myth': 963157}
TEXT = {
    'coat': ('普通攻击命中时，有3%%的几率生成<tst::common_basic_high1>[阴影领域]<tst::default>'
             '（位于阴影领域期间，攻击、施法、移动速度+30%%）\\n位于阴影领域还会使受到的物理、魔法伤害-35%%'),
    'pants': ('被攻击时生成<tst::common_basic_high1>[阴影领域]<tst::default>'
              '（位于阴影领域期间，攻击、施法、移动速度+30%%）\\n阴影领域还会使物理、魔法、独立攻击力+30%%'),
    'shoulder': ('破招或背击命中时生成<tst::common_basic_high1>[阴影领域]<tst::default>'
                 '（位于阴影领域期间，攻击、施法、移动速度+30%%）\\n阴影领域还会使物理、魔法暴击率+10%%，暴击伤害+25%%'),
    'belt': ('施放觉醒技能时生成<tst::common_basic_high1>[阴影领域]<tst::default>'
             '（位于阴影领域期间，攻击、施法、移动速度+30%%）\\n阴影领域还会使除觉醒技能以外的技能冷却时间-20%%'),
    'shoe': ('前冲攻击命中时生成<tst::common_basic_high1>[阴影领域]<tst::default>'
             '\\n阴影领域还会使你的回避率提高30%%'),
    'myth': ('施放技能时，有10%%的几率生成<tst::common_basic_high1>[阴影领域]<tst::default>'
             '（位于阴影领域期间，攻击、施法、移动速度+30%%）\\n阴影领域还会使造成的伤害提高50%%'
             '\\n阴影领域的效果在离开后保留5秒'),
}


def cond(*parts):
    return ''.join(f'[{tag}]\n\t{value}\n' for tag, value in parts)


def block(condition, action):
    return '[if]\n' + condition + '[/if]\n[then]\n[target]\n\tmyself\n\t-1\n' + action + '[/then]\n'


def periodic():
    return '[time]\n\t10\t1\t0\n'


def appendage(number, duration=0):
    return f'[equipment duration]\n\t{duration}\n[appendage]\n\t{number}\n'


def remove(number):
    return f'[remove appendage]\n\t{number}\n'


def lifecycle(key):
    marker, latch = MARKERS[key], LEAVE[key]
    out = ''
    # Some native marker payloads have a finite default duration; renew while
    # inside instead of allowing an interruption every time that timer expires.
    out += block(periodic() + cond(('my appendage', ZONE), ('not my appendage', latch)),
                 appendage(marker))
    out += block(periodic() + cond(('my appendage', ZONE), ('my appendage', latch)),
                 remove(marker) + appendage(marker) + remove(latch))
    base = periodic() + cond(('not my appendage', ZONE), ('my appendage', marker), ('not my appendage', latch))
    out += block(base + cond(('not my appendage', 6587)), remove(marker))
    out += block(base + cond(('my appendage', 6587), ('not my appendage', 6589)),
                 remove(marker) + appendage(marker, 5000) + appendage(latch))
    out += block(base + cond(('my appendage', 6587), ('my appendage', 6589)),
                 remove(marker) + appendage(marker, 10000) + appendage(latch))
    return out


def bound(marker, effect):
    return (block(periodic() + cond(('my appendage', marker), ('not my appendage', effect)), appendage(effect)) +
            block(periodic() + cond(('not my appendage', marker), ('my appendage', effect)), remove(effect)))


def shared_speed(marker):
    acquire = block(periodic() + cond(('my appendage', marker), ('not my appendage', 963100)), appendage(963100))
    checks = cond(('my appendage', 963100), *(('not my appendage', i) for i in range(6580, 6585)))
    return acquire + block(periodic() + checks, remove(963100))


def spawn(condition, key, probability=None):
    check = condition + cond(('not my appendage', OWN_ZONE), ('not my appendage', 7634),
                             ('not my appendage', COOLDOWN[key]))
    action = '' if probability is None else f'[probability]\n\t{probability}\n'
    action += remove(6590) + '[duration]\n\t1000\n[appendage]\n\t7634\n' + appendage(COOLDOWN[key], 1000)
    return block(check, action)


def awakening_trigger():
    engine = Engine()
    pairs = {(row['token'], row['id']) for row in engine.rows if row['awakening_stage'] > 0}
    pairs.update((row['token'], row['id']) for row in engine.legacy if row['level'] in (50, 85, 100))
    return '[event use skill]\n' + ''.join(f'\t`{job}`\n\t{skill}\n' for job, skill in sorted(pairs)) + '[/event use skill]\n'


def equipment(key):
    rel = FILES[key]
    original = (ROOT / 'script' / rel).read_text(encoding='utf-8-sig').replace('\r\n', '\n')
    head, sep, _ = original.partition('[if]\n')
    if not sep:
        raise ValueError(f'Cannot locate the current effect section: {rel}')
    head = re.sub(r'(?ms)^\[(?:basic explain|detail explain)\]\n.*?(?=^\[[^\n]+\])',
                  lambda m: m.group(0).split('\n', 1)[0] + '\n\t`' + TEXT[key] + '`\n', head)
    head = re.sub(r'(?ms)^\[buff (?:basic|detail) explain\]\n.*?(?=^\[[^\n]+\])', '', head)
    if key == 'myth':
        head = re.sub(r'(?m)^\[all elemental attack\]\n\s*9\s*\n', '', head)
    text = head
    if key == 'coat':
        # The native attack-state condition distinguishes ordinary hits from
        # dash and jump attacks, including a separate attack-object source.
        text += spawn('[attack success]\n\t1\n[my attack state]\n\tattack\n', key, 3)
    elif key == 'pants':
        text += spawn('[hit]\n\t1\n', key)
    elif key == 'shoulder':
        for kind in ('counter', 'back attack'):
            text += spawn(f'[attack success]\n\t1\n[attack condition]\n\t`{kind}`\n', key)
    elif key == 'belt':
        text += spawn(awakening_trigger(), key)
    elif key == 'shoe':
        text += spawn('[attack success]\n\t1\n[my state]\n\t`dash attack`\n', key)
    else:
        text += spawn('[event use skill]\n\tcommon\n\t-1\n[/event use skill]\n', key, 10)
        text += block(periodic(), appendage(6587))
        text += block(periodic() + cond(('my appendage', 3751), ('not my appendage', 6589)), appendage(6589))
        text += block(periodic() + cond(('not my appendage', 3751), ('my appendage', 6589)), remove(6589))
    marker = MARKERS[key]
    text += lifecycle(key) + shared_speed(marker)
    effect = {'coat': 963159, 'pants': 963160, 'shoulder': 963161,
              'belt': 963163, 'shoe': 963162}.get(key)
    if effect:
        text += bound(marker, effect)
    if key in ('shoulder', 'myth'):
        tag, amount = ('unique increase critical damage', 25) if key == 'shoulder' else ('unique increase damage', 50)
        text += block(periodic() + cond(('my appendage', marker)),
                      f'[equipment duration]\n\t200\n[{tag}]\n\t0\n\t%\n\t{amount}\n')
    if key == 'myth':
        text += ('[custom ability type]\n\tmythology enchant\n[custom ability count]\n\t3\n'
                 '[custom ability info list]\n\t173\t174\t175\n[/custom ability info list]\n')
        suffix = original.split('[additional effect ani]\n', 1)
        if len(suffix) != 2:
            raise ValueError('Missing mythic presentation fields')
        text += '[additional effect ani]\n' + suffix[1]
    else:
        randoms = re.findall(r'(?m)^\[create random option\]\n[^\n]*\n', original)
        if len(randoms) != 4:
            raise ValueError(f'Current option slots differ: {rel}')
        text += ''.join(randoms)
    path = OUT / rel
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding='utf8', newline='\n')


def set_piece(number, content, description):
    return (f'[piece set ability]\n\t{number}\n' + content +
            '[parameter basic explain]\n\t`' + description + '`\n' +
            '[parameter detail explain]\n\t`' + description + '`\n[/piece set ability]\n')


def make_set():
    three = block(periodic(), appendage(3751))
    three += block(periodic(), appendage(6587))
    # The native counter rule will consult the immediate zone predicate for
    # each hit, so it does not remain active during the leave-time extension.
    three += block('[time]\n\t200\t1\t0\n', appendage(963165))
    three += block('[time]\n\t1000\t1\t0\n' + cond(('my appendage', ZONE)),
                   '[equipment duration]\n\t0\n[restore]\n\thp\n\t%\n\t2\t0\n'
                   '[restore]\n\tmp\n\t%\n\t2\t0\n')
    desc3 = ('位于阴影领域内时，每秒恢复2%%的HP和MP'
             '\\n位于阴影领域内时，破招攻击力+35%%'
             '\\n离开阴影领域后，阴影领域的效果保留5秒')

    five = lifecycle('set5') + bound(6591, 963164) + bound(6591, 963132)
    condition = ('[attack success]\n\t1\n' + cond(('my appendage', ZONE)) +
                 '[cooltime]\n\t1000\n[target appendage count]\n\tmyself\n\t-1\n\t<=\n\t6590\t998\n')
    five += block(condition, appendage(6590))
    five += block('[hit]\n\t1\n' + cond(('my appendage', ZONE)) + '[cooltime]\n\t30000\n',
                  '[equipment duration]\n\t5000\n[buff]\n\tinvincible\n')
    desc5 = ('在阴影领域内攻击时，扩大阴影领域范围'
             '\\n位于阴影领域内受到攻击时，进入无敌状态，持续5秒（冷却时间30秒）'
             '\\n阴影领域还会使你进入霸体状态，且技能攻击力+30%%')
    rel = Path('equipment/character/partset4/15215_set_item.equ')
    path = OUT / rel
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text('#PVF_File\n' + set_piece(3, three, desc3) + set_piece(5, five, desc5),
                    encoding='utf8', newline='\n')


if __name__ == '__main__':
    for key in FILES:
        equipment(key)
    make_set()
    print('Prepared six equipment definitions and one set definition.')
