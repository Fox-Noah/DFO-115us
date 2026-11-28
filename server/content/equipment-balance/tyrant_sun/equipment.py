"""Author the approved legendary Tyrant set from its current 115US scripts."""
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[5]
OUT = ROOT / '任务区/背负太阳的暴君_20261113/装备候选'
sys.path.insert(0, str(ROOT / 'Server/server/content/talent-skills'))
sys.path.insert(0, str(ROOT / '补丁合集/mp-stamina/tools'))
import content as skills
from sp_anchor_effects import Engine
import skill_mp
import scale_cube_mp

BASE = Path('equipment/character/common')
FILES = {
    'coat': BASE / 'jacket/plate/100090625.equ',
    'pants': BASE / 'pants/plate/100140606.equ',
    'shoulder': BASE / 'shoulder/plate/100190564.equ',
    'belt': BASE / 'belt/plate/100240569.equ',
    'shoe': BASE / 'shoes/plate/100290589.equ',
    'neck': BASE / 'amulet/100301425.equ',
    'wrist': BASE / 'wrist/100313138.equ',
    'ring': BASE / 'ring/100323024.equ',
    'support': BASE / 'support/100345550.equ',
    'stone': BASE / 'magicstone/100353692.equ',
    'earring': BASE / 'earring/100390606.equ',
}
STACK, SET2, SET4, SET6 = 963170, 963171, 963172, 963173
STACK_TIMER, STACK_EFFECT_FIRST = 963194, 963200
PULSES = dict(zip(('coat', 'pants', 'shoulder', 'belt', 'shoe', 'neck', 'wrist', 'ring', 'support', 'stone'),
                  range(963174, 963184)))
SHIELD, DASH_SPEED, SKILL_COAT, SKILL_NECK, SKILL_STONE = range(963184, 963189)
RING_CRIT, SLOW, SET_ARMOR, SUPPORT_ARMOR, RING_LATCH = range(963189, 963194)

TEXT = {
    'coat': '技能攻击力+10%%\\n攻击命中时，有15%%的几率获得1层太阳之力\\n攻击命中时，生成相当于生命值最大值10%%的保护罩，持续5秒（冷却时间20秒）',
    'pants': '攻击时，额外增加10%%的伤害增加量\\n前冲时，获得2层太阳之力\\n前冲时，攻击速度和移动速度+10%%，施放速度+15%%，持续5秒',
    'shoulder': '暴击时，额外增加10%%的伤害增加量\\n受到攻击时，获得3层太阳之力\\n受到攻击时，使自身300px范围内的敌人进入束缚状态，持续2秒（冷却时间5秒）',
    'belt': '物理、魔法、独立攻击力+10%%\\n施放觉醒技能时，获得5层太阳之力\\n生命值低于50%%时，每秒恢复生命值最大值的1%%',
    'shoe': '攻击时，附加10%%的伤害\\n前冲攻击的攻击力提高300%%\\n前冲攻击命中时，获得2层太阳之力',
    'neck': '技能攻击力+6%%\\n施放技能时，有5%%的几率获得1层太阳之力',
    'wrist': '攻击时，伤害增加10%%\\n普通攻击命中时，有15%%的几率获得1层太阳之力\\n普通攻击命中时，使敌人的移动速度减少15%%，持续3秒',
    'ring': '最终伤害+10%%\\n破招或背击时，获得3层太阳之力\\n破招或背击时，物理、魔法暴击率+10%%，持续5秒',
    'support': '物理、魔法、独立攻击力+10%%\\n连击数每达到20的倍数时，获得2层太阳之力\\n连击数达到100时，进入霸体状态，持续5秒（冷却时间15秒）',
    'stone': '技能攻击力+10%%\\n物理、魔法防御力+20%%\\n施放消耗无色小晶块的技能时，获得2层太阳之力',
    'earring': '攻击时，附加8%%的火属性伤害',
}
COMMON = '层太阳之力，持续10秒（每层太阳之力使造成的伤害提高1%%，基础最多叠加10层）'


def cond(*pairs):
    return ''.join(f'[{name}]\n\t{value}\n' for name, value in pairs)


def block(condition, action, target='myself', distance=-1):
    return f'[if]\n{condition}[/if]\n[then]\n[target]\n\t{target}\n\t{distance}\n{action}[/then]\n'


def time(ms=200):
    return f'[time]\n\t{ms}\t1\t0\n'


