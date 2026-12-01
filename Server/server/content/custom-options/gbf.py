"""Author the requested GBF-style pool using concrete native equipment effects."""
from functools import lru_cache
from pathlib import Path
import argparse,json,re
from author import tag,stat,passive,conditional,combat,damage_range,cooldown_range,skill_damage,skill_cooldown
from skill_catalog import ROOT,SCRIPT,TASK,read,registry,field,is_active_skill
from presentation import SKILL_FAMILIES
from precision import half
from integer_effects import appendage_source, design_policy, polish_integer, whole

HERE=Path(__file__).parent
WORK=TASK/'GBF机制词缀设计'
ELEMENTS={'fire':('红莲','火'),'water':('雾水','冰'),'light':('雷霆','光'),'dark':('奈落','暗')}
ATTACK=('equipment physical attack','equipment magical attack','separate attack')
DEFENSE=('equipment physical defense rate','equipment magical defense rate')


def attributes(keys,amount,unit='%'):
    return ''.join(tag('stat by condition',key,unit,amount) for key in keys)


def bonus(amount,element=None):
    return attributes(ATTACK,amount) if element is None else attributes((element+' attack',),amount,'+')


def critical(amount):
    return attributes(('physical critical hit rate','magical critical hit rate'),amount,'+')


def speed(kind,amount):
    return attributes((kind+' speed',),amount*10,'+')


def hp(amount):return attributes(('hp max',),amount)
def defense(amount):return attributes(DEFENSE,amount)
def growth(low,high,level):return half(low+(high-low)*(level-1)/14)
def number(value):return format(value,'g')


def hero_amount(level):
    return level / 2  # User-authored 0.5 percentage points per level.


def mana_effect(amount, element=None):
    """Native skill damage/element benefit with a fixed, proportional MP cost."""
    benefit = attributes(('skill attack bonus rate',), amount) if element is None else bonus(amount, element)
    axis = '技能攻击力' if element is None else ELEMENTS[element][1]+'属性强化'
    unit = '%' if element is None else ''
    return passive(benefit+attributes(('skill mp cost rate',), 30)), f'{axis} +{number(amount)}{unit}\n技能MP消耗量 +30%'


def trigger(condition,effect,target='myself',duration=0):
    return '[if]\n'+condition+'[/if]\n[then]\n'+tag('target',target,-1)+tag('equipment duration',duration)+effect+'[/then]\n'


def skill_filter(skills):
    return '[skill]\n'+''.join('\t'+job+'\n\t'+str(ident)+'\n' for job,ident in skills)+'[/skill]\n'


def standalone_skill_rate(design, level):
    from growth import numeric_text
    family='power_cooldown_1_100'
    spec=design['growth']['families'][family]
    anchors=sorted((x for x in design['definitions'] if x['family']==family),key=lambda x:x['tier'])
    assert len(anchors)==3
    body=spec['levels'][level-1]['body'] if 'levels' in spec else numeric_text([x['body'] for x in anchors],level)
    result=re.search(r'\[skill attack data rate\]\s+1\s+100\s+(\d+)\s+\[/skill attack data rate\]',body)
    if not result:raise ValueError('standalone skill-damage family no longer has the expected effect')
    return int(result[1])


def skill_fixed_recipe(level, element, attribute, rows, combined, design):
    from fixed_pursuit import recipe, fixed_body
    amount,description=recipe('skill' if combined else 'skill_pure',element,level)
    pursuit=fixed_body('skill',element or 'none',amount,rows)
    if combined:
        damage=level
        return combat(damage_range(1,100,damage))+pursuit,description
    return pursuit,description


@lru_cache(maxsize=1)
def attack_catalog():
    active=[];awakening=[];basic=[]
    for _,character in registry(SCRIPT/'list/character.lst','chr'):
        token=field(read(SCRIPT/character),'job').strip('[]');stem=Path(character).stem
        path=SCRIPT/'skill'/(stem+'skill.lst')
        if not path.exists():path=SCRIPT/'skill'/(stem+'.lst')
        if not path.exists():continue
        for ident,rel in registry(path,'skl'):
            if 481<=ident<=486:basic.append((token,ident))
            if not 1<=ident<=480:continue
            text=read(SCRIPT/'skill'/rel)
            if not is_active_skill(text):continue
            active.append((token,ident))
            if field(text,'awakening') not in ('','0'):awakening.append((token,ident))
    active=list(dict.fromkeys(active));awakening=list(dict.fromkeys(awakening))
    return active,basic,awakening


