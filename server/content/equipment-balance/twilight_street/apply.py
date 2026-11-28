from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[5]
STONE = 'equipment/character/common/magicstone/100352911.equ'
SUPPORT = 'equipment/character/common/support/100344644.equ'
EARRING = 'equipment/character/common/earring/100390015.equ'
SET = 'equipment/character/partset2/set_item_12614.equ'
REGISTRY = 'list/appendage.lst'
FIRST_STRENGTH = 963370
RECOVERY = 963376
PURSUIT = 963377
STONE_TEXT = '技能MP消耗量 +25%%\\n技能攻击力 +20%%'
SUPPORT_TEXT = '学习消耗1点SP的技能等级 +1\\n技能命中敌人时，恢复最大MP的5%%（冷却时间10秒）'
EARRING_TEXT = '每有1个主动技能处于冷却中，所有属性强化 +5（最多 +30）'
SET_TEXT = '处于冷却中的主动技能达到6个以上期间，技能冷却时间恢复速度 +15%%，攻击时附加24%%的伤害'
JOBS = ('swordman', 'fighter', 'gunner', 'mage', 'priest', 'at gunner', 'thief',
        'at fighter', 'at mage', 'demonic swordman', 'creator mage', 'at swordman',
        'knight', 'demonic lancer', 'at priest', 'gun blader', 'archer')
SUPPORT_HEAL = ('[if]\n[attack success]\n\t1\n[my attack skill]\n' +
                ''.join('\t' + job + '\n\t-2\n' for job in JOBS) +
                '[/my attack skill]\n[cooltime]\n\t10000\n[/if]\n'
                '[then]\n[target]\n\tmyself\n\t-1\n[equipment duration]\n\t0\n'
                '[restore]\n\tmp\n\t%\n\t5\t0\n[/then]\n')
SUPPORT_SELECTION = '''[all skill item container]
[all skill item]
[item growtype]
\t[all]
\t0
[skill apply condition]
[skill group]
\t[all]
[lower bound level]
\t1001
[upper bound level]
\t1001
[value]
\t1
[/skill apply condition]
[skill phase]
\t[all]
[is skill explain by manual]
\ttrue
[/all skill item]
[/all skill item container]
'''
STONE_EFFECTS = '''[if]
[time]
\t500\t1\t0
[/if]
[then]
[target]
\tmyself
\t-1
[equipment duration]
\t0
[stat by condition]
\tskill mp cost rate
\t%
\t25
[/then]
[if]
[time]
\t500\t1\t0
[/if]
[then]
[target]
\tmyself
\t-1
[equipment duration]
\t0
[stat by condition]
\tskill attack bonus rate
\t%
\t20
[/then]
'''


def conditional_appendage(identity, minimum):
    def block(comparison, presence, action):
        return ('[if]\n[time]\n\t1\t1\t0\n[check count of cooltime skill]\n\t' + comparison +
                '\n\t' + str(minimum) + '\n\t-1\n[' + presence + ']\n\t' + str(identity) +
                '\n[/if]\n[then]\n[target]\n\tmyself\n\t-1\n[equipment duration]\n\t0\n[' +
                action + ']\n\t' + str(identity) + '\n[/then]\n')
    return block('>=', 'not my appendage', 'appendage') + block('<', 'my appendage', 'remove appendage')


def status_payload():
    return ('#PVF_File\n[type]\n\tchange status\n[duration]\n\t0\n[buff]\n\t0\n'
            '[max overlap]\n\t1\n[create limit count]\n\t1\n[renewal appendage]\n\t1\n'
            '[string data]\n\t`fire attack`\n\t`water attack`\n\t`light attack`\n\t`dark attack`\n[/string data]\n'
            '[int data]\n\t0\t0\t0\t0\n[/int data]\n[float data]\n\t5.0\t5.0\t5.0\t5.0\n[/float data]\n')