def apd(identity, duration=0):
    return f'[equipment duration]\n\t{duration}\n[appendage]\n\t{identity}\n'


def stat(name, operator, amount):
    return f'[stat by condition]\n\t{name}\n\t{operator}\n\t{amount}\n'


def queue(identity, count=1, chance=None):
    return (('' if chance is None else f'[probability]\n\t{chance}\n') +
            f'[add check count]\n\t{identity}\n\t+\n\t{count}\n')


def count_condition(identity, comparison, value):
    return f'[check count appendage]\n\t{identity}\n\t{comparison}\n\t{value}\n'


def count_delta(identity, value):
    return f'[add check count]\n\t{identity}\n\t+\n\t{value}\n'


def stack_manager():
    result = block(time() + cond(('not my appendage', STACK)), apd(STACK))
    # The native counter survives while equipped; the shared timed marker owns
    # its expiry. Clear without allowing a negative count when that marker ends.
    for step in (16, 8, 4, 2, 1):
        result += block(time(50) + cond(('not my appendage', STACK_TIMER)) +
                        count_condition(STACK, '>=', step), count_delta(STACK, -step))
    caps = [(10, cond(('not my appendage', SET2))),
            (12, cond(('my appendage', SET2), ('not my appendage', SET4))),
            (15, cond(('my appendage', SET4), ('not my appendage', SET6)))]
    for cap, gate in caps:
        for step in (8, 4, 2, 1):
            result += block(time() + cond(('my appendage', STACK_TIMER)) + gate +
                            count_condition(STACK, '>=', cap + step), count_delta(STACK, -step))
    # One shared status grants the current total, regardless of how many pieces
    # are worn. A transition removes the old tier before adding the new tier.
    for count in range(1, 21):
        identity = STACK_EFFECT_FIRST + count - 1
        other = ''.join(f'[remove appendage]\n\t{STACK_EFFECT_FIRST + i - 1}\n'
                        for i in range(1, 21) if i != count)
        result += block(time(50) + cond(('my appendage', STACK_TIMER), ('not my appendage', identity)) +
                        count_condition(STACK, '=', count), other + apd(identity, 500))
        # A finite lease prevents the bonus surviving after the last piece is removed.
        result += block(time() + cond(('my appendage', STACK_TIMER), ('my appendage', identity)) +
                        count_condition(STACK, '=', count), apd(identity, 500))
        result += block(time(50) + cond(('not my appendage', STACK_TIMER), ('my appendage', identity)),
                        f'[remove appendage]\n\t{identity}\n')
    return result


def pulse_manager(identity):
    result = block(time() + cond(('not my appendage', identity)), apd(identity))
    queued = f'[check count appendage]\n\t{identity}\n\t>=\n\t1\n'
    caps = [(10, cond(('not my appendage', SET2))),
            (12, cond(('my appendage', SET2), ('not my appendage', SET4))),
            (15, cond(('my appendage', SET4), ('not my appendage', SET6))),
            (20, cond(('my appendage', SET6)))]
    # Up to five pending increments are drained in one equipment tick. Each
    # checks the shared counter. The same timed marker is renewed even at cap.
    for _ in range(5):
        result += block(time(50) + queued, apd(STACK_TIMER, 10000))
        for cap, gate in caps:
            result += block(time(50) + queued + gate + count_condition(STACK, '<', cap), count_delta(STACK, 1))
        result += block(time(50) + queued, f'[add check count]\n\t{identity}\n\t+\n\t-1\n')
    return result


def registered_jobs():
    design = skills.load_design()
    for row in design['jobs']:
        token = skills.label(skills.meta(skills.read(skills.SCRIPT / row['path'])), 'job').strip('[]')
        stem = Path(row['path']).stem
        listing = skills.SCRIPT / 'skill' / (stem + 'skill.lst')
        if not listing.exists():
            listing = skills.SCRIPT / 'skill' / (stem + '.lst')
        yield token, skills.registry(listing, 'skl')


def event_pairs(pairs, tag):
    body = ''.join(f'\t`{token}`\n\t{identity}\n' for token, identity in sorted(set(pairs)))
    return f'[{tag}]\n' + body + f'[/{tag}]\n'