@lru_cache(maxsize=1)
def dungeon_filter():
    ids=[i for i,_ in registry(SCRIPT/'list/dungeon.lst','dgn')]
    return '[dungeon check]\n\t'+'\t'.join(map(str,ids))+'\n[/dungeon check]\n'


class Author:
    def __init__(self,design):
        self.design=design
        used={i for i,_ in registry(SCRIPT/'etc/newrandomoption/newrandomoption.lst','etc')}
        used.update(i for s in design['growth']['families'].values() for i in s['ids'])
        used.update(map(int, design['growth'].get('legacy_aliases', {})))
        self.free=iter(i for i in range(10000,65535) if i not in used)
        used_apd=set(map(int,re.findall(r'(?m)^\s*(\d+)\s*$',read(SCRIPT/'list/appendage.lst'))))
        used_apd.update(s['id'] for s in design.get('appendages',{}).values())
        self.free_apd=iter(i for i in range(80000,100000) if i not in used_apd)
        self.design.setdefault('appendages',{})

    def apd(self,key,kind,strings=(),ints=(),floats=(),duration=0,overlap=1,extra=''):
        entries=self.design['appendages']
        ident=entries[key]['id'] if key in entries else next(self.free_apd)
        path='appendage/equipment/local_custom_gbf/'+key+'.apd'
        source='#PVF_File\n'+tag('type',kind)+tag('duration',duration)+tag('buff',0)+tag('max overlap',overlap)
        for name,values in [('string',strings),('int',ints),('float',floats)]:
            if values:
                source+='['+name+' data]\n'+''.join('\t'+(str(v) if not isinstance(v,str) or not (v.lstrip('-').isdigit() or ' ' in v) else '`'+v+'`')+'\n' for v in values)+'[/'+name+' data]\n'
        source+=extra
        if overlap==1:source+=tag('renewal appendage',1)+tag('source create limit count',1)
        entries[key]=dict(id=ident,path=path,source=appendage_source(source))
        return ident

    def marker(self,key,kind,amount=0):
        ident=self.apd(key,'skill attack bonus rate',('all','-1','-1'),(0,),duration=650)
        self.design.setdefault('native_rules',{})[key]=dict(id=ident,kind=kind,amount=whole(amount) if kind=='critical_multiplier' else amount)
        return trigger(tag('time','200\t1\t0'),tag('appendage',ident))

    def add(self,family,name,category,build,*,costs=(),domain=None,sources=(),enabled=True):
        from growth import direct_permanent_stats
        specs=self.design['growth']['families'];old=specs.get(family)
        ids=old['ids'] if old else [next(self.free) for _ in range(15)]
        levels=[]
        for level in range(1,16):
            body,description=polish_integer(*build(level))
            body=direct_permanent_stats(body)
            levels.append(dict(body=body,description=description))
        specs[family]=dict(name=name,ids=ids,weight=100,job='all',growtypes=255,category=category,
                           draw_enabled=enabled,levels=levels,allowed_costs=list(costs),domain=domain)
        self.design['definitions']=[d for d in self.design['definitions'] if d['family']!=family]
        for tier,level in enumerate((1,8,15),1):
            self.design['definitions'].append(dict(family=family,name=name,id=ids[level-1],tier=tier,weight=100,
                job='all',growtypes=255,category=category,body=levels[level-1]['body'],
                description=levels[level-1]['description'],sources=list(sources),capability='native-combination'))

    def hp_bands(self,family,level,amount,reverse=False,element=None,defensive=False):
        effects=[];ids=[]
        for stage in range(10):
            value=amount*((9-stage) if reverse else stage+1)
            key=f'{family}_l{level}_hp{stage}'
            if element:
                ident=self.apd(key,'change status',(element+' attack',),(0,),(value,),duration=650)
            elif defensive:
                ident=self.apd(key,'change status',('equipment physical defense','equipment magical defense'),(1,1),(value,value),duration=650)
            else:
                value=round(amount*(9-stage)/9) if reverse else round(amount*(stage+1)/10)
                ident=self.apd(key,'skill attack bonus rate',('all','-1','-1'),(int(value),),duration=650)
            ids.append(ident)
        for stage,ident in enumerate(ids):
            condition=tag('time','200\t1\t0')+tag('stat change','hp','>','%',stage*10)+tag('stat change','hp','<=','%',(stage+1)*10)
            effect=''.join(tag('remove appendage',other) for other in ids if other!=ident)+tag('appendage',ident)
            effects.append(trigger(condition,effect))
        return ''.join(effects)


