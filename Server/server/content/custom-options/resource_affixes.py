"""Resource builds authored against native equipment conditions and APDs."""
from gbf import (tag,passive,conditional,attributes,bonus,critical,speed,hp,defense,
                 growth,number,trigger,skill_filter,attack_catalog,dungeon_filter,ELEMENTS)
from author import cooldown_range,combat


SOURCES=['equipment/character/common/magicstone/100354101.equ',
         'appendage/equipment/110lv_equipment/amalgamation/duskyisland/shannon/mp_recovery.apd',
         'appendage/equipment/110lv_equipment/amalgamation/duskyisland/2option/5_mpmax.apd']


def mp_condition(operator,amount):return tag('stat change','mp',operator,'%',amount)
def restore(resource,amount):return tag('restore',resource,'%',f'{number(amount)}\t0')
def recovery(amount):return attributes(('mp regen rate',),amount)
def maximum(amount):return attributes(('mp max',),amount)


def mana_bands(a,family,level,maximum,reverse=False):
    ids=[];body=''
    for stage in range(10):
        value=round(maximum*(9-stage)/9) if reverse else round(maximum*(stage+1)/10)
        ids.append(a.apd(f'{family}_l{level}_mp{stage}','skill attack bonus rate',
                         ('all','-1','-1'),(value,),duration=650))
    for stage,ident in enumerate(ids):
        lower=mp_condition('>=',0) if stage==0 else mp_condition('>',stage*10)
        condition=tag('time','200\t1\t0')+lower+mp_condition('<=',(stage+1)*10)
        effect=''.join(tag('remove appendage',other) for other in ids if other!=ident)+tag('appendage',ident)
        body+=trigger(condition,effect)
    return body


def build(a):
    def add(key,name,recipe,category='general',**kw):
        a.add('gbf_resource_'+key,name,category,recipe,sources=SOURCES,**kw)
    add('ocean','魔海',lambda l:(passive(maximum(growth(15,45,l))),
        f'最大MP +{number(growth(15,45,l))}%'))
    add('meditate','冥想',lambda l:(passive(recovery(growth(20,60,l))),
        f'MP自然恢复速度 +{number(growth(20,60,l))}%'))
    add('flow','奔流',lambda l:(passive(recovery(growth(10,30,l)))+combat(cooldown_range(1,100,growth(3,9,l))),
        f'技能冷却时间 -{number(growth(3,9,l))}%\nMP自然恢复速度 +{number(growth(10,30,l))}%'))
    add('stillness','澄心',lambda l:(conditional(mp_condition('>=',80),
        critical(growth(3,9,l))+speed('cast',growth(8,24,l)),650),
        f'MP不低于80%时，物理、魔法暴击率 +{number(growth(3,9,l))}%\n施放速度 +{number(growth(8,24,l))}%'))
    add('boiling','沸魔',lambda l:(conditional(mp_condition('<=',30),
        speed('attack',growth(4,12,l))+speed('move',growth(4,12,l))+speed('cast',growth(6,18,l)),650),
        f'MP不高于30%时，攻击、移动速度 +{number(growth(4,12,l))}%\n施放速度 +{number(growth(6,18,l))}%'))
    add('tide','回潮',lambda l:(trigger(tag('time','5000\t1\t5000')+mp_condition('<=',50),
        restore('mp',growth(1,3,l))),
        f'MP不高于50%时，每5秒恢复{number(growth(1,3,l))}%的最大MP'))
    add('blood_wine','血酿',lambda l:(trigger(tag('time','5000\t1\t5000')+dungeon_filter()+
        tag('stat change','hp','>','%',30)+mp_condition('<=',80),
        restore('hp',-1)+restore('mp',growth(3,7,l))),
        f'地下城中，生命值高于30%、MP不高于80%时\n每5秒失去1%的最大生命值，恢复{number(growth(3,7,l))}%的最大MP'),costs=['hp_conversion'])
    add('spirit_heal','灵愈',lambda l:(trigger(tag('time','5000\t1\t5000')+dungeon_filter()+
        tag('stat change','hp','<=','%',50)+mp_condition('>=',20),
        restore('mp',-2)+restore('hp',growth(2,6,l))),
        f'地下城中，生命值不高于50%、MP不低于20%时\n每5秒消耗2%的最大MP，恢复{number(growth(2,6,l))}%的最大生命值'),costs=['mp_conversion'])
    basic=attack_catalog()[1]
    add('reserve','蓄灵',lambda l:(trigger(tag('attack success',1)+skill_filter(basic)+tag('cooltime',1000),
        restore('mp',growth(1,2,l))),
        f'普通攻击命中时，恢复{number(growth(1,2,l))}%的最大MP\n冷却时间 1秒'))
    def incineration(l):
        amount=int(round(growth(10,30,l)))
        ident=a.apd(f'resource_incineration_l{l}','skill attack bonus rate',('all','-1','-1'),(amount,),duration=1100)
        body=trigger(tag('time','1000\t1\t1000')+dungeon_filter()+mp_condition('>',20),restore('mp',-1)+tag('appendage',ident))
        return body,f'地下城中，MP高于20%时，每秒消耗1%的最大MP\n造成的伤害 +{amount}%'
    add('incineration','焚魔',incineration,'rare',costs=['mp_drain'],domain='resource-skill-damage')
    for element in (None,*ELEMENTS):
        suffix=element or 'none';prefix='无' if element is None else ELEMENTS[element][0]
        axis='物理、魔法、独立攻击力' if element is None else ELEMENTS[element][1]+'属性强化'
        unit='%' if element is None else ''
        def blade(l,e=element,axis=axis,unit=unit):
            amount=growth(4,12,l)*(1 if e is None else 2)
            return passive(bonus(amount,e)+maximum(growth(10,30,l))),f'{axis} +{number(amount)}{unit}\n最大MP +{number(growth(10,30,l))}%'
        add('blade_'+suffix,prefix+'之灵锋',blade,domain='attack-percent' if element is None else 'element-stat')
        def pact(l,e=element,axis=axis,unit=unit):
            amount=growth(12,36,l)*(1 if e is None else 2)
            return passive(bonus(amount,e)+recovery(-40)),f'{axis} +{number(amount)}{unit}\nMP自然恢复速度 -40%'
        add('pact_'+suffix,prefix+'之魔契',pact,'rare',costs=['mp_recovery'],domain='attack-percent' if element is None else 'element-stat')
    def mp_damage(l,reverse=False):
        amount=int(round(growth(10,30,l)))
        body=mana_bands(a,'resource_low' if reverse else 'resource_overflow',l,amount,reverse)
        endpoint='MP为10%' if reverse else '满MP'
        return body,f'MP越{"低" if reverse else "高"}，造成的伤害越高\n{endpoint}时达到最大效果，伤害提高{amount}%'
    add('overflow','盈魔',mp_damage,domain='high-mp')
    a.add('low_mp','枯竭','general',lambda l:mp_damage(l,True),domain='low-mp',sources=SOURCES)
