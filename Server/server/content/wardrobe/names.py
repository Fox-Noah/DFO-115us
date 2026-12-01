"""清洁新衣架商品名；保留source原文，不修改源包或equ。"""
import collections
import json
import re
from pathlib import Path

HERE = Path(__file__).parent
LABELS = json.loads((HERE / 'job_labels.json').read_text(encoding='utf-8'))
TERMS = json.loads((HERE / 'name_terms.json').read_text(encoding='utf-8'))
_patterns = sorted(TERMS, key=len, reverse=True)
_rx = re.compile('|'.join(r'(?<![A-Za-z])' + re.escape(k) + r'(?![A-Za-z])' for k in _patterns), re.I)
_lower = {k.lower():v for k,v in TERMS.items()}
def translate(s):
    s = _rx.sub(lambda m: _lower[m.group().lower()], s)
    return re.sub(r'(?<=[\u4e00-\u9fff]) (?=[\u4e00-\u9fff])', '', s)

JOB_NAMES = {
    'swordman': '男鬼剑士', 'demonic swordman': '黑暗武士', 'at swordman': '女鬼剑士',
    'fighter': '女格斗家', 'at fighter': '男格斗家', 'gunner': '男神枪手',
    'at gunner': '女神枪手', 'mage': '女魔法师', 'creator mage': '缔造者',
    'at mage': '男魔法师', 'priest': '男圣职者', 'at priest': '女圣职者',
    'thief': '暗夜使者', 'knight': '守护者', 'demonic lancer': '魔枪士',
    'gun blader': '枪剑士', 'archer': '弓箭手', 'creator': '缔造者',
}
WORDS = {
    '트래블러 진 각성의 서': '聆风·旅人新觉醒者', '진 각성의 서': '新觉醒者',
    '진 트래블러의 서': '聆风·旅人', '전직의 서': '转职之书',
    '트래블러 출시 기념': '旅人登场纪念',
    '아바타 풀세트 선택 상자': '装扮套装', '아바타 풀세트 상자': '装扮套装',
    '아바타 콤보 상자': '装扮组合套装', '아바타 상자': '装扮套装',
    '럭셔리 웨딩 패키지': '豪华婚礼礼包', '기간제': '',
    '아라드 패스': '阿拉德战令', '던린이 패키지': '新手冒险家礼包',
    '실버': '银色', '골드': '金色',
    '2023 DNF Artbook! 스페셜 아바타 풀세트 상자': '2023DNF艺术设定集特别装扮套装',
    'Hot Debut! 아처 출시 기념 아바타 상자': '弓箭手初登场纪念装扮套装',
    '검은 토끼의 행복 아바타 상자': '黑兔的幸福装扮套装',
    '럭셔리 웨딩 아바타 풀세트 상자': '豪华婚礼装扮套装',
    '테스트 아바타 상자': '经典装扮套装',
    'Neo之书：Vigilante': '聆风·妖护使', 'Neo：Hunter': '聆风·猎人',
    'The Neo：Awakened Ones': '新觉醒者', 'Neo：觉醒者': '新觉醒者',
    'Noblesse Oblige': '贵族风范', 'Bunny Bunny': '兔兔',
    'Warehouse Hidden': '衣橱秘藏', 'Compensation': '补偿版', 'Coliseum': '竞技场',
    'Kingdoms': '国', 'Arthurian': '亚瑟王', 'Novice': '新手', 'Yaksha': '夜叉',
    'Lite': '精简版', 'Look': '外观版', 'DFO': 'DNF', 'The Awakened Ones': '觉醒者',
    'Re：ZERO': 'Re：从零开始的异世界生活', 'Re:ZERO': 'Re：从零开始的异世界生活',
    '阿凡达': '装扮', '化身': '装扮', '时装': '装扮', '套餐': '礼包', '盒子': '礼盒',
    '阿拉德高贵装扮': '阿拉德贵族装扮',
    'Rakaran': '夜见罗刹', 'Golgolion': '哥尔哥利恩', 'New': '新款',
    'Lightless': '暗影', 'Net咖啡馆': '网咖', 'Meadow': '草原',
    'Fantasy': '梦幻', 'Cosplay': '角色扮演', 'EVENT': '活动', 'Event': '活动',
    'Artbook': '艺术设定集', 'Neo': '新觉醒者', 'Reward': '奖励', 'Hills': '希尔斯',
    'Underwear': '内衣', 'Kai': '改', 'Unit': '单兵', 'Arabia': '阿拉伯',
    'Petit': '迷你', 'Egene': '艾格尼', 'cobeet': '装扮', 'cocointment': '装扮', 'coco': '装扮',
    'Mage': '魔法师', 'Admiral': '海军提督', 'sound': '青春', 'Land': '之境',
    'Mishmash Bonanza': '百变狂欢', 'Rental': '租赁', 'Ex Stream Tourney': '直播锦标赛',
    'Sox': '圣诞袜', 'tradable': '可交易', 'Jumping': '飞跃', 'Support': '助力',
    'Level': '等级', 'Achievement': '成就', 'Roxy': '洛希', 'Server': '服务器',
    'Hunter': '猎人', 'Vigilante': '妖护使', 'Dodocone': '多多康', 'Gwigwibar': '格威巴',
    'Test': '经典', 'Animal': '动物', 'limited': '限定', 'White Cloud Watchman': '白云守望者',
    'Welcome': '欢迎', 'Hot Debut': '初登场',
    'Chaos Lucifer': '混沌路西法', 'Lucifer': '路西法', 'Drowsy': '困倦',
    'Drain': '下水道', 'Experimental': '实验', 'Field': '田野',
    'Kariya Matou': '间桐雁夜', 'Noble': '高贵', 'Safari': '动物乐园',
    'Flamingo': '火烈鸟', 'Tiger': '老虎', 'Rabbit': '兔子',
    'Black': '黑色', 'Sable': '貂', 'Zebra': '斑马', 'Sophia': '索菲娅', 'Ri': '莉', 'Top': '上衣',
}
BAD_AWAKENED = {
    '豪华大师': '剑圣', '灵魂死神': '弑魂', '地狱使者': '狱血魔神', '沉默眼': '大暗黑天',
    '炽热花': '百花缭乱', '冠军': '武神', '地狱猫': '毒王', '苦行僧': '暴风眼',
    '光辉狮子': '狂虎帝', '龙拳': '武极', '主宰': '风林火山',
    '亡命之徒': '枪神', '破拆球': '狂暴者', '机械师': '机械战神', '将军': '大将军',
    '血域': '沾血蔷薇', '爆破专家': '重炮掌控者', '金属之心': '机械之心', '女武神': '战争女神',
    '大法师': '大魔导师', '月公主': '月之女皇', '贝拉特里克斯': '贝亚娜斗神', '恶作剧者': '魔术师',
    '术士': '魔皇', '地狱冻结者': '冰冻之心', '暴风雨': '御风者', '追血者': '血狱伯爵', '异端': '虚空行者',
    '圣骑士': '天启者', '圣殿骑士': '神之手', '亥伯龙': '龙斗士', '末日守护者': '末日审判者',
    '银月亮': '银月', '亵渎者': '灵魂收割者', '伊豆纳比': '毕方之炎', '噩梦': '梦魇',
    '贵族': '剑宗', '暗女皇': '暗帝', '灭魔': '剑魔', '决斗者': '剑豪',
    '和事佬': '星辰之光', '恶魔女王': '黑魔后', '大天使': '曙光', '勇敢的心': '龙皇',
    '复生者': '战魂', '阿巴顿': '狂怒恶鬼', '利维坦': '征服之魂',
    '传道者': '福音传道者', '地狱风筝': '神焰处刑官', '神谕': '神女', '罪预言者': '断罪者',
    '执法者': '绝命谍影', '外卡': '战场王牌', '核心大师': '源力掌控者', '大老板': '统御者',
}


