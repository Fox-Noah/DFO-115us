"""Drop-only purpose restrictions, cross-checked against source declarations."""
import re,json,unicodedata
from pathlib import Path
from functools import lru_cache

OBSOLETE_SWAP_NAME = re.compile(r'^(?:腐蚀|堕落|时空)之渊')
ACTIVITY_NAME_SUFFIX = re.compile(r'(?:\[\s*活动\s*\]|\(\s*活动\s*\)|【\s*活动\s*】|〔\s*活动\s*〕|(?:[-–—]\s*|\s+)活动)$')
ACTIVITY_DROP_EXCLUSIONS = {
    ident: group['reason']
    for group in json.loads(
        Path(__file__).with_name('activity-drop-exclusions.json').read_text('utf-8')
    )['groups']
    for ident in group['ids']
}
DEATH_SHADOW_NONLEATHER = frozenset(json.loads(
    Path(__file__).with_name('death-shadow-nonleather.json').read_text('utf-8')
)['ids'])
MATERIAL_DROP_EXCLUSIONS = {
    ident: group['key']
    for group in json.loads(Path(__file__).with_name('material-drop-exclusions.json').read_text('utf-8'))['groups']
    for ident in group['ids']
}
UNSEALED_SET_EXCLUSIONS = json.loads(
    Path(__file__).with_name('unsealed-set-exclusions.json').read_text('utf-8')
)
UNSEALED_SET_IDS = frozenset(UNSEALED_SET_EXCLUSIONS['set_ids'])
UNSEALED_EQUIPMENT_IDS = frozenset(UNSEALED_SET_EXCLUSIONS['ids'])
PURPOSE_GROUPS = {
    group['key']: group for group in json.loads(
        Path(__file__).with_name('purpose-drop-exclusions.json').read_text('utf-8')
    )['groups']
}
PURPOSE_IDS = {
    ident: group['reason']
    for group in PURPOSE_GROUPS.values() for ident in group['ids']
}
AIKEN_GROUPS = (PURPOSE_GROUPS['aiken-courage'], PURPOSE_GROUPS['aiken-equipment'])
AIKEN_SETS = frozenset(ident for group in AIKEN_GROUPS for ident in group['set_ids'])
AIKEN_NAMES = frozenset(name for group in AIKEN_GROUPS for name in group['registered_names'])


CRAFT_DROP_EXCLUSIONS = {
    ident: group['key']
    for group in json.loads(Path(__file__).with_name('craft-drop-exclusions.json').read_text('utf-8'))['groups']
    for ident in group['ids']
}


@lru_cache(maxsize=1)
def obsolete_swap_sets():
    source = Path(__file__).resolve().parents[4] / 'script/etc/equipmentpartset.etc'
    result = set()
    for body in re.findall(r'(?ms)^\[equipment part set\]\s*\n(.*?)^\[/equipment part set\]',
                           source.read_text('utf-8-sig')):
        match = re.match(r'\s*(\d+)\s+[^\n]+\n\s*`([^`]*)`', body)
        if match and OBSOLETE_SWAP_NAME.match(match[2]):
            result.add(int(match[1]))
    return result

EXCLUSIVE_WEAPONS={r['id']:r for r in json.loads((Path(__file__).parent/'exclusive-weapons.json').read_text('utf8'))['equipment']}
DEGRADED_DUPLICATES={r['id']:r for r in json.loads((Path(__file__).parent/'degraded-duplicates.json').read_text('utf8'))['equipment']}
ACTIVITY_EQUIPMENT={r['id']:r for r in json.loads((Path(__file__).parent/'activity-exclusions.json').read_text('utf8'))['equipment']}
EPIC_PURPOSE_EXCLUSIONS={r['id']:r for r in json.loads((Path(__file__).parent/'epic-purpose-exclusions.json').read_text('utf8'))['equipment']}
PROFESSION_TEMPLATE_RULES=json.loads((Path(__file__).parent/'profession-template-exclusions.json').read_text('utf8'))
PROFESSION_TEMPLATES={r['id']:r for r in PROFESSION_TEMPLATE_RULES['equipment']}
ARCHIVED_SKILL_TALISMANS={r['id']:r for r in json.loads((Path(__file__).parent/'archived-skill-talismans.json').read_text('utf8'))['equipment']}
COMBAT_EQUIPMENT_KINDS = frozenset((
    'weapon', 'coat', 'pants', 'shoulder', 'waist', 'shoes',
    'amulet', 'wrist', 'ring', 'support', 'magic stone', 'earring',
))