def build_common(a):
    source=['equipment/character/common/amulet/100301226.equ','equipment/character/common/magicstone/100353486.equ']
    def add(key,name,build,**kw):a.add('gbf_'+key,name,'general',build,sources=source,**kw)
    add('guard','守护',lambda l:(passive(hp(growth(10,30,l))),f'最大生命值 +{number(growth(10,30,l))}%'))
    add('defense','防御',lambda l:(passive(defense(growth(10,30,l))),f'物理、魔法防御力 +{number(growth(10,30,l))}%'))
    for key,name,reverse in [('stamina_defense','刚健',False),('enmity_defense','坚守',True)]:
        def recipe(l,k='gbf_'+key,r=reverse):
            step=growth(2,6,l);body=a.hp_bands(k,l,step,r,defensive=True)
            desc=(f'生命值越{"低" if r else "高"}，物理、魔法防御力越高\n'+
                  ('生命值为10%' if r else '满血')+f'时达到最大效果，防御力提高{number(step*(9 if r else 10))}%')
            return body,desc
        add(key,name,recipe,domain='defense-percent')
    for element in (None,*ELEMENTS):
        prefix='' if element is None else ELEMENTS[element][0]+'之'
        suffix='' if element is None else '_'+element
        axis='攻击力' if element is None else ELEMENTS[element][1]+'属性强化'
        unit='%' if element is None else ''
        def value(l,lo=5,hi=15,e=element):return growth(lo if e is None else lo*2,hi if e is None else hi*2,l)
        def describe(v,axis=axis,unit=unit):return axis+' +'+number(v)+unit
        def effect(v,e=element):return bonus(v,e)
        specs=[
            ('attack','攻刃',lambda l:(effect(value(l,6,18)),
                ('物理、魔法、独立攻击力' if element is None else axis)+' +'+number(value(l,6,18))+unit)),
            ('kamui','神威',lambda l:(effect(value(l))+hp(growth(10,30,l)),describe(value(l))+f'\n最大生命值 +{number(growth(10,30,l))}%')),
            ('tyrant','暴君',lambda l:(effect(value(l,10,30))+hp(-10),describe(value(l,10,30))+'\n最大生命值 -10%')),
            ('dance','乱舞',lambda l:(effect(value(l,4,12))+speed('attack',growth(4,12,l)),describe(value(l,4,12))+f'\n攻击速度 +{number(growth(4,12,l))}%')),
            ('rush','急袭',lambda l:(effect(value(l,4,12))+speed('move',growth(4,12,l)),describe(value(l,4,12))+f'\n移动速度 +{number(growth(4,12,l))}%')),
            ('setsuna','刹那',lambda l:(effect(value(l,4,12))+critical(growth(3,9,l)),describe(value(l,4,12))+f'\n物理、魔法暴击率 +{number(growth(3,9,l))}%')),
            ('curse','咒印',lambda l:(effect(value(l,12,36)),describe(value(l,12,36))+'\n每秒失去最大生命值的1%')),
            ('rage','血怒',lambda l:(effect(value(l,10,30))+critical(growth(5,15,l))+defense(-10),describe(value(l,10,30))+f'\n物理、魔法暴击率 +{number(growth(5,15,l))}%\n物理、魔法防御力 -10%')),
        ]
        for key,name,recipe in specs:
            def render(l,recipe=recipe,key=key):
                body,desc=recipe(l);body=passive(body)
                if key=='curse':body+=trigger(tag('time','1000\t1\t1000'),tag('restore','hp','%','-1\t0'))
                return body,desc
            title=('无之' if element is None and key=='attack' else prefix)+name
            add(key+suffix,title,render,costs={'tyrant':['maximum_hp'],'curse':['hp_drain'],'rage':['defense']}.get(key,()),domain='attack-percent' if element is None else 'element-stat')
        def shura(l,e=element,axis=axis,unit=unit):
            amount=growth(10,30,l) if e is None else growth(20,60,l)
            marker=a.apd('shura_entry_marker','change status',('fire attack',),(0,),(0,))
            condition=tag('time','1000\t1\t1000')+dungeon_filter()+tag('not my appendage',marker)
            body=passive(bonus(amount,e))+trigger(condition,tag('appendage',marker)+tag('restore','hp','%','-10\t0'))
            return body,f'{axis} +{number(amount)}{unit}\n进入地下城时失去最大生命值的10%'
        add('shura'+suffix,prefix+'修罗',shura,costs=['entry_hp'],domain='attack-percent' if element is None else 'element-stat')
        for key,name,reverse in [('stamina','浑身',False),('enmity','背水',True)]:
            family='gbf_'+key+suffix
            def recipe(l,f=family,r=reverse,e=element,axis=axis):
                step=int(round(growth(10,30,l))) if e is None else growth(2,6,l)
                body=a.hp_bands(f,l,step,r,e)
                endpoint='生命值为10%' if r else '满血'
                desc=(f'生命值越{"低" if r else "高"}，造成的伤害越高\n{endpoint}时达到最大效果，伤害提高{step}%' if e is None else
                      f'生命值越{"低" if r else "高"}，{axis}越高\n{endpoint}时达到最大效果，{axis} +'+number(step*(9 if r else 10)))
                return body,desc
            if element is None:
                a.add('low_hp' if reverse else 'high_hp',name,'general',recipe,domain=key,sources=source)
            else:add(key+suffix,prefix+name,recipe,domain='element-stat')
    add('edge','锐锋',lambda l:(passive(critical(growth(4,12,l))+speed('attack',growth(4,12,l))),f'物理、魔法暴击率 +{number(growth(4,12,l))}%\n攻击速度 +{number(growth(4,12,l))}%'))
    add('technique','技巧',lambda l:(passive(critical(growth(5,15,l))+attributes(('add increase critical damage',),growth(5,15,l))),f'物理、魔法暴击率 +{number(growth(5,15,l))}%\n暴击伤害 +{number(growth(5,15,l))}%'))
    awakenings=attack_catalog()[2]
    add('secret','秘奥',lambda l:(''.join(skill_cooldown(j,i,growth(5,20,l)) for j,i in awakenings),f'觉醒技能冷却时间 -{number(growth(5,20,l))}%'))
    add('ougi','必杀',lambda l:(''.join(skill_damage(j,i,growth(10,30,l)) for j,i in awakenings),f'觉醒技能攻击力 +{number(growth(10,30,l))}%'))
    def progression(l):
        step=growth(1,3,l)
        ident=a.apd('progression_stack_l'+str(l),'change status',('fire attack',),(0,),(0,),overlap=10)
        body=trigger(tag('time','10000\t1\t10000')+dungeon_filter()+tag('cooltime',10000),tag('appendage',ident))
        for count in range(1,11):
            body+=conditional(tag('my appendage count',ident,count),attributes(tuple(e+' attack' for e in ELEMENTS),round(step*count,3),'+'),650)
        return body,f'每经过10秒，所有属性强化 +{number(step)}\n最多 +{number(step*10)}'
    add('progression','进境',progression,domain='element-stat')
    def extreme_ougi(l):
        marker=a.apd('hero_target_marker','change status',('fire attack',),(0,),(0,))
        amount=hero_amount(l)
        condition=tag('attack success',1)+skill_filter(awakenings)+tag('not target appendage',marker)
        body=trigger(condition,tag('appendage',marker)+tag('restore','hp','%',str(-amount)+'\t0'),'enemy')
        return body,f'觉醒技能首次命中敌人时，扣除其最大生命值的{number(amount)}%\n同一敌人仅触发一次'
    a.add('gbf_extreme_ougi','极奥','rare',extreme_ougi,domain='target-maximum-hp',sources=['equipment/character/common/magicstone/100353486.equ'])
    a.add('gbf_hero','英杰','general',lambda l:(''.join(skill_damage(j,i,2*l) for j,i in awakenings),f'觉醒技能攻击力 +{2*l}%'),domain='awakening-skill-damage')


