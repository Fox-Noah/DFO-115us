"""Integer player amounts for offense; non-offensive half-point content stays.

Native percentages here are authored percentage points, not multipliers: 13.5
means 13.5%, and becomes 14. APD status-mode flags and all identifiers stay.
"""
from decimal import Decimal, ROUND_HALF_UP
import re

NUMBER=re.compile(r'[-+]?\d+(?:\.\d+)?')
TARGET_STATS=frozenset((
 'equipment physical attack','equipment magical attack','separate attack',
 'fire attack','water attack','light attack','dark attack','all elemental attack',
 'skill attack bonus rate','all attack bonus rate','add increase damage',
 'add increase damage %','add increase critical damage',
 'add increase critical damage %','increase damage','increase critical damage'))
AMOUNT_TAGS=frozenset((
 'fire attack','water attack','light attack','dark attack','all elemental attack',
 'equipment physical attack','equipment magical attack','separate attack',
 'skill attack bonus rate','all attack bonus rate','unique increase damage',
 'unique increase critical damage','add increase damage','add increase critical damage',
 'add absolute damage','add absolute damage buff','additional damage',
 'skill attack data rate','skill index attack data rate'))
STAT_TAGS=frozenset(('stat','stat by condition','unique stat by condition'))

def whole(value):
 return int(Decimal(str(value)).quantize(Decimal('1'),rounding=ROUND_HALF_UP))

def rounded(token):
 result=str(whole(token))
 return '+'+result if token.startswith('+') and not result.startswith('-') else result

def effect_body(body):
 def field(m):
  tag,payload=m[1],m[2]
  selected=tag in AMOUNT_TAGS
  if tag in STAT_TAGS:
   # Some stat forms start with a native uniqueness key. It is not an amount.
   key=re.match(r'\s*(?:\d+\s+)?`?([^`\r\n]+?)`?\s+[+%]\s+',payload)
   selected=bool(key and key[1].strip() in TARGET_STATS)
  if selected:
   tokens=list(NUMBER.finditer(payload))
   if tokens:
    last=tokens[-1];payload=payload[:last.start()]+rounded(last[0])+payload[last.end():]
  elif tag=='active status damage':
   payload=re.sub(r'((?:poison|burn|lightning|bleeding)\s+)('+NUMBER.pattern+r')',lambda x:x[1]+rounded(x[2]),payload)
  return '['+tag+']'+payload
 return re.sub(r'\[([^\]]+)\]([^\[]*)',field,body)

def effect_description(description):
 # Match only the amount after an offensive label. A shared sentence may also
 # contain fractional HP, attack speed, cooldown, probability or thresholds.
 prefix=r'((?:属性强化|攻击力|伤害)(?:\s*(?:提高|增加|降低|减少))?\s*[+\-]?\s*)'
 description=re.sub(prefix+r'(\d+\.\d+)',lambda m:m[1]+str(whole(m[2])),description)
 description=re.sub(r'(附加)(\d+\.\d+)(?=%[^\n，,;；]{0,8}伤害)',lambda m:m[1]+str(whole(m[2])),description)
 # Progression retains each existing stack's nearest integer (not a new +2
 # flat step that would inflate an old +15 cap to +20).
 match=re.fullmatch(r'每经过10秒，所有属性强化\s*\+[-+\d.]+\n最多\s*\+([-+\d.]+)',description)
 if match:
  description='每经过10秒，逐步提高所有属性强化\n100秒后达到最大效果，所有属性强化 +'+str(whole(match[1]))
 return description

def polish_integer(body,description):
 return effect_body(body),effect_description(description)

def appendage_source(source):
 kind=re.search(r'\[type\]\s+([^\r\n]+)',source)
 if not kind:return source
 if kind[1].strip()=='skill attack bonus rate':
  return re.sub(r'(\[int data\]\s*)('+NUMBER.pattern+r')',lambda m:m[1]+rounded(m[2]),source)
 if kind[1].strip()!='change status':return source
 strings=re.search(r'\[string data\](.*?)\[/string data\]',source,re.S)
 amounts=re.search(r'\[float data\](.*?)\[/float data\]',source,re.S)
 if not strings or not amounts:return source
 keys=[s.strip().strip('`') for s in strings[1].splitlines() if s.strip()]
 cells=list(NUMBER.finditer(amounts[1]));assert len(keys)==len(cells)
 text=amounts[1]
 for key,cell in reversed(list(zip(keys,cells))):
  if key in TARGET_STATS and Decimal(cell[0])!=whole(cell[0]):
   # Keep the native float-data channel a float token, and leave existing
   # integral float values byte-for-byte intact (22.5 -> 23.0, 22.0 stays).
   text=text[:cell.start()]+str(whole(cell[0]))+'.0'+text[cell.end():]
 return source[:amounts.start(1)]+text+source[amounts.end(1):]

SAETE_FAMILIES = frozenset(('gbf_lightning', 'gbf_lightning_none', 'gbf_lightning_fire', 'gbf_lightning_water', 'gbf_lightning_dark'))

def design_policy(design):
 for row in design['definitions']:
  if row['family'] not in SAETE_FAMILIES:
   row['body'],row['description']=polish_integer(row['body'],row['description'])
 for name,family in design['growth']['families'].items():
  if name not in SAETE_FAMILIES:
   for row in family.get('levels',[]):row['body'],row['description']=polish_integer(row['body'],row['description'])
 for row in design.get('appendages',{}).values():row['source']=appendage_source(row['source'])
 for row in design.get('native_rules',{}).values():
  if row['kind']=='critical_multiplier':row['amount']=whole(row['amount'])
 design['effect_precision']='offense-integer-other-half-v2'
 return design