def recovery_payload():
    return ('#PVF_File\n[type]\n\tskill data up\n[duration]\n\t0\n[buff]\n\t0\n'
            '[max overlap]\n\t1\n[create limit count]\n\t1\n[renewal appendage]\n\t1\n'
            '[string data]\n\t[all]\n\t`-1`\n\t[all]\n\t[cooltime recovery]\n\t`0`\n\t+\n\t`15`\n[/string data]\n'
            '[int data]\n\t-1\t-1\t1\n[/int data]\n[float data]\n[/float data]\n')


def pursuit_payload():
    return ('#PVF_File\n[type]\n\tadd absolute damage\n[duration]\n\t0\n[buff]\n\t0\n'
            '[max overlap]\n\t1\n[create limit count]\n\t1\n[renewal appendage]\n\t1\n'
            '[int data]\n\t1\n[/int data]\n[float data]\n\t24.0\n[/float data]\n')


def write_existing(path, text, raw):
    newline = '\r\n' if b'\r\n' in raw else '\n'
    prefix = b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b''
    path.write_bytes(prefix + text.replace('\n', newline).encode('utf-8'))


def remember(work, relative, raw):
    before = work / 'before' / relative
    before.parent.mkdir(parents=True, exist_ok=True)
    if not before.exists():
        before.write_bytes(raw)


