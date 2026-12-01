"""Curate magic-seal-only mechanisms into the growing custom-option pool."""
import json,re
from skill_catalog import ROOT,SCRIPT,read
from author import tag,passive


def merge(a):
    from gbf import attributes,growth,number,trigger
    seal=json.loads(read(ROOT/'补丁合集/magic-seal/design.json'))
    native={r['id']:r for r in seal['affixes']}
    coverage={}
    def cover(ids,families,reason):
        for i in ids:coverage[str(i)]={'name':native[i]['name'],'families':families,'reason':reason}
    def add(key,name,build,ids,category='general'):
        family='seal_'+key
        a.add(family,name,category,build,sources=[native[i]['path'] for i in ids])
        cover(ids,[family],'merged native mechanism')

    stats=('physical attack','magical attack','physical defense','magical defense')
    attacks=('equipment physical attack','equipment magical attack','separate attack')
    add('attributes','强身',lambda l:(''.join(tag(key,number(growth(10,30,l))) for key in stats),
        '力量、智力、体力、精神 +'+number(growth(10,30,l))),[15,16,17,18,79])
    add('attribute_percent','全能',lambda l:(passive(attributes(stats,growth(3,9,l))),
        '力量、智力、体力、精神 +'+number(growth(3,9,l))+'%'),[23,24,47,48,91])
    add('flat_attack','锻刃',lambda l:(passive(attributes(attacks,growth(10,30,l),'+')),
        '物理、魔法、独立攻击力 +'+number(growth(10,30,l))),[49,59,69,92])
    cover([50,68,78,93],['gbf_attack'],'same three-attack percentage channel')
    cover([41,42,94,95],['native_50217'],'existing three-speed combination')

    for e,cn,prefix,ids in [('fire','火','红莲',[240,244,98]),('water','冰','雾水',[241,245,99]),
                             ('light','光','雷霆',[243,247,128]),('dark','暗','奈落',[242,246,127])]:
        ident=a.apd('seal_element_'+e,'change weapon element',(e,),(0,2),duration=650)
        def recipe(l,e=e,cn=cn,ident=ident):
            body=trigger(tag('time','200\t1\t0'),tag('appendage',ident))
            body+=passive(attributes((e+' attack',),growth(8,24,l),'+'))
            return body,'赋予'+cn+'属性攻击\n'+cn+'属性强化 +'+number(growth(8,24,l))
        add('element_'+e,prefix+'之灵印',recipe,ids[1:])
        cover(ids[:1],['native_'+str({'fire':50039,'water':50040,'light':50041,'dark':50042}[e])],
              'existing elemental-strength flat bonus')

    for ident,code,label,name in [(129,'human','人型','人狩'),(135,'beast','野兽','兽狩'),
        (136,'plant','植物','植狩'),(137,'insect','昆虫','虫狩'),(138,'undead','不死族','冥狩'),
        (139,'devil','恶魔','魔狩'),(146,'dragon','龙族','龙狩'),(147,'spirit','精灵','灵狩')]:
        def recipe(l,code=code,label=label):
            value=growth(5,18,l)
            effect=tag('add absolute damage buff',-1,'all','%',value)
            effect+=tag('appendage control','add condition add absolute damage','string',3,'`-1`','target type',code)
            return passive(effect),'攻击'+label+'敌人时，附加'+number(value)+'%伤害'
        add('hunt_'+code,name,recipe,[ident])

    names={1:'盲蚀',2:'霜缚',3:'震荡',4:'梦魇',5:'缠锁',6:'迷乱',7:'石咒',12:'迟滞',13:'衰咒'}
    for ident,name in names.items():
        text=read(SCRIPT/native[ident]['path'])
        blocks=list(re.finditer(r'\[level\]\s+(\d+)\s*(.*?)\[/level\]',text,re.S))
        source=next(m[2] for m in reversed(blocks) if int(m[1])<=100)
        m=re.search(r'\[active status\]\s+([^\[]+)',source)
        tokens=m[1].strip().split();status=tokens[0];parameters='\t'.join(tokens[1:])
        label=native[ident]['name'].removeprefix('攻击附加')
        def recipe(l,status=status,parameters=parameters,label=label):
            chance=growth(5,15,l);duration=int(growth(1,2.5,l)*1000)
            effect=tag('duration',duration)+tag('probability',chance)+tag('active status',status,parameters)
            body=trigger(tag('cooltime',3000)+tag('attack success',1),effect,'enemy',duration)
            return body,'命中时有'+number(chance)+'%概率使敌人进入'+label+'状态，持续'+number(duration/1000)+'秒\n冷却时间 3秒'
        add('status_'+status,name,recipe,[ident])
    cover([8,9,10,11,182],['native_50104'],'existing damaging-status application family')

    proc=a.apd('seal_superarmor_hit','super armor',duration=3000)
    always=a.apd('seal_superarmor_always','super armor',duration=650)
    add('armor_hit','金身',lambda l:(trigger(tag('cooltime',15000)+tag('attack success',1),
        tag('probability',growth(5,15,l))+tag('appendage',proc),'myself',3000),
        '命中时有'+number(growth(5,15,l))+'%概率进入霸体状态，持续3秒\n冷却时间 15秒'),[148])
    add('armor_always','镇岳',lambda l:(trigger(tag('time','200\t1\t0'),tag('appendage',always))+
        passive(attributes(('equipment physical defense rate','equipment magical defense rate'),growth(4,12,l))),
        '进入霸体状态\n物理、魔法防御力 +'+number(growth(4,12,l))+'%'),[149])
    add('yellow_damage','威势',lambda l:(passive(tag('unique increase damage',0,'%',growth(8,20,l))),
        '伤害增加'+number(growth(8,20,l))+'%'),[64],'rare')
    a.add('seal_yellow_additive','战意','rare',lambda l:(
        passive(attributes(('add increase damage',),growth(4,12,l))),
        '额外伤害增加'+number(growth(4,12,l))+'%'),sources=['legacy:yellow_additive'])
    cover([66],['white'],'existing additional-damage family')
    cover([204],['critical_conflict','critical_additive'],'existing critical-damage families')
    cover([181],['power_cooldown_1_100'],'existing skill-damage family')
    cover([183],['gbf_awakening'],'existing final-damage combination')
    cover([184],['native_50281'],'existing general cooldown-reduction family')
    # A cooldown reset and a conditional extra-damage hit remain distinct.
    add('counter','破势',lambda l:(passive(tag('add absolute damage buff',-1,'all','%',growth(8,20,l))+
        tag('appendage control','add condition add absolute damage','string',3,'`-1`','attack condition','counter')),
        '破招攻击时，附加'+number(growth(8,20,l))+'%伤害'),[202])
    cover([203],['native_50194'],'existing back-attack damage family')
    assert set(coverage)=={str(r['id']) for r in seal['affixes']}
    a.design['retired_magic_seal']={'enabled':False,'coverage':coverage,
        'stat_merge':'flat and percentage four-stat/three-attack families combine equivalent individual axes',
        'added_families':[k for k in a.design['growth']['families'] if k.startswith('seal_')]}


def revise_attack_names(design):
    from gbf import bonus,number
    from growth import render
    families=design['growth']['families']
    rows=list(render(design))
    for key in ('yellow_conflict','yellow_additive'):
        levels=[]
        for _,family,_,_,description,_ in rows:
            if family!=key:continue
            value=float(re.search(r'(\d+(?:\.\d+)?)%',description)[1])
            levels.append({'body':passive(bonus(value)),
                'description':'物理、魔法、独立攻击力 +'+number(value)+'%'})
        families[key].update(name='无之攻刃',levels=levels,domain='attack-percent',draw_enabled=False)
        for d in design['definitions']:
            if d['family']==key:
                d.update(name='无之攻刃',**levels[(1,8,15)[d['tier']-1]-1])
    for key,spec in families.items():
        if key.startswith('power_cooldown_'):spec['name']='技能强化'
    for d in design['definitions']:
        if d['family'].startswith('power_cooldown_'):d['name']='技能强化'