def clean_name(outfit):
    raw = outfit.get('source_name', outfit['name'])
    name = raw
    for old, new in sorted(WORDS.items(), key=lambda p: len(p[0]), reverse=True):
        name = name.replace(old, new)
    # 官方英文职业先精确替换，避免其它通用词将职业名拆坏。
    for old, new in sorted(LABELS.items(), key=lambda p: len(p[0]), reverse=True):
        name = re.sub(r'(?<![A-Za-z])' + re.escape(old) + r'(?![A-Za-z])', new, name)
    name = translate(name)
    for old, new in sorted(WORDS.items(), key=lambda p: len(p[0]), reverse=True):
        name = name.replace(old, new)
    name = name.replace('《觉醒者》（The 觉醒者）', '觉醒者').replace('《觉醒者》（觉醒者）', '觉醒者')
    name = name.replace('（看）', '（外观版）').replace('（看看）', '（外观版）').replace('（查看）', '（外观版）')
    name = name.replace('回复：零', 'Re：从零开始的异世界生活')
    name = name.replace('The 新觉醒者', '新觉醒者')
    if '觉醒者' in name:
        for old, new in BAD_AWAKENED.items():
            name = re.sub(r'(?<=[\[【])' + re.escape(old) + r'(?=[\]】])', new, name)
        if 'at fighter' in outfit['common_jobs']:
            name = name.replace('[狂暴者]', '[千手罗汉]')
    name = name.replace('动物乐园 Friends', '动物朋友').replace('Safari Friends', '动物朋友')
    name = name.replace('[重新运行]', '').replace('（网络商店）', '').replace('外观版', '')
    name = name.replace('[阿拉德通行证]', '[阿拉德战令]')
    name = name.replace('时装的', '').replace('装扮的进行曲礼盒', '3月精选装扮礼盒')
    name = re.sub(r'装扮的(\d+月|五月|四月|六月|七月|十月|十一月|十二月|一月)礼盒', r'\1精选装扮礼盒', name)
    name = name.replace('屠戮者', '鬼剑士').replace('女斗士', '女格斗家').replace('男斗士', '男格斗家')
    name = name.replace('男性斗士', '男格斗家').replace('女牧师', '女圣职者').replace('男牧师', '男圣职者')
    name = name.replace('女法师', '女魔法师').replace('男法师', '男魔法师')
    name = name.replace('恶魔般枪士', '魔枪士').replace('创作者', '缔造者')
    name = re.sub(r'[\[【](?:活动|新款|LT|网咖)[\]】]', '', name)
    name = re.sub(r'[（(](?:M|F|S|P|G|T|FG|MF)[）)]', '', name)
    name = re.sub(r'[（(][A-F]\s*-\s*[A-F](?:型)?[）)]', '', name)
    name = re.sub(r'(\d+)th', r'第\1期', name)
    name = re.sub(r'(?<![A-Za-z])III(?![A-Za-z])', 'Ⅲ', name)
    name = re.sub(r'(?<![A-Za-z])II(?![A-Za-z])', 'Ⅱ', name)
    name = re.sub(r'(?<![A-Za-z])I(?![A-Za-z])', 'Ⅰ', name)
    name = name.replace('Lv', '级')
    name = re.sub(r'（总共\d+小时）', '', name)
    name = name.replace('限期一天', '').replace('临时', '').replace('租赁', '')
    name = name.replace('不可交易的', '').replace('不可交易', '').replace('可交易', '')
    # 商城重构后不存在Lite/Look/交易/补偿版的区别：款式与职业才是选购维度。
    name = re.sub(r'[（(](?:精简版|外观版|看|不可交易|无法交易|可交易|补偿版)[）)]', '', name)
    name = name.replace('[不可交易]', '').replace('[可交易]', '')
    name = name.replace('（精简版）', '').replace('（外观版）', '')
    name = re.sub(r'[（(]\s*\d+\s*天[）)]', '', name)
    name = re.sub(r'(?<![A-Za-z])([A-F])(?![A-Za-z款])', r'\1款', name)
    name = name.replace('\\', '').replace("'", '').replace('()', '').replace('（）', '')
    # 韩文原文里的括号为职业标签，职业由已核实equ jobs在下方统一补足。
    name = re.sub(r'[\[【][^\]】]*[가-힣][^\]】]*[\]】]', '', name)
    name = re.sub(r'[\[【](?:M|기간제)[\]】]', '', name)
    name = name.replace('随机', '').replace('自选礼盒', '套装').replace('选择盒', '套装')
    name = name.replace('全套礼盒', '套装').replace('全套盒', '套装').replace('套装套装', '套装')
    name = re.sub(r'\s+', ' ', name).strip()
    # 真实装备的可用职业作为显示依据，消除源包标题里的男女性别机翻。
    jobs = '/'.join(JOB_NAMES.get(j, j) for j in outfit['common_jobs'])
    name = re.sub(r'\[(?:男鬼剑士/黑暗武士|黑暗武士/男鬼剑士|男鬼剑士|女鬼剑士|女格斗家|男格斗家|女神枪手|男神枪手|女枪手|男枪手|女魔法师/缔造者|女魔法师|男魔法师|男圣职者|女圣职者|圣职者|暗夜使者|守护者|骑士|魔枪士|枪剑士|弓箭手)\]', '', name)
    name = re.sub(r'\s*（选项[\d-]+）$', '', name)
    if jobs:
        name += '[' + jobs + ']'
    return name