def awakening():
    engine = Engine()
    pairs = {(row['token'], row['id']) for row in engine.rows if row['awakening_stage'] > 0}
    pairs.update((row['token'], row['id']) for row in engine.legacy if row['level'] in (50, 85, 100))
    return event_pairs(pairs, 'event use skill')


def normal_hit():
    # Basic skill IDs are shared by ordinary, dash and jump attacks; the
    # native source-aware attack state selects the ordinary attack itself.
    return '[attack success]\n\t1\n[my attack state]\n\tattack\n'


def cube_skill():
    class Primary:
        context_path = ()
    pairs = []
    for token, rows in registered_jobs():
        for identity, path in rows:
            text = (skills.SCRIPT / 'skill' / path).read_text(encoding='utf-8-sig')
            if scale_cube_mp.cube_cost(Primary(), skill_mp.parse_fields(text)):
                pairs.append((token, identity))
    return event_pairs(pairs, 'event use skill')


def always(*stats):
    condition = time(500) + '[stat change]\n\thp\n\t>\n\t%\n\t0\n'
    return block(condition, '[equipment duration]\n\t0\n' + ''.join(stat(*row) for row in stats))


def maintain(identity):
    return block(time(200) + cond(('not my appendage', identity)), apd(identity))


def equipment(key):
    rel = FILES[key]
    source = (ROOT / 'script' / rel).read_text(encoding='utf-8-sig').replace('\r\n', '\n')
    head, separator, _ = source.partition('[if]\n')
    if not separator:
        raise ValueError('Equipment effect boundary is missing: ' + str(rel))
    text = TEXT[key] if key == 'earring' else TEXT[key].replace('层太阳之力', COMMON, 1)
    head = re.sub(r'(?ms)^\[(?:basic explain|detail explain)\]\n.*?(?=^\[[^\n]+\])',
                  lambda match: match.group(0).split('\n', 1)[0] + '\n\t`' + text + '`\n', head)
    head = re.sub(r'(?ms)^\[buff (?:basic|detail) explain\]\n.*?(?=^\[[^\n]+\])', '', head)
    for field in ('physical attack', 'magical attack', 'physical defense', 'magical defense'):
        pattern = r'(?m)^\[' + field + r'\]\n\s*[^\n]+\n'
        value = f'[{field}]\n\t34\n'
        head, found = re.subn(pattern, value, head, count=1)
        if not found:
            head = head.replace('[price]\n', value + '[price]\n', 1)
    base_fields = (('physical critical hit', 5), ('magical critical hit', 5)) if key == 'shoulder' else ()
    if key == 'neck':
        base_fields = (('all elemental attack', 20),)
    for field, amount in base_fields:
        pattern = r'(?m)^\[' + field + r'\]\n\s*[^\n]+\n'
        value = f'[{field}]\n\t{amount}\n'
        head, found = re.subn(pattern, value, head, count=1)
        if not found:
            head = head.replace('[price]\n', value + '[price]\n', 1)
    out = head + stack_manager()
    if key in PULSES:
        out += pulse_manager(PULSES[key])
    if key == 'coat':
        out += maintain(SKILL_COAT)
        out += block('[attack success]\n\t1\n', queue(PULSES[key], chance=15))
        out += block('[attack success]\n\t1\n[cooltime]\n\t20000\n', apd(SHIELD, 5000))
    elif key == 'pants':
        out += always(('add increase damage', '%', 10))
        trigger = '[set my state]\n\t1\n[my state]\n\tdash\n[cooltime]\n\t500\n'
        out += block(trigger, queue(PULSES[key], 2) + apd(DASH_SPEED, 5000))
    elif key == 'shoulder':
        out += always(('add increase critical damage', '%', 10))
        out += block('[hit]\n\t1\n', queue(PULSES[key], 3))
        out += block('[hit]\n\t1\n[cooltime]\n\t5000\n',
                     '[duration]\n\t2000\n[active status]\n\thold\n\t115\n', 'all enemy', 300)
    elif key == 'belt':
        out += always(*[(name, '%', 10) for name in ('equipment physical attack', 'equipment magical attack', 'separate attack')])
        out += block(awakening(), queue(PULSES[key], 5))
        out += block(time(1000) + '[stat change]\n\thp\n\t<\n\t%\n\t50\n',
                     '[equipment duration]\n\t0\n[restore]\n\thp\n\t%\n\t1\t0\n')
    elif key == 'shoe':
        out += always(('add absolute damage', '%', 10))
        out += block('[attack success]\n\t1\n[my state]\n\tdash attack\n', queue(PULSES[key], 2))
    elif key == 'neck':
        out += maintain(SKILL_NECK)
        out += block('[event use skill]\n\tcommon\n\t-1\n[/event use skill]\n', queue(PULSES[key], chance=5))
    elif key == 'wrist':
        out += block(time(), '[equipment duration]\n\t500\n[unique increase damage]\n\t0\n\t%\n\t10\n')
        hit = normal_hit()
        out += block(hit, queue(PULSES[key], chance=15))
        out += block(hit, apd(SLOW, 3000), 'enemy')
    elif key == 'ring':
        out += always(('all attack bonus rate', '%', 10))
        for condition in ('counter', 'back attack'):
            trigger = (f'[attack success]\n\t1\n[attack condition]\n\t`{condition}`\n' +
                       cond(('not my appendage', RING_LATCH)))
            out += block(trigger, queue(PULSES[key], 3) + apd(RING_CRIT, 5000) + apd(RING_LATCH, 100))
    elif key == 'support':
        out += always(*[(name, '%', 10) for name in ('equipment physical attack', 'equipment magical attack', 'separate attack')])
        out += block('[after attack]\n\t1\n[combo]\n\t2000000020\n', queue(PULSES[key], 2))
        out += block('[after attack]\n\t1\n[combo]\n\t2000000100\n[cooltime]\n\t15000\n', apd(SUPPORT_ARMOR, 5000))
    elif key == 'stone':
        out += maintain(SKILL_STONE)
        out += always(('equipment physical defense', '%', 20), ('equipment magical defense', '%', 20))
        out += block(cube_skill(), queue(PULSES[key], 2))
    else:
        out += block(time(200), '[equipment duration]\n\t500\n[add absolute damage buff]\n\t0\n\tfire\n\t%\n\t8\n')
    randoms = re.findall(r'(?m)^\[create random option\]\n[^\n]*\n', source)
    if len(randoms) != 3:
        raise ValueError('Expected three existing random option slots: ' + str(rel))
    out += ''.join(randoms)
    path = OUT / rel
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(out, encoding='utf8', newline='\n')