def build_rare(a):
    def add(key,name,build,**kw):a.add('gbf_'+key,name,'rare',build,**kw)
    add('pierce','贯破',lambda l:(passive(tag('defense ignore rate','%',growth(5,15,l))),
                                  f'无视敌人{number(growth(5,15,l))}%的防御力'),
        sources=['equipment/character/common/shoulder/larmor/shd_gravity.equ'])
    add('awakening','神醒',lambda l:(passive(bonus(growth(8,24,l))+defense(growth(10,30,l))+hp(growth(10,30,l))+attributes(('all attack bonus rate',),growth(3,9,l))),
        f'攻击力 +{number(growth(8,24,l))}%\n物理、魔法防御力 +{number(growth(10,30,l))}%\n最大生命值 +{number(growth(10,30,l))}%\n最终伤害 +{number(growth(3,9,l))}%'),domain='attack-percent+final')
    for element,(prefix,label) in ELEMENTS.items():
        add('awakening_'+element,prefix+'之神醒',lambda l,e=element,n=label:(passive(bonus(growth(16,48,l),e)+defense(growth(10,30,l))+hp(growth(10,30,l))+attributes(('all attack bonus rate',),growth(3,9,l))),
            f'{n}属性强化 +{number(growth(16,48,l))}\n物理、魔法防御力 +{number(growth(10,30,l))}%\n最大生命值 +{number(growth(10,30,l))}%\n最终伤害 +{number(growth(3,9,l))}%'),domain='element-stat+final')
    active,basic,_=attack_catalog()
    add('breakthrough','冲破',lambda l:(''.join(skill_damage(j,i,growth(25,75,l)) for j,i in basic),
                                       f'普通攻击伤害 +{number(growth(25,75,l))}%'),domain='basic-skill-damage')
    for kind,name,filter_rows,lo,hi in [('skill','技炼',active,120,360),('skill_pure','极技',active,120,360),('basic','极破',basic,120,360),('all','约定',None,80,240)]:
        for element in (None,*ELEMENTS):
            prefix='无' if element is None else ELEMENTS[element][0]
            attribute='无' if element is None else ELEMENTS[element][1]
            def recipe(l,e=element,attribute=attribute,lo=lo,hi=hi,kind=kind,rows=filter_rows):
                from fixed_pursuit import recipe as fixed_recipe
                if kind in ('skill','skill_pure'):
                    return skill_fixed_recipe(l,e,attribute,rows,kind=='skill',a.design)
                amount,description=fixed_recipe(kind,e,l)
                from fixed_pursuit import fixed_body
                return fixed_body(kind,e or 'none',amount,rows),description
            add('fixed_'+kind+'_'+(element or 'none'),prefix+'之'+name,recipe,
                sources=['equipment/character/gunner/weapon/revolver/rev_coltpys.equ','equipment/character/thief/weapon/wand/wand_arbitrator.equ'],domain='fixed-damage')
    # The five dynamic saete families are authored in design.json; rebuilding
    # the old lightning recipe here would restore the native PO trigger.
    if not a.design.get('retired_saete') and 'gbf_lightning' not in a.design['growth']['families']:
        raise ValueError('missing dynamic saete light family')
    add('critical_domain','战技',lambda l:(a.marker('critical_domain_l'+str(l),'critical_multiplier',growth(8,24,l)),
        f'暴击时，伤害 +{number(growth(8,24,l))}%'),domain='critical-independent')
    for element in (None,*ELEMENTS):
        prefix='' if element is None else ELEMENTS[element][0]+'之'
        suffix='' if element is None else '_'+element
        axis='攻击力' if element is None else ELEMENTS[element][1]+'属性强化'
        unit='%' if element is None else ''
        def mana(l,e=element):
            amount=growth(15,45,l) if e is None else growth(30,90,l)
            return mana_effect(amount,e)
        add('mana'+suffix,prefix+'逝魔',mana,costs=['increased_mp'],domain='skill-attack' if element is None else 'element-stat')
        def sword(l,e=element):
            amount=growth(15,45,l) if e is None else growth(30,90,l)
            body=passive(bonus(amount,e))+trigger(tag('attack success',1)+skill_filter(basic),tag('restore','mp','%','-1\t0'))
            return body,f'{axis} +{number(amount)}{unit}\n普通攻击命中时，消耗最大MP的1%'
        add('mana_sword'+suffix,prefix+'魔剑',sword,costs=['basic_mp'],domain='attack-percent' if element is None else 'element-stat')


