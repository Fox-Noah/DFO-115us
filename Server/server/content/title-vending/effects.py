"""Native EQU shapes used by the title collection."""
import re


def field(tag, *lines):
    return f'[{tag}]\n' + ''.join(f'\t{line}\n' for line in lines)


def quote(text):
    return chr(96) + text + chr(96)


def hook(trigger, conditions, action, cooldown=0):
    gate = field('cooltime', cooldown * 1000) if cooldown else ''
    return '[if]\n' + trigger + conditions + gate + '[/if]\n[then]\n' + action + '[/then]\n'


ATTACK = field('attack success', 1)
HIT = field('hit', 1)
SELF = field('target', 'myself', -1)
ENEMY = field('target', 'enemy', -1)
KILL = field('target death', 1)
DASH = field('set my state', 1) + field('my state', 'dash')
COUNTER = field('attack condition', 'counter')
BACK = field('attack condition', 'back attack')
STATS = {
    'move speed': '移动速度',
    'attack speed': '攻击速度',
    'cast speed': '施放速度',
    'physical attack': '力量',
    'magical attack': '智力',
    'jump power': '跳跃力',
    'fire resistance': '火属性抗性',
    'water resistance': '冰属性抗性',
    'light resistance': '光属性抗性',
    'dark resistance': '暗属性抗性',
}
ELEMENTS = {'all': '', 'fire': '火属性', 'water': '冰属性', 'light': '光属性', 'dark': '暗属性'}


def threshold(resource, op, number):
    return field('stat change', resource, op, '%', number) + '[/stat change]\n'


def effect(design):
    if design[0] == 'dual':
        first, first_text = effect(design[1])
        second, second_text = effect(design[2])
        return first + second, first_text + r'\n' + second_text
    mode, key, amount, *extra = design
    if mode == 'static':
        return field(key, amount), ''
    if mode == 'damage':
        condition = {
            'counter': COUNTER,
            'back': BACK,
            'common': field('target grade', 'real common'),
            'named': field('target grade', 'named'),
            'boss': field('target grade', 'boss'),
            'burn': field('target active status', 'burn'),
            'freeze': field('target active status', 'freeze'),
            'bleeding': field('target active status', 'bleeding'),
            'poison': field('target active status', 'poison'),
            'stun': field('target active status', 'stun'),
            'highHP': threshold('hp', '>=', 90),
            'lowHP': threshold('hp', '<', 35),
            'highMP': threshold('mp', '>=', 80),
            'lowMP': threshold('mp', '<', 25),
            '': '',
        }[key]
        intro = {
            'counter': '破招攻击时',
            'back': '背击时',
            'common': '攻击普通怪物时',
            'named': '攻击精英怪物时',
            'boss': '攻击领主怪物时',
            'burn': '攻击灼伤状态的敌人时',
            'freeze': '攻击冰冻状态的敌人时',
            'bleeding': '攻击出血状态的敌人时',
            'poison': '攻击中毒状态的敌人时',
            'stun': '攻击眩晕状态的敌人时',
            'highHP': '自身HP在90%%以上期间，攻击时',
            'lowHP': '自身HP低于35%%期间，攻击时',
            'highMP': '自身MP在80%%以上期间，攻击时',
            'lowMP': '自身MP低于25%%期间，攻击时',
            '': '攻击时',
        }[key]
        element, = extra
        action = field('add absolute damage', quote(element), quote('%'), amount)
        damage = f'附加{amount}%%{ELEMENTS[element]}伤害。'
        separator = '' if key in ('highHP', 'lowHP', 'highMP', 'lowMP') else '，'
        return hook(ATTACK, condition, action), intro + separator + damage
    if mode == 'exchange':
        # Use the native paired restore used by the resource custom options.
        # Combat hits and both resource checks are required before spending.
        cost, cooldown = extra
        cost_key, event, condition, intro = {
            'hp': ('mp', HIT, threshold('hp', '<', 50) + threshold('mp', '>=', 20),
                   '自身HP低于50%、MP在20%以上期间，被击时'),
            'mp': ('hp', ATTACK, threshold('mp', '<', 35) + threshold('hp', '>=', 50),
                   '自身MP低于35%、HP在50%以上期间，攻击时'),
        }[key]
        action = SELF + field('equipment duration', 0)
        action += field('restore', cost_key, '%', f'{-cost}\t0')
        action += field('restore', key, '%', f'{amount}\t0')
        desc = f'{intro}消耗{cost}%%的{cost_key.upper()}，恢复{amount}%%的{key.upper()}。'
        return hook(event, condition, action, cooldown), desc + f' (冷却时间{cooldown}秒)'
    if mode in ('restore', 'boost'):
        trigger, duration, cooldown = extra
        event, condition, intro = {
            'attack': (ATTACK, '', '攻击时'),
            'counter': (ATTACK, COUNTER, '破招攻击时'),
            'back': (ATTACK, BACK, '背击时'),
            'kill': (ATTACK, KILL, '消灭敌人时'),
            'hit': (HIT, '', '被击时'),
            'lowHP': (HIT, threshold('hp', '<', 35), '自身HP低于35%%期间，被击时'),
            'lowMP': (ATTACK, threshold('mp', '<', 25), '自身MP低于25%%期间，攻击时'),
            'dash': (DASH, '', '开始前冲时'),
        }[trigger]
        if mode == 'restore':
            action = SELF + field('restore', key, '%', f'{amount}\t{duration * 1000}')
            desc = f'{intro}恢复{amount}%%的{key.upper()}。'
        else:
            action = SELF + field('duration', duration * 1000) + field('stat', key, '+', amount)
            displayed = f'{amount / 10:g}%%' if key.endswith('speed') else str(amount)
            desc = f'{intro}，{STATS[key]} +{displayed}，效果持续{duration}秒。'
        return hook(event, condition, action, cooldown), desc + f' (冷却时间{cooldown}秒)'
    if mode == 'status':
        duration, cooldown = extra
        condition, intro = {
            'stun': (COUNTER, '破招攻击时'),
            'freeze': ('', '攻击时'),
            'slow': ('', '攻击时'),
            'bleeding': (BACK, '背击时'),
        }[key]
        status = {'stun': '眩晕', 'freeze': '冰冻', 'slow': '减速', 'bleeding': '出血'}[key]
        action = ENEMY + field('duration', duration * 1000) + field('probability', amount)
        action += field('active status', key, -1)
        return hook(ATTACK, condition, action, cooldown), (
            f'{intro}，有{amount}%%的几率使敌人进入{status}状态，效果持续{duration}秒。 (冷却时间{cooldown}秒)'
        )
    raise ValueError(design)