def canonical_profession(name):
    """Gender, elemental/build variants and whitespace retain the profession."""
    name = unicodedata.normalize('NFKC', name).strip()
    while True:
        base = re.sub(r'\s*(?:\([^()]*\)|\[[^\[\]]*\]|【[^【】]*】)\s*$', '', name).strip()
        if base == name:
            return re.sub(r'\s+', '', name)
        name = base


@lru_cache(maxsize=1)
def profession_names():
    # Preserve the authored awakening/old localization names and read the
    # registered native character names for base/new professions as well.
    names = set(PROFESSION_TEMPLATE_RULES['profession_names'])
    script = Path(__file__).resolve().parents[4] / 'script'
    registry = (script / 'list/character.lst').read_text('utf-8-sig')
    for path in re.findall(r'(?m)^\s*\d+\s*\n\s*(\S+\.chr)', registry):
        source = (script / path.lower()).read_text('utf-8-sig')
        block = re.search(r'(?ms)^\[growtype name\]\s*\n(.*?)^\[growtype name translation\]', source)
        if block:
            names.update(re.findall(r'`([^`]+)`', block[1]))
    return frozenset(canonical_profession(name) for name in names if name)


def profession_template(text):
    """Identify the requested prefix-profession class, independent of rarity.

    A hyphen alone, a job restriction alone, cosmetics or a profession-like
    substring are insufficient: require a complete known profession suffix,
    a combat equipment kind and a native restricted usable-job declaration.
    """
    name = re.search(r'(?ms)^\[name\][ \t]*\n[ \t]*`([^`]*)`', text)
    if not name:
        return None
    parts = re.fullmatch(r'(.+?)\s*[-－–—]\s*([^\-－–—]+)', name[1].strip())
    if not parts or canonical_profession(parts[2]) not in profession_names():
        return None
    kind = re.search(r'(?m)^\[equipment type\]\s*\n\s*\[([^\]]+)\]', text)
    if not kind or kind[1] not in COMBAT_EQUIPMENT_KINDS:
        return None
    usable = re.search(r'(?ms)^\[usable job\]\s*\n(.*?)^\[/usable job\]', text)
    jobs = re.findall(r'\[([^\]]+)\]', usable[1]) if usable else []
    if not jobs or any(job in ('all', 'all job', 'all jobs') for job in jobs):
        return None
    return dict(family=parts[1].strip(), profession=parts[2].strip(),
                kind=kind[1], job=' '.join('[' + job + ']' for job in jobs))