def assign_names(manifest, equips):
    equips = {str(k):v for k,v in equips.items()}
    mapping, residual = {}, []
    for o in manifest:
        def specificity(source):
            name = source.get('name') or ''
            return (20 * (source.get('sku') is not None)
                    + 15 * bool(re.search(r'(?<![a-z])[A-F](?:款|型|\s*\[|\s*（|\s*\()', name))
                    + 4 * (source.get('source') == 'root_cs_display_only')
                    + 3 * bool(re.search(r'[\[【].+[\]】]', name))
                    - 15 * bool(re.search('自选|选择|随机|全职业|选项', name)))
        preferred = max(o['sources'], key=specificity)
        o['preferred_source'] = preferred
        o['source_name'] = preferred.get('name') or o.get('name') or '装扮套装'
        o['name'] = clean_name(o)
        if not re.search('[A-F]款', o['name']):
            variants = set()
            for tid in o['original_avatar_ids']:
                part_name = equips[str(tid)].get('name') or ''
                variants.update(re.findall(r'[\[（(【]\s*(?:Type |类型)?([A-F])\s*(?:型|款)?[\]）)】]', part_name, re.I))
            if len(variants) == 1:
                letter = next(iter(variants)).upper()
                o['name'] = re.sub(r'(\[[^\]]+\])$', letter + r'款\1', o['name'])
        mapping[o['source_name']] = o['name']
        stripped = re.sub(r'DNF|SNK|NPC|EX|Re(?=[:：])|[A-F](?=款)', '', o['name'])
        if re.search('[A-Za-z]{2,}|[가-힣]|阿凡达|化身|套餐', stripped):
            residual.append({'outfit_id': o['outfit_id'], 'name': o['name'], 'old': o['source_name']})
    return mapping, residual