LEVEL_SUFFIX = re.compile(r'\s*\[\s*(?:(?:Lv\s*[.。]?\s*\[?\s*\d+)|(?:\d+\s*Lv))\s*\]+', re.I)


def rebuild(text, entry):
    # Recreate the declared title with the original appearance, binding and
    # equip identity. Old combat options may appear at any nesting level.
    def simple(key, required=False):
        matches = re.findall(r'(?m)^\[' + re.escape(key) + r'\]\n(?:\t[^\n]*\n)*', text)
        if required and not matches:
            raise ValueError((entry['path'], key))
        return matches[0] if matches else ''

    def block(key):
        m = re.search(r'(?ms)^\[' + re.escape(key) + r'\]\n.*?^\[/' + re.escape(key) + r'\]\n', text)
        return m[0] if m else ''

    name = simple('name', True)
    if name.count(chr(96)) == 2:
        name = LEVEL_SUFFIX.sub('', name)
    if entry.get('display'):
        name = field('name', quote(entry['display']))
    if '[title name]' not in simple('equipment type', True):
        raise ValueError(('not a title', entry['path']))
    effect_text, description = effect(entry['effect'])
    result = '#PVF_File\n' + name
    if description:
        result += field('explain', quote(description))
    result += field('flavor text', quote(entry['flavor'])) if 'flavor' in entry else simple('flavor text')
    result += simple('grade', True)
    rarity = entry.get('rarity', 2)
    if rarity not in (2, 3):
        raise ValueError((entry['path'], 'rarity', rarity))
    result += field('rarity', rarity)
    result += block('usable job')
    result += ''.join(simple(k, True) for k in ('attach type', 'minimum level', 'icon', 'equipment type'))
    result += block('icon marks')
    result += ''.join(simple(k) for k in ('move wav', 'weight', 'dictionary text', 'expiration date'))
    result += block('custom animation')
    result += '[item category]\n\tno random\n[/item category]\n'
    result += block('impossible contents')
    result += field('fame table', 'title', 1)
    return result + effect_text