def revise_existing(design):
    from growth import render
    families=design['growth']['families']
    rename={'critical_additive':'暴威','combo_speed':'连舞','native_50035':'明净',
            'native_50286':'无垢','native_50039':'红莲之加护','native_50040':'雾水之加护',
            'native_50041':'雷霆之加护','native_50042':'奈落之加护',
            'native_50107':'清净','native_50311':'汲血','native_50312':'汲灵',
            **{'element_white_'+e:p+'之袭刃' for e,(p,_) in ELEMENTS.items()}}
    for family,name in rename.items():families[family]['name']=name
    # Older HP recipes use three thresholds; retained IDs now grow through the
    # new ten-band recipes instead of adding a second incompatible family.
    revision=design.get('skill_combination_revision',0)
    native_jobs={Path(path).stem:field(read(SCRIPT/path),'job').strip('[]')
                 for _,path in registry(SCRIPT/'list/character.lst','chr')}
    if revision>=2:return
    if revision==1:
        for family,spec in families.items():
            if not family.startswith(('charge_','flow_')):continue
            old=spec['job'];new=native_jobs[old];skill=int(family.rsplit('_',1)[1])
            if old==new:continue
            for level,row in enumerate(spec['levels'],1):
                make=skill_cooldown if family.startswith('charge_') else skill_damage
                amount=growth(5,12,level) if family.startswith('charge_') else growth(6,15,level)
                suffix=make(old,skill,amount)
                assert row['body'].endswith(suffix),(family,level)
                row['body']=row['body'][:-len(suffix)]+make(new,skill,amount)
        design['skill_combination_revision']=2
        return
    for ident,family,level,body,desc,_ in list(render(design)):
        if not family.startswith(('charge_','flow_')):continue
        spec=families[family];job=native_jobs[spec['job']];skill=int(family.rsplit('_',1)[1])
        target='「'+spec['skill_name']+'」'
        if family.startswith('charge_'):
            amount=growth(5,12,level);body+=skill_cooldown(job,skill,amount)
            desc+='\n'+target+'冷却时间 -'+number(amount)+'%'
        else:
            amount=growth(6,15,level);body+=skill_damage(job,skill,amount)
            desc+='\n'+target+'攻击力 +'+number(amount)+'%'
        spec.setdefault('levels',[]).append(dict(body=body,description=desc))
    design['skill_combination_revision']=2