def polish_names(manifest, equips, script_root):
    """Replace unusable source captions with the actual main visual's variation identity."""
    script_root=Path(script_root)
    changes=[]
    ordinal_keys={}
    for item in manifest:
        marker=item.get('name_identity_evidence')
        if marker and not marker.get('variation'):
            ordinal_keys.setdefault(tuple(item['common_jobs']),set()).add(marker['id'])
    ordinals={tuple(job.split('/')):{int(k):v for k,v in values.items()} for job,values in json.loads((HERE/'style_ordinals.json').read_text(encoding='utf-8')).items()}
    translations={'皇家通行证':'阿拉德皇家战令','临装扮扮':'装扮',
                  '森林守护者看装扮':'森林守护者装扮','元素英雄看装扮':'元素英雄装扮',
                  '奥林匹斯传说看装扮':'奥林匹斯传说装扮','远东浪漫':'远东风情',
                  '使徒转世':'使徒轮回','DNF入门软件包':'新手冒险家套装',
                  '阿拉德探险记第':'阿拉德战令第'}
    bad=re.compile(r'测试|测验|基金|装扮金|装扮银|[?？]{2,}|软件包|角色团队|设置框|晋级书|全套胸部|操作用|设置用|奖励用|示例|未知|样本')
    for o in manifest:
        before=o['name']; name=before
        for old,new in translations.items():name=name.replace(old,new)
        name=name.replace('（网上商店）','').replace('（网络商店）','').replace('（外观）','')
        name=name.replace('看看装扮','装扮').replace('看装扮','装扮')
        name=name.replace('【】','').replace('临装扮扮','装扮')
        stem=re.sub(r'[A-F]款|\[[^\]]*\]','',name).strip()
        generic=not stem or stem in ('装扮套装','装扮礼盒','套装','礼盒','经典装扮套装','全套装扮','经典')
        if bad.search(name) or generic or '款号' in name:
            parts=[equips.get(i) or equips[str(i)] for i in o['original_avatar_ids']]
            visible=[e for e in parts if e.get('slot') in ('coat','hat','hair','pants','shoes','breast','waist','face') and not e.get('clear_avatar')]
            chosen=min(visible or parts,key=lambda e:({'coat':0,'pants':1,'hat':2,'hair':3}.get(e.get('slot'),4),e['id']))
            variation=chosen.get('variation')
            if variation is None:
                text=(script_root/chosen['path']).read_text(encoding='utf-8-sig')
                match=re.search(r'\[variation\]\s*(-?\d+)\s+(-?\d+)',text)
                variation=[int(x) for x in match.groups()] if match else []
                chosen['variation']=variation
            if len(variation)<2:
                job_ordinals=ordinals.setdefault(tuple(o['common_jobs']),{})
                if chosen['id'] not in job_ordinals:job_ordinals[chosen['id']]=max(job_ordinals.values(),default=0)+1
            label=f'经典装扮·款式{variation[0]}·色号{variation[1]}' if len(variation)>=2 else f'经典装扮·特别{ordinals[tuple(o["common_jobs"])][chosen["id"]]}款'
            letters=re.findall('[A-F]款',name)
            if len(set(letters))==1:label+=letters[0]
            jobs='/'.join(JOB_NAMES.get(j,j) for j in o['common_jobs'])
            name=label+'['+jobs+']'
            o['name_identity_evidence']={'kind':'native_main_piece_variation','id':chosen['id'],'path':chosen['path'],'variation':variation}
        o['name']=re.sub(r'\s+',' ',name).strip()
        if o['name']!=before:changes.append({'outfit_id':o['outfit_id'],'before':before,'after':o['name'],'source_name':o.get('source_name'),'evidence':o.get('name_identity_evidence')})
    return changes