def apply(root, work):
    path = root / 'script' / STONE
    raw = path.read_bytes()
    source = raw.decode('utf-8-sig').replace('\r\n', '\n')
    work.mkdir(parents=True, exist_ok=True)
    before = work / 'before' / STONE
    before.parent.mkdir(parents=True, exist_ok=True)
    if not before.exists():
        before.write_bytes(raw)
    for name in ('basic explain', 'detail explain'):
        source = re.sub(r'(?m)^\[' + name + r'\]\n\s*`[^`]*`\n',
                        lambda _: '[' + name + ']\n\t`' + STONE_TEXT + '`\n', source, count=1)
    original_stone = r'\[if\]\n\[time\]\n[ \t]*30000\s+1\s+500\n.*?^\[/then\]\n'
    generated_stone = (r'\[if\]\n\[time\]\n[ \t]*500\s+1\s+0\n\[/if\]\n\[then\]\n'
        r'\[target\]\n[ \t]*myself\s+-1\n\[equipment duration\]\n[ \t]*0\n'
        r'\[stat by condition\]\n[ \t]*skill mp cost rate\s+%\s+[\d.]+\n\[/then\]\n'
        r'\[if\]\n\[time\]\n[ \t]*500\s+1\s+0\n\[/if\]\n\[then\]\n'
        r'\[target\]\n[ \t]*myself\s+-1\n\[equipment duration\]\n[ \t]*0\n'
        r'\[stat by condition\]\n[ \t]*skill attack bonus rate\s+%\s+[\d.]+\n\[/then\]\n')
    source = re.sub(r'(?ms)^(?:' + original_stone + '|' + generated_stone + ')',
                    lambda _: STONE_EFFECTS, source, count=1)
    newline = '\r\n' if b'\r\n' in raw else '\n'
    prefix = b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b''
    path.write_bytes(prefix + source.replace('\n', newline).encode('utf-8'))
    path = root / 'script' / SUPPORT
    raw = path.read_bytes()
    source = raw.decode('utf-8-sig').replace('\r\n', '\n')
    before = work / 'before' / SUPPORT
    before.parent.mkdir(parents=True, exist_ok=True)
    if not before.exists():
        before.write_bytes(raw)
    for name in ('basic explain', 'detail explain'):
        source = re.sub(r'(?m)^\[' + name + r'\]\n\s*`[^`]*`\n',
                        lambda _: '[' + name + ']\n\t`' + SUPPORT_TEXT + '`\n', source, count=1)
    source = re.sub(r'(?ms)^\[all skill item container\]\n.*?^\[/all skill item container\]\n',
                    lambda _: SUPPORT_SELECTION, source, count=1)
    source = re.sub(r'(?ms)^\[if\]\n\[attack success\]\n[ \t]*1\n\[my attack skill\]\n'
                    r'.*?^\[/my attack skill\]\n\[cooltime\]\n[ \t]*\d+\n\[/if\]\n'
                    r'\[then\]\n\[target\]\n[ \t]*myself\s+-1\n\[equipment duration\]\n'
                    r'[ \t]*0\n\[restore\]\n[ \t]*mp\s+%\s+[\d.]+\s+0\n\[/then\]\n', '', source)
    source = source.replace('[create random option]\n', SUPPORT_HEAL + '[create random option]\n', 1)
    newline = '\r\n' if b'\r\n' in raw else '\n'
    prefix = b'\xef\xbb\xbf' if raw.startswith(b'\xef\xbb\xbf') else b''
    path.write_bytes(prefix + source.replace('\n', newline).encode('utf-8'))
    path = root / 'script' / EARRING
    raw = path.read_bytes()
    remember(work, EARRING, raw)
    source = raw.decode('utf-8-sig').replace('\r\n', '\n')
    for name in ('basic explain', 'detail explain'):
        source = re.sub(r'(?m)^\[' + name + r'\]\n\s*`[^`]*`\n',
                        lambda _: '[' + name + ']\n\t`' + EARRING_TEXT + '`\n', source, count=1)
    effects = ''.join(conditional_appendage(FIRST_STRENGTH + n - 1, n) for n in range(1, 7))
    source = re.sub(r'(?ms)^\[if\]\n\[time\]\n[ \t]*\d+\s+1\s+0\n'
                    r'\[check count of cooltime skill\]\n[ \t]*(?:>=|<)\s+\d+\s+-1\n'
                    r'\[(?:not )?my appendage\]\n[ \t]*96337[0-5]\n\[/if\]\n'
                    r'\[then\]\n\[target\]\n[ \t]*myself\s+-1\n\[equipment duration\]\n'
                    r'[ \t]*0\n\[(?:remove )?appendage\]\n[ \t]*96337[0-5]\n\[/then\]\n', '', source)
    source = source.replace('[create random option]\n', effects + '[create random option]\n', 1)
    write_existing(path, source, raw)

    path = root / 'script' / SET
    raw = path.read_bytes()
    remember(work, SET, raw)
    effects = conditional_appendage(RECOVERY, 6) + conditional_appendage(PURSUIT, 6)
    source = ('#PVF_File\n[piece set ability]\n\t3\n' + effects +
              '[parameter basic explain]\n\t`' + SET_TEXT + '`\n'
              '[parameter detail explain]\n\t`' + SET_TEXT + '`\n[/piece set ability]\n')
    write_existing(path, source, raw)

    payloads = [(FIRST_STRENGTH + n - 1, f'strength_{n}.apd', status_payload()) for n in range(1, 7)]
    payloads += [(RECOVERY, 'cooldown_recovery.apd', recovery_payload()),
                 (PURSUIT, 'additional_damage.apd', pursuit_payload())]
    path = root / 'script' / REGISTRY
    raw = path.read_bytes()
    remember(work, REGISTRY, raw)
    source = raw.decode('utf-8-sig').replace('\r\n', '\n')
    paths = [STONE, SUPPORT, EARRING, SET, REGISTRY]
    for identity, name, payload in payloads:
        relative = 'appendage/equipment/local_twilight_street/' + name
        output = root / 'script' / relative
        output.parent.mkdir(parents=True, exist_ok=True)
        output.write_text(payload, encoding='utf-8', newline='\n')
        paths.append(relative)
        if not re.search(r'(?m)^\s*' + str(identity) + r'\s*$', source):
            source += '\t' + str(identity) + '\n\tAppendage/equipment/local_twilight_street/' + name + '\n'
    write_existing(path, source, raw)
    (work / 'paths.txt').write_text(''.join(relative + '\n' for relative in paths), encoding='utf-8')
    print('Prepared', len(paths), 'PVF paths.')


if __name__ == '__main__':
    import argparse
    parser = argparse.ArgumentParser()
    parser.add_argument('--root', type=Path, default=ROOT)
    parser.add_argument('--work', type=Path, required=True)
    args = parser.parse_args()
    apply(args.root.resolve(), args.work.resolve())