def piece(count, body, description):
    return (f'[piece set ability]\n\t{count}\n' + body +
            '[parameter basic explain]\n\t`' + description + '`\n' +
            '[parameter detail explain]\n\t`' + description + '`\n[/piece set ability]\n')


def set_item():
    two = block(time(), apd(SET2, 600))
    four = block(time(), apd(SET4, 600))
    six = block(time(), apd(SET6, 600))
    for count in range(1, 21):
        exact = cond(('my appendage', STACK_TIMER)) + count_condition(STACK, '=', count)
        two += block(time(200) + exact, '[equipment duration]\n\t0\n' +
                     stat('hp max', '%', count * 5) + stat('mp max', '%', count * 5))
        four += block(time(200) + exact, '[equipment duration]\n\t0\n' +
                      stat('physical damage reduce percent', '%', count * 3) +
                      stat('magical damage reduce percent', '%', count * 3))
        if count >= 10:
            six += block(time(200) + exact, apd(SET_ARMOR, 500))
    six += block(time(200) + cond(('my appendage', STACK_TIMER)) + count_condition(STACK, '=', 20),
                 '[equipment duration]\n\t500\n[add absolute damage buff]\n\t0\n\tfire\n\t%\n\t20\n')
    texts = {
        2: '太阳之力可叠加层数上限+2\\n每层太阳之力还会使你的最大HP与最大MP提升5%%',
        4: '太阳之力可叠加层数上限+3\\n每层太阳之力还会使你受到的伤害减少3%%',
        6: '太阳之力可叠加层数上限+5\\n太阳之力为10层以上期间，进入霸体状态\\n太阳之力为20层时，攻击时附加20%%的火属性伤害',
    }
    rel = Path('equipment/character/partset5/partset5_Kdnf/16055_set_item_Kdnf.equ')
    path = OUT / rel
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text('#PVF_File\n' + piece(2, two, texts[2]) + piece(4, four, texts[4]) + piece(6, six, texts[6]),
                    encoding='utf8', newline='\n')


def prepare():
    for key in FILES:
        equipment(key)
    set_item()
    print('Prepared 11 legendary equipment definitions and the 2/4/6 set definitions.')


if __name__ == '__main__':
    prepare()