def apply_accepted_names(manifest):
    """Use reviewed Chinese aliases after an outfit has independently passed native source proof."""
    aliases=json.loads((HERE/'accepted_name_overrides.json').read_text(encoding='utf-8'))
    for o in manifest:
        if o['key'] in aliases:
            o['name']=aliases[o['key']]


def name_residual(manifest):
    rows=[]
    for o in manifest:
        text=re.sub(r'DNF|SNK|NPC|EX|Re(?=[:：])|[A-F](?=款)','',o['name'])
        if re.search('[A-Za-z]{2,}|[가-힣]|阿凡达|化身|套餐',text):
            rows.append({'outfit_id':o['outfit_id'],'name':o['name']})
    return rows

def main():
    import argparse
    parser = argparse.ArgumentParser(description='Apply wardrobe names to a derived native outfit manifest.')
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--script-root', type=Path, required=True)
    args = parser.parse_args()
    manifest = json.loads((args.output / 'outfit_manifest.json').read_text(encoding='utf-8'))
    equips = json.loads((args.output / 'equipment_nodes.json').read_text(encoding='utf-8'))
    assign_names(manifest, equips)
    polish_names(manifest, equips, args.script_root)
    apply_accepted_names(manifest)
    residual = name_residual(manifest)
    (args.output / 'outfit_manifest.json').write_text(json.dumps(manifest, ensure_ascii=False, separators=(',', ':'))+'\n', encoding='utf-8')
    (args.output / 'wardrobe_name_residual.json').write_text(json.dumps(residual, ensure_ascii=False, indent=2)+'\n', encoding='utf-8')
    print('outfits', len(manifest), 'residual', len(residual))

if __name__ == '__main__':
    main()