def plan():
    design=json.loads(read(HERE/'design.json'))
    revise_existing(design)
    a=Author(design)
    build_common(a)
    build_rare(a)
    from resource_affixes import build as build_resources
    build_resources(a)
    from seal_merge import revise_attack_names,merge
    revise_attack_names(design)
    merge(a)
    design['category_weights']={'general':70,'skill':20,'rare':10}
    for family,spec in design['growth']['families'].items():
        if family.startswith(('gbf_','seal_')):continue
        if family.split('_')[0] in SKILL_FAMILIES:spec['category']='skill'
        elif family.startswith(('yellow_','critical_','element_white_','power_cooldown_')) or family=='white':spec['category']='rare'
        else:spec['category']='general'
    for option in design['definitions']:option['category']=design['growth']['families'][option['family']]['category']
    design['pool_revision']=3
    design['affix_policy']={'bonuses_only':False,'explicit_costs_only':True,'revision':3}
    return design_policy(design)


if __name__=='__main__':
    parser=argparse.ArgumentParser();parser.add_argument('--apply',action='store_true')
    parser.add_argument('--work',type=Path,default=WORK);args=parser.parse_args()
    design=plan();args.work.mkdir(exist_ok=True)
    if args.apply:
        (HERE/'design.json').write_text(json.dumps(design,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
        from growth import run
        run(True,args.work)
    else:
        families=design['growth']['families']
        print(json.dumps(dict(families=len(families),appendages=len(design['appendages']),categories=design['category_weights']),ensure_ascii=False))