def source_restricted(text, ident=None):
    """Source-visible rules shared by collect, curate and the purge producer.

    `disjoint` is the client's dismantle enum; only its presence in the
    [impossible contents] block means the item cannot be dismantled.
    """
    if ident in CRAFT_DROP_EXCLUSIONS:
        return 'crafted-equipment:' + CRAFT_DROP_EXCLUSIONS[ident]
    if ident in PURPOSE_IDS:
        return PURPOSE_IDS[ident]
    if ident in UNSEALED_EQUIPMENT_IDS:
        return 'unsealed-set'
    part_set = re.search(r'(?m)^\[part set index\]\s*\n\s*(\d+)', text)
    if part_set and int(part_set[1]) in AIKEN_SETS:
        return 'aiken-exclusive'
    purpose_name = re.search(r'(?ms)^\[name\][ \t]*\n[ \t]*`([^`]*)`', text)
    if purpose_name and purpose_name[1] in AIKEN_NAMES:
        return 'aiken-exclusive'
    category = re.search(r'(?ms)^\[item category\]\s*\n(.*?)^\[/item category\]', text)
    if (purpose_name and re.search(r'灵斗者|初斗者|好斗者|善斗者|决斗场|竞技场', purpose_name[1])
            and category and 'colosseum equipment' in category[1]):
        return 'competition-exclusive'
    if part_set and int(part_set[1]) in UNSEALED_SET_IDS:
        return 'unsealed-set'
    if ident in DEATH_SHADOW_NONLEATHER:
        return 'death-shadow-nonleather'
    if ident in MATERIAL_DROP_EXCLUSIONS:
        return 'material-exclusion:' + MATERIAL_DROP_EXCLUSIONS[ident]
    if ident in ACTIVITY_DROP_EXCLUSIONS:
        return ACTIVITY_DROP_EXCLUSIONS[ident]
    if ident in ARCHIVED_SKILL_TALISMANS:
        return 'archived-skill-talisman'
    if ident in PROFESSION_TEMPLATES:
        return 'profession-template:'+PROFESSION_TEMPLATES[ident]['family']
    template = profession_template(text)
    if template:
        return 'profession-template:'+template['family']
    if ident in EPIC_PURPOSE_EXCLUSIONS and re.search(r'(?m)^\[rarity\]\s*\n\s*4\s*$',text):
        return 'epic-purpose:'+EPIC_PURPOSE_EXCLUSIONS[ident]['family']
    name=re.search(r'(?ms)^\[name\][ \t]*\n[ \t]*`([^`]*)`',text)
    # Only an actual empty literal is nameless. Localized references and
    # normal names containing 无名 or ??? are not placeholders.
    if name and not name[1].strip():
        return 'nameless-equipment'
    name=name[1].strip() if name else ''
    if ACTIVITY_NAME_SUFFIX.search(unicodedata.normalize('NFKC', name)):
        return 'activity-name-variant'
    if '奥德赛' in name:
        return 'odyssey-equipment'
    if name == '(不使用)':
        return 'unused-equipment'
    if (re.match(r'(?i)^(?:\[test\]|\[测试\]|【测试】)', name) or
            name == '再转移测试用装备' or name.startswith('角色组测试武器 - ')):
        return 'test-equipment'
    if '深渊之鳞' in name:
        return 'abyss-buff-switch'
    if (OBSOLETE_SWAP_NAME.match(name) or
            ('[operation hope]' in text and part_set and
             int(part_set[1]) in obsolete_swap_sets())):
        return 'obsolete-buff-switch'
    block=re.search(r'(?ms)^\[impossible contents\][ \t]*\n(.*?)^\[/impossible contents\]',text)
    if block and re.search(r'(?m)^\s*disjoint\s*$',block[1]):
        return 'impossible-dismantle'
    if '强者之路' in name:
        return 'strongleg-event'
    kind=re.search(r'(?ms)^\[equipment type\][ \t]*\n[ \t]*\[([^\]]+)\]',text)
    if name.startswith('龙跃') and kind and kind[1]=='weapon':
        return 'dragon-rise-growth'
    return ''

def ability_source_restricted(text, index, source_root, ident=None):
    """Resolve the actual imported ability, including aliases outside a pool."""
    seen=set()
    own=True
    while True:
        reason=source_restricted(text,ident)
        if reason and (own or reason in ('abyss-buff-switch', 'obsolete-buff-switch', 'archived-skill-talisman')
                       or reason.startswith('profession-template:')):
            return reason
        own=False
        imported=re.search(r'(?m)^\[import ability script\]\s*\n\s*(\d+)',text)
        if not imported:
            return ''
        ident=int(imported[1])
        if ident in seen:
            raise ValueError(('cyclic ability import',ident))
        seen.add(ident)
        path=index.get(ident)
        if not path:
            return ''
        text=(source_root/path).read_text('utf-8-sig')

def restricted_purpose(text,rarity,ident=None):
    if ident in DEGRADED_DUPLICATES:
        return 'degraded-duplicate:'+DEGRADED_DUPLICATES[ident]['family']
    if ident in ACTIVITY_EQUIPMENT:
        return 'activity-equipment:'+ACTIVITY_EQUIPMENT[ident]['family']
    if ident in EXCLUSIVE_WEAPONS:
        return 'exclusive-weapon:'+EXCLUSIVE_WEAPONS[ident]['family']
    source=source_restricted(text,ident)
    if source:
        return source
    # The channel restriction alone is not sufficient; require the source's
    # explicit player-facing purpose. Do not generalize to other channels.
    if re.search(r'\[channel type apply\]\s*75\b',text) and '只能在永恒大陆' in text:
        return 'eternal-island-only'
    # This obsolete event's +5000/+10000, reinforcement-80 keys are not normal
    # equipment. Keep definitions and Reward() paths, only deny world rolls.
    if rarity==0 and '[stat by another world event]' in text and re.search(r'强化数值\s*\*\s*\d+',text) and '强化80时激活' in text:
        return 'another-world-event-key'
    if rarity==0 and re.search(r'\[name\]\s*`收集加成 - ',text) and 'item/IconMaterial2.img' in text and '[no random]' in text and re.search(r'\[stat by condition\]\s*physical attack\s*\+\s*1000\b',text):
        return 'event-collection-bonus'
    return ''
