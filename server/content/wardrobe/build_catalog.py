from pathlib import Path
import argparse,collections,hashlib,json,re,time
from names import JOB_NAMES
import package_presentation
import package_jobs
import national_names

SCRIPT=OUT=ELIGIBLE=OUTFITS=None
def read(p):return p.read_text(encoding='utf-8-sig')
def section(t,tag):
 m=re.search(r'^\['+re.escape(tag)+r'\][ \t]*\r?\n(.*?)^\[/'+re.escape(tag)+r'\]',t,re.S|re.M)
 return m.group(1) if m else ''
def replace(t,tag,data):
 pattern=r'(^\['+re.escape(tag)+r'\][ \t]*\r?\n)(.*?)(^\[/'+re.escape(tag)+r'\])'
 if not re.search(pattern,t,re.S|re.M):raise ValueError(('missing section',tag))
 return re.sub(pattern,lambda m:m.group(1)+data+m.group(3),t,count=1,flags=re.S|re.M)
def quoted(s):return '\u0060'+s.replace('\u0060','').replace('\r','').replace('\n',' ')+'\u0060'
def reserve_skus():
 used=set()
 for p in (SCRIPT/'etc').glob('*cerashop*.etc'):
  t=read(p)
  for line in t.splitlines():
   a=line.split()
   if len(a)<7 or not all(re.fullmatch(r'-?\d+',s) for s in a):continue
   n=int(a[1] if a[0]=='-1' else a[0])
   if 1000000<=n<20000000:used.add(n)
 return used
def index(p):
 return {int(a):b.strip().strip('\u0060') for a,b in re.findall(r'^\s*(\d+)\s*\n\s*([^\r\n]+)',read(p),re.M)}
def snapshot(rel):
 p=SCRIPT/rel;b=OUT/'before'/rel
 if p.exists() and not b.exists():b.parent.mkdir(parents=True,exist_ok=True);b.write_bytes(p.read_bytes())
def write(rel,t):
 p=SCRIPT/rel
 if p.exists() and p.read_bytes()==t.encode('utf8'):return
 snapshot(rel);p.parent.mkdir(parents=True,exist_ok=True);p.write_text(t,encoding='utf8',newline='\n')

def cells(text):
 # Match the classic script source representation. A tab-only value line
 # is an empty S06 cell; unquoted text is also S06, not whitespace words.
 result=[]
 for line in text.splitlines():
  if not line or line.lstrip().startswith('//'):continue
  if line.startswith('\t'):
   segments=[v for v in line.split('\t') if v!='']
   if not segments:result.append('');continue
  else:segments=[line]
  for value in segments:
   if len(value)>=2 and value[0]==value[-1]=='\u0060':result.append(value[1:-1])
   elif re.fullmatch(r'-?\d+',value):result.append(int(value))
   else:result.append(value)
 return result

def rows(text,tag,width):
 values=cells(section(text,tag))
 if len(values)%width:raise ValueError(('incomplete row',tag,len(values),width))
 return [values[n:n+width] for n in range(0,len(values),width)]

# Legacy caption disambiguation reads native variation values only after a
# source has supplied an actual outfit. These values never assemble a set;
# named-series policy uses the explicit authored edition instead.
MAIN_SLOT_ORDER=('coat','pants','hat','hair','shoes','breast','waist','face','skin')
VARIATION=re.compile(r'\[variation\]\s*(-?\d+)\s+(-?\d+)')
def piece_variation(identifier,path_by_id,cache):
 if identifier in cache:return cache[identifier]
 value=None
 path=path_by_id.get(identifier)
 if path:
  try:
   match=VARIATION.search(read(SCRIPT/path))
   if match:value=(int(match.group(1)),int(match.group(2)))
  except OSError:value=None
 cache[identifier]=value
 return value
def main_identifier(outfit):
 slots=outfit.get('slots') or []
 ids=outfit['avatar_ids']
 for slot in MAIN_SLOT_ORDER:
  if slot in slots:
   at=slots.index(slot)
   if at<len(ids):return ids[at]
 return ids[0] if ids else None
def outfit_variation(outfit,path_by_id,cache):
  # This ordinal belongs only to the legacy caption fallback. Variation indexes
  # are local to each piece and are not evidence of a cross-slot colour match.
 pairs=[piece_variation(i,path_by_id,cache) for i in outfit['avatar_ids']]
 known=[p for p in pairs if p]
 if not known:return None
 colours=collections.Counter(p[1] for p in known)
 styles=collections.Counter(p[0] for p in known)
 colour=min(colours.items(),key=lambda kv:(-kv[1],kv[0]))[0]
 style=min(styles.items(),key=lambda kv:(-kv[1],kv[0]))[0]
 return (style,colour)
COLOUR_WORDS=('红','橙','黄','绿','青','蓝','紫','黑','白','金','银')
def colour_label(index):
 # variation colour indexes are not a documented palette, so use a neutral,
 # ordinal label rather than inventing a colour name that may be wrong.
 return f'{index}号色'

def split_jobs(name):
 match=re.search(r'(\[[^\]]*\])$',name)
 if match:return name[:match.start()],match.group(1)
 return name,''
def with_suffix(name,suffix):
 stem,jobs=split_jobs(name)
 return stem+suffix+jobs

INTERNAL_CAPTION=re.compile(r'^(经典装扮)·款式(\d+)(?:·色号\d+)?([A-F])?款?$')
SPECIAL_CAPTION=re.compile(r'^(经典装扮·特别\d+)(?:·色号\d+)?([A-F])?款?$')
STYLE_BRACKET=re.compile(r'[\[【(（]\s*([A-F])\s*款\s*/\s*([A-F])\s*款(?:类型|型)?\s*[\]】)）]$')
def normalize_identity(name):
 # Captions that fell back to variation identity embed a colour token before
 # the colour is re-derived from the main piece; state the style, then let the
 # suffix stage state the colour once. A stray style letter glued to the style
 # number ("款式50A款") becomes a separate readable marker.
 stem,jobs=split_jobs(name)
 match=INTERNAL_CAPTION.match(stem)
 if match:
  letter='·'+match.group(3)+'款' if match.group(3) else ''
  return match.group(1)+'·款式'+match.group(2)+letter+jobs
 match=SPECIAL_CAPTION.match(stem)
 if match:
  letter='·'+match.group(2)+'款' if match.group(2) else ''
  return match.group(1)+letter+jobs
 # A style marker parked in its own bracket collides with the job bracket that
 # follows it ("礼盒[E款/F款类型][职业]"), so lift it out as a readable segment.
 bracket=STYLE_BRACKET.search(stem)
 if bracket:
  return stem[:bracket.start()]+'·'+bracket.group(1)+'款/'+bracket.group(2)+'款'+jobs
 # Two adjacent brackets ("觉醒者D款[暴风眼][女格斗家]") read as one run-on tag;
 # join the leading qualifier with a separator so the job bracket stays clear.
 stem=re.sub(r'\]([\[【])',r'·'+chr(93)+r'\1',stem)
 return stem+jobs

COLOUR_PREFIX=re.compile(r'^(黑色|白色|红色|蓝色|绿色|黄色|紫色|灰色|棕色|粉色|橙色|金色|银色|青色|暗灰色|金|银)')
SLOT_TAIL=re.compile(r'(上衣|下装|帽子|头发|长发|短发|马尾辫|马尾|脸部|面部|胸部|腰部|腰带|鞋子|皮肤|光环|面具|眼睛|头饰|护肩|护腿|夹克|裤子|手套|项链|披风|羽翼|头巾|长袍|礼服|制服|之角|之鞋|泪痕|假面|围脖|面饰|头冠|战靴|肩甲|胸甲|腿甲|护腰|恶魔角|玫瑰经|肩甲)$')
JOB_PREFIX=re.compile(r'^[\u4e00-\u9fff]{2,5}[·](?=(?:上衣|下装|帽子|头发|脸部|胸部|腰部|鞋子|皮肤))')
def piece_caption(part):
 # Strip the mechanical slot/variation scaffolding ("鬼剑士·下装·款式117·1号色")
 # so only the real garment wording survives.
 text=(part or '').strip()
 if '·' in text:
  segs=[s for s in text.split('·') if s]
  segs=[s for s in segs if not re.fullmatch(r'款式\d+.*|\d+号色|[A-F]型',s)]
  text=segs[-1] if segs else ''
 return JOB_PREFIX.sub('',text).strip()
NOISE_SERIES=re.compile(r'^(头发|上衣|下装|帽子|脸部|皮肤|鞋子|腰带|胸部|光环|面具|假面|2型|[A-F]款|款|型)$')
def describe_piece(part):
 # A part caption contributes a theme word only when the wording before 的 is a
 # real name ("亚莎的银发" -> 亚莎); slot words and variation markers are not
 # identities and must not leak into a product name.
 text=piece_caption(part)
 if not text:return None
 if '的' in text:
  head=text.split('的')[0]
  if 2<=len(head)<=8 and not NOISE_SERIES.match(head):return head
 return None
def outfit_labels(outfit,name_by_id):
 parts=[piece_caption(name_by_id.get(i)) for i in outfit['avatar_ids']]
 parts=[p for p in parts if p]
 series=None
 if parts:
  prefix=parts[0]
  for part in parts[1:]:
   while prefix and not part.startswith(prefix):prefix=prefix[:-1]
  prefix=prefix.strip()
  if len(prefix)>=2 and not NOISE_SERIES.match(prefix):series=prefix
 if series is None:
  # Fall back to the most common leading theme word across the pieces.
  tokens=[t for t in (describe_piece(name_by_id.get(i)) for i in outfit['avatar_ids']) if t]
  if tokens:
   common,n=collections.Counter(tokens).most_common(1)[0]
   if n>=2:series=common
 # The most readable visible garment, preferring a named one over slot
 # scaffolding: "尼奥：前锋的不羁兜帽" beats "女格斗家·头发·款式221·3号色".
 readable=None
 for identifier in outfit['avatar_ids']:
  raw=name_by_id.get(identifier) or ''
  caption=piece_caption(raw)
  if not caption or NOISE_SERIES.match(caption):continue
  if not re.search(r'[\u4e00-\u9fff]',caption):continue
  if len(caption)<3 or len(caption)>14:continue
  if readable is None or len(caption)<len(readable):readable=caption
 return {'series':series,'main':readable}

def assign_names(outfits,variation,labels):
 # Source captions collide heavily, so each pack gets the shortest suffix that
 # still tells packs apart. Layers run from "the caption already says it" to
 # "name it after its main garment", and only a caption that carries no usable
 # identity at all falls back to an ordinal.
 base=[normalize_identity(o['name']) for o in outfits]
 chosen=[None]*len(outfits)
 taken=set()
 layers=collections.OrderedDict()
 def stage(key,build):
  pending=[at for at in range(len(outfits)) if chosen[at] is None]
  picked={}
  for at in pending:
   cand=build(at)
   if cand is None:continue
   if cand in taken or cand in picked.values():continue
   picked[at]=cand
  for at,cand in picked.items():
   chosen[at]=cand;taken.add(cand)
  layers[key]=len(picked)
 def compose(at,extra):
  stem,jobs=split_jobs(base[at])
  colour=f'·{variation[at][1]}号色' if variation[at] else ''
  return stem+extra+colour+jobs
 stage('caption',lambda at:base[at])
 stage('colour',lambda at:compose(at,''))
 # A pack whose pieces share a theme word can name that theme ("亚莎").
 def by_series(at):
  value=labels[at]['series']
  return compose(at,'·'+value) if value else None
 stage('series',by_series)
 # Otherwise the most visible garment names it ("亚莎的金色长发").
 def by_main_piece(at):
  value=labels[at]['main']
  return compose(at,'·'+value) if value else None
 stage('mainpiece',by_main_piece)
 # Last resort: order the caption's remaining twins; the ordinal comes from
 # the caption and colour, never from the clock, so reruns are stable.
 pending=[at for at in range(len(outfits)) if chosen[at] is None]
 counters=collections.Counter()
 for at in pending:
  stem,jobs=split_jobs(base[at])
  colour=f'·{variation[at][1]}号色' if variation[at] else ''
  key=(stem,colour)
  while True:
   counters[key]+=1
   cand=stem+colour+f'·类型{counters[key]}'+jobs
   if cand not in taken:break
  chosen[at]=cand;taken.add(cand)
 layers['ordinal']=len(pending)
 return chosen,layers

def reorder(t,order):
 # Rewrite these sections into the given sequence while leaving every other
 # block byte-identical and in place. The listed sections are sorted into the
 # slots they already occupy, so unrelated sections keep their positions.
 blocks={}
 for tag in order:
  pattern=r'^(\['+re.escape(tag)+r'\][ \t]*\r?\n)(.*?)(^\[/'+re.escape(tag)+r'\])'
  match=re.search(pattern,t,re.S|re.M)
  if not match:raise ValueError(('missing section to reorder',tag))
  blocks[tag]=(match.start(),match.end(),match.group(0))
 spans=sorted((v[0],v[1],k) for k,v in blocks.items())
 if any(spans[i][1]>spans[i+1][0] for i in range(len(spans)-1)):
  raise ValueError('overlapping shop sections')
 result=[];cursor=0
 for at,(start,end,tag) in enumerate(spans):
  result.append(t[cursor:start])
  result.append(blocks[order[at]][2])
  cursor=end
 result.append(t[cursor:])
 return ''.join(result)

def ensure_containers(t,tags,anchor_tag):
 pattern=r'(^\['+re.escape(anchor_tag)+r'\][ \t]*\r?\n)'
 match=re.search(pattern,t,re.M)
 if not match:raise ValueError(('missing anchor section',anchor_tag))
 addition=''
 for tag in tags:
  if re.search(r'^\['+re.escape(tag)+r'\][ \t]*\r?\n',t,re.M):continue
  addition+='['+tag+']\n[/'+tag+']\n'
 if not addition:return t
 return t[:match.start()]+addition+t[match.start():]

def series_package_name(candidate):
 if candidate.get('native_series_evidence'):
  name=candidate['authoring']['name']
  # A colour label can follow the caption's own package word ("人偶剧院礼包·0号色");
  # appending a second one would read as two nested products.
  if not any(word in name for word in ('礼包','礼盒','套装')):name+='装扮礼包'
  jobs='/'.join(JOB_NAMES.get(job,job) for job in candidate['common_jobs'])
  return name+'['+jobs+']'
 name=candidate['series']
 if not name.endswith(('装扮','时装','套装')):name+='装扮'
 if candidate['edition']:name+='·'+candidate['edition']+'款'
 name+='礼包'
 jobs='/'.join(JOB_NAMES.get(job,job) for job in candidate['common_jobs'])
 return name+'['+jobs+']'

def native_alternative_slots(candidate):
 """The ids a native source itself lists for one slot under one displayed name."""
 evidence=candidate.get('native_series_evidence') or {}
 groups=candidate['authoring'].get('native_alternative_slots') or []
 if not groups:
  if candidate['authoring'].get('native_alternative_ids'):
   raise ValueError(('native alternative ids without their slots',candidate['candidate_id']))
  return []
 ids=[identifier for group in groups for identifier in group['avatar_ids']]
 if len(ids)!=len(set(ids)):raise ValueError(('native alternative ids repeat',candidate['candidate_id']))
 if not groups or not evidence.get('native_alternative_evidence'):
  raise ValueError(('native alternative slots without their display evidence',candidate['candidate_id']))
 delivered=collections.Counter(group['slot'] for group in candidate['slot_groups'] for _ in group['looks'])
 for group in groups:
  if delivered[group['slot']]!=len(group['avatar_ids']):
   raise ValueError(('native alternative slot does not match delivered pieces',candidate['candidate_id']))
  if len(group['avatar_ids'])<2:raise ValueError(('native alternative slot holds one piece',candidate['candidate_id']))
 for slot,count in delivered.items():
  if count>1 and not any(group['slot']==slot for group in groups):
   raise ValueError(('repeated slot without native evidence',candidate['candidate_id'],slot))
  if count>1 and count!=len(next(group['avatar_ids'] for group in groups if group['slot']==slot)):
   raise ValueError(('native alternative slot count differs',candidate['candidate_id'],slot))
 return ids


def policy_from_candidates(document,evidence_path,eligible_ids):
 """Keep approved business identities, not the full EQU evidence projection."""
 aliases={};series=[]
 def add_aliases(representative,equivalent):
  equivalent=set(equivalent)
  if representative not in equivalent or not equivalent<=eligible_ids:
   raise ValueError(('alias outside eligible avatar scope',representative))
  if len(equivalent)>1:
   key=tuple(sorted(equivalent))
   aliases.setdefault(key,[representative]+sorted(equivalent-{representative}))
 for group in document.get('existing_package_equivalent_coverage',[]):
  representative=group['representative_id']
  equivalent=set(group['equivalent_ids'])
  if not set(group['single_ids_to_relocate'])<=equivalent:
   raise ValueError(('withdrawal outside equivalent alias group',representative))
  add_aliases(representative,equivalent)
 for candidate in document.get('ready',[]):
  if candidate['blockers']:raise ValueError(('blocked named series',candidate['candidate_id']))
  authored=candidate['authoring'];ids=authored['avatar_ids']
  slotgroups=candidate['slot_groups']
  # The one-per-slot rule is relaxed only where the native source itself lists several
  # garments for one slot under one displayed name; that evidence must be present and
  # must describe exactly those extra ids. Every other candidate keeps the strict rule.
  merged=native_alternative_slots(candidate)
  merged_by_slot={group['slot']:group['avatar_ids'] for group in authored.get('native_alternative_slots') or []}
  if len(ids)!=len(set(ids)) or not set(ids)<=eligible_ids or not authored['common_jobs']:
   raise ValueError(('named series outside eligible avatar scope',candidate['candidate_id']))
  # One look per delivered garment: a native alternative slot contributes one look for
  # each garment it lists, every other slot exactly one.
  if [look['representative_id'] for group in slotgroups for look in group['looks']]!=ids:
   raise ValueError(('named series representatives do not match authoring',candidate['candidate_id']))
  for group in slotgroups:
   expected=len(merged_by_slot.get(group['slot'],[None]))
   if len(group['looks'])!=expected:
    raise ValueError(('named series has alternative looks in one slot',candidate['candidate_id']))
  if authored['transparent_padding_ids'] or candidate['artificial_padding_ids']:
   raise ValueError(('named series contains artificial padding or repeated slots',candidate['candidate_id']))
  # one_per_slot stays True wherever no slot repeats; a merged native slot declares False
  # and must be backed by the native evidence above.
  if not authored['one_per_slot'] and not merged:
   raise ValueError(('named series contains artificial padding or repeated slots',candidate['candidate_id']))
  if sorted(authored.get('native_alternative_ids') or [])!=sorted(merged):
   raise ValueError(('native alternative ids do not match the declared slots',candidate['candidate_id']))
  # A slot may repeat only for a declared native alternative group, and only as often as
  # that group lists garments; neither a missing nor an extra repeat is allowed.
  slots=[group['slot'] for group in slotgroups for _ in group['looks']]
  if len(slots)!=len(ids):
   raise ValueError(('named series repeats a slot without native evidence',candidate['candidate_id']))
  for slot in set(slots):
   if slots.count(slot)!=len(merged_by_slot.get(slot,[None])):
    raise ValueError(('named series repeats a slot without native evidence',candidate['candidate_id'],slot))
  pairs=[[identifier,1] for identifier in ids]
  if authored['package_data']!=pairs or authored['cs_display_only']!=pairs:
   raise ValueError(('named series preview differs from purchase',candidate['candidate_id']))
  equivalent={identifier for group in slotgroups for look in group['looks'] for identifier in look['equivalent_ids']}
  if not set(ids)<=equivalent or not equivalent<=eligible_ids:
   raise ValueError(('named series equivalents outside eligible scope',candidate['candidate_id']))
  if not set(candidate['single_ids_to_relocate_after_approval'])<=equivalent:
   raise ValueError(('named series withdrawal outside equivalent members',candidate['candidate_id']))
  for group in slotgroups:
   for look in group['looks']:add_aliases(look['representative_id'],look['equivalent_ids'])
  series.append({'outfit_id':authored['outfit_id'],'name':series_package_name(candidate),
   'avatar_ids':ids,'common_jobs':authored['common_jobs'],
   'natural_series_slots':candidate['natural_slots'],
   'native_alternative_slots':authored.get('native_alternative_slots') or []})
 return {'schema':1,'source_evidence':str(evidence_path),'named_series':series,
  'equivalent_avatar_ids':list(aliases.values()),
  'unpublished_review_candidates':len(document.get('review',[]))}

def merge_named_series(outfits,policy,priorpackages,eligible_ids):
 """Apply the formal content policy on every build, including ordinary rebuilds."""
 if policy['schema']!=1:raise ValueError('unsupported wardrobe catalog policy schema')
 result=list(outfits);keys={tuple(sorted(o['avatar_ids'])) for o in result}
 memberships=collections.defaultdict(set)
 for key,package in priorpackages.items():
  for identifier in key:memberships[identifier].add(package['sku'])
 covered=0;added=0;already_authored=0
 for entry in policy['named_series']:
  authored=dict(entry);ids=authored['avatar_ids'];key=tuple(sorted(ids))
  slots=authored['natural_series_slots']
  if len(ids)!=len(set(ids)) or not set(ids)<=eligible_ids or not authored['common_jobs']:
   raise ValueError(('named series outside eligible avatar scope',authored['outfit_id']))
  # The slot list is parallel to avatar_ids. A slot repeats only for a garment group the
  # native source itself lists for that one slot, and then only as often as that group.
  alternatives=authored.get('native_alternative_slots') or []
  repeats=len(ids)-len(set(slots))
  if len(slots)!=len(ids) or repeats!=sum(len(group['avatar_ids'])-1 for group in alternatives):
   raise ValueError(('named series repeated or missing slots',authored['outfit_id']))
  if any(ids.count(identifier)!=1 for identifier in ids):
   raise ValueError(('named series repeats an avatar id',authored['outfit_id']))
  for group in alternatives:
   if sum(1 for slot,identifier in zip(slots,ids) if slot==group['slot'] and identifier in group['avatar_ids'])!=len(group['avatar_ids']):
    raise ValueError(('named series native alternative slot does not match its ids',authored['outfit_id']))
  covering=set.intersection(*(memberships[identifier] for identifier in ids))
  if covering:
   covered+=1;continue
  if key in keys:
   already_authored+=1;continue
  authored['named_series_candidate_id']=authored['outfit_id']
  authored['slots']=[slot.removesuffix(' avatar') for slot in slots]
  result.append(authored);keys.add(key);added+=1
 package_ids={identifier for outfit in result for identifier in outfit['avatar_ids']}
 equivalent_ids=set()
 for group in policy['equivalent_avatar_ids']:
  if not group or group[0] not in package_ids or not set(group)<=eligible_ids:
   raise ValueError(('equivalent alias has no published representative',group[:2]))
  equivalent_ids.update(group)
 return result,equivalent_ids,{
  'ready_candidates':len(policy['named_series']),
  'ready_covered_by_existing_packages':covered,'ready_already_authored':already_authored,
  'new_named_series_packages':added,
  'equivalent_groups':len(policy['equivalent_avatar_ids']),
  'review_candidates_left_unpublished':policy['unpublished_review_candidates'],
 }

def main():
 global SCRIPT,OUT,ELIGIBLE,OUTFITS
 parser=argparse.ArgumentParser(description='Build the permanent avatar-only native Cera shop; defaults to a dry run.')
 parser.add_argument('--script-root',type=Path,required=True)
 parser.add_argument('--eligible',type=Path,required=True,help='derived registered player-avatar manifest; not a checked-in asset dump')
 parser.add_argument('--outfits',type=Path,required=True,help='validated outfit manifest produced by the source audit')
 parser.add_argument('--series-candidates',type=Path,help='reviewed current-EQU named series and exact-equivalent coverage; never publishes blocked review entries')
 parser.add_argument('--output',type=Path,required=True,help='task-local reports, before bytes, SKU bindings and sync paths')
 parser.add_argument('--apply',action='store_true');args=parser.parse_args()
 SCRIPT=args.script_root.resolve();OUT=args.output.resolve();ELIGIBLE=args.eligible.resolve();OUTFITS=args.outfits.resolve()
 if not (SCRIPT/'list/equipment.lst').is_file():raise ValueError('script-root must contain the live registered list/equipment.lst')
 OUT.mkdir(parents=True,exist_ok=True)
 started=time.time();eligible_bytes=ELIGIBLE.read_bytes();outfit_bytes=OUTFITS.read_bytes()
 eligible=json.loads(eligible_bytes.decode('utf-8-sig'));outfits=json.loads(outfit_bytes.decode('utf-8-sig'))
 byid={x['id']:x for x in eligible};assert len(byid)==len(eligible);eligible_ids=set(byid)
 path_by_id={x['id']:x['path'] for x in eligible}
 outfit_keys=[tuple(sorted(x['avatar_ids'])) for x in outfits]
 if len(set(outfit_keys))!=len(outfit_keys):raise ValueError('duplicate outfit item sets would alias a stable package SKU')
 for outfit in outfits:
  if outfit['missing_standard_slots'] or not outfit['one_per_slot']:raise ValueError(('incomplete outfit',outfit['outfit_id']))
  if outfit.get('transparent_padding_ids') and not outfit.get('whole_body_evidence'):raise ValueError(('unproven transparent padding',outfit['outfit_id']))
  ids=outfit['avatar_ids']
  if len(ids)!=len(set(ids)) or len(ids)<8 or not set(ids)<=eligible_ids:raise ValueError(('outfit outside eligible avatar scope',outfit['outfit_id'],sorted(set(ids)-eligible_ids)))
 live_price=read(SCRIPT/'etc/(r)cerashop.etc')
 old=rows(live_price,'dont trade avatar',14);oldbyid={r[1]:r for r in old}
 bindings=dict(oldbyid)
 priorpackages={}
 live_index=index(SCRIPT/'list/stackable.lst')
 for r in rows(live_price,'package',13):
  rel=live_index.get(r[1],'')
  if not rel.startswith('stackable/cash/wardrobe_sets/'):continue
  value=cells(section(read(SCRIPT/rel),'package data'))
  if len(value)%2 or not value or any(v!=1 for v in value[1::2]):raise ValueError(('invalid owned wardrobe wrapper',rel))
  ids=value[::2]
  key=tuple(sorted(ids))
  if key in priorpackages:raise ValueError(('current packages repeat an exact outfit set',rel))
  priorpackages[key]={'sku':r[0],'id':r[1],'path':rel,'name':r[7],'avatar_ids':ids}

 # The original native audit predates named-series additions. On later builds,
 # retain every already-published owned wrapper even when that audit lacks it.
 authored_keys=set(outfit_keys)
 for key,previous in priorpackages.items():
  if key in authored_keys:continue
  jobs=re.findall(r'\[([^]]+)\]',section(read(SCRIPT/previous['path']),'suitable job'))
  outfits.append({'outfit_id':'existing:'+str(previous['id']),'name':previous['name'],
   'avatar_ids':previous['avatar_ids'],'common_jobs':jobs,'missing_standard_slots':[],
   'one_per_slot':True,'transparent_padding_ids':[],'slots':[]})
  authored_keys.add(key)

 policy_path=Path(__file__).resolve().with_name('catalog_policy.json')
 series_bytes=None;policy_bytes=None;policy=None;series_report={};equivalent_package_ids=set()
 if args.series_candidates:
  series_bytes=args.series_candidates.read_bytes()
  document=json.loads(series_bytes.decode('utf-8-sig'))
  policy=policy_from_candidates(document,args.series_candidates.resolve(),eligible_ids)
  (OUT/'catalog_policy.json').write_text(json.dumps(policy,ensure_ascii=False,separators=(',',':')),encoding='utf8')
 elif policy_path.is_file():
  policy_bytes=policy_path.read_bytes();policy=json.loads(policy_bytes.decode('utf-8-sig'))
 else:
  raise ValueError('formal catalog_policy.json is required; supply reviewed --series-candidates to author it')
 if policy is not None:
  outfits,equivalent_package_ids,series_report=merge_named_series(outfits,policy,priorpackages,eligible_ids)

 # A pack already carries every piece it delivers, so those pieces are not
 # sold separately any more: the single-piece tab keeps only the leftovers.
 package_union=set()
 for outfit in outfits:package_union.update(outfit['avatar_ids'])
 package_union.update(equivalent_package_ids)
 stray=package_union-eligible_ids
 if stray:raise ValueError(('packaged item outside the audited single-piece scope',sorted(stray)[:8]))

 used=reserve_skus();nextpiece=4000000;nextpackage=7000000
 def alloc(kind):
  nonlocal nextpiece,nextpackage
  n=nextpiece if kind=='piece' else nextpackage
  while n in used:n+=1
  used.add(n)
  if kind=='piece':nextpiece=n+1
  else:nextpackage=n+1
  return n
 pieces=[]
 withdrawn=[]
 for item in sorted(eligible,key=lambda x:x['id']):
  if item['id'] in package_union:
   # Still obtainable through its pack; the SKU is retired but not reissued.
   withdrawn.append(item['id'])
   continue
  previous=bindings.get(item['id']);sku=previous[0] if previous else alloc('piece')
  kind=previous[2] if previous else (3 if item['type']=='[skin avatar]' else 4)
  pieces.append({'sku':sku,'id':item['id'],'kind':kind,'name':item['name'],'path':item['path']})
 cache={}
 variation=[None if o.get('named_series_candidate_id') else outfit_variation(o,path_by_id,cache) for o in outfits]
 name_by_id={item['id']:item['name'] for item in eligible}
 labels=[outfit_labels(o,name_by_id) for o in outfits]
 names,name_layers=assign_names(outfits,variation,labels)
 # Existing wrappers are already bought and stored by template ID. Preserve
 # their content and names; newly authored named series use explicit editions.
 for at,outfit in enumerate(outfits):
  previous=priorpackages.get(tuple(sorted(outfit['avatar_ids'])))
  if previous:names[at]=national_names.package_name(previous['id'],outfit['avatar_ids'],previous['name'])
  elif outfit.get('named_series_candidate_id'):names[at]=outfit['name']
 stackindex=live_index;nexttemplate=199800000
 package_rows=[];new_sources=[]
 for at,(outfit,name) in enumerate(zip(outfits,names)):
  ids=outfit['avatar_ids']
  previous=priorpackages.get(tuple(sorted(ids)))
  if previous:
   tid,sku,rel=previous['id'],previous['sku'],previous['path']
  else:
   while nexttemplate in stackindex:nexttemplate+=1
   if nexttemplate>=199900000:raise ValueError('dedicated wardrobe template range exhausted')
   tid=nexttemplate;nexttemplate+=1;sku=alloc('package')
   rel=f'stackable/cash/wardrobe_sets/{tid}.stk'
  jobs=outfit['common_jobs'];assert jobs
  icon_image,icon_frame=package_presentation.package_icon(tid,ids)
  pairs='\t'.join(str(v) for ident in ids for v in (ident,1))
  # Both native preview and purchase expansion consume the same outfit.
  body=('#PVF_File\n[name]\n\t'+quoted(name)+'\n[explain]\n\t'+quoted(f'购买后获得1套永久装扮（{len(ids)}件）。')+
   '\n[grade]\n\t1\n[rarity]\n\t2\n[usable job]\n\t[all]\n[/usable job]\n[attach type]\n\t[free]\n[minimum level]\n\t1\n'+
   '[icon]\n\t'+icon_image+'\n\t'+str(icon_frame)+'\n[stackable type]\n\t[usable cera package]\n\t0\n[move wav]\n\tBONE_TOUCH\n'+
   '[package data]\n\t'+pairs+'\n[/package data]\n[cs display only]\n\t'+pairs+'\n[/cs display only]\n'+
   # Native [usable cera package] items declare an explicit stack limit; an
   # absent block leaves the client to infer one, so state the audited value.
   '[stack limit]\n\t1\n'+
   '[suitable job]\n'+''.join('\t['+j+']\n' for j in jobs)+'[/suitable job]\n')
  package_rows.append({'sku':sku,'id':tid,'name':name,'path':rel,'avatar_ids':ids,'common_jobs':jobs,'source_outfit_id':outfit['outfit_id'],'main_variation':list(variation[at]) if variation[at] else None})
  if previous:
   current_body=(SCRIPT/rel).read_bytes().decode('utf-8')
   displayed=package_presentation.render_icon(current_body,tid,ids)
   displayed=national_names.render_name(displayed,name)
   if displayed!=current_body:new_sources.append((rel,displayed))
  else:new_sources.append((rel,body))
 all_skus=[r['sku'] for r in pieces+package_rows]
 if len(set(all_skus))!=len(all_skus):raise ValueError('duplicate product SKU')
 if len({r['id'] for r in package_rows})!=len(package_rows):raise ValueError('duplicate package template ID')
 mainrel='etc/(r)cerashop.etc';t=live_price
 for tag in ['avatar','avatar dye','item event','item second','item','item mod or ext','item period or contract','creature','item etc','premium','package related','purchasing limit','push cart limit','premium purchasing limit','multiple purchasing limit','gift disallowance','gift only','not stackable buy','recommended avatar list','immediately adaptive product','exceptional product price in first server','specific server type not sell','specific product mileage','mileage rate by category','specific cost','cashout item','auto open booster item','storage','visible storage','hide purchased limit item','special slot item','hide d day']:
  t=replace(t,tag,'')
 # Native layout keeps the tab containers in a fixed order. The live table put
 # [item second] before [item] and [creature] before [premium]; restoring the
 # native order keeps the client's tab enumeration stable.
 t=reorder(t,['avatar','dont trade avatar','avatar dye','item event','item','item second','premium','creature','package'])
 # The live table dropped the seventeen empty per-character/event tab
 # containers the native table still declares. They carry no rows, so
 # re-declaring them restores the native shape without adding merchandise.
 t=ensure_containers(t,['cain','diregie','siroco','prey','casillas','hilder','ruke','seria','anton','roxy','bakal','ozma','khazan','event1','event2','event3','starter'],'shop button list and sequence')
 direct=''.join('\t'+'\t'.join(map(str,[r['sku'],r['id'],r['kind'],0,0,500,0,0,0,0,-1,-1,-1]))+'\n\t\u0060\u0060\n' for r in pieces)
 package=''.join('\t'+'\t'.join(map(str,[r['sku'],r['id'],0,0,3000,0,0]))+'\n\t'+quoted(r['name'])+'\n\t0\t0\t-1\t-1\n\t\u0060\u0060\n' for r in package_rows)
 t=replace(t,'dont trade avatar',direct);t=replace(t,'package',package)
 t=replace(t,'shop button list and sequence','\thotandnew\n\tpackage\n\tavatar\n\texit\n')
 t=replace(t,'category event tag','\t0\t0\t0\t0\t0\t0\t0\n')
 # Use recognizable clothing families for the four evergreen banner links.
 # Do not promote arbitrary legacy test/reward wrapper names.
 featured=[]
 for hint in ('埃及神话','海军','婚礼','雪人'):
  hit=next((r for r in package_rows if hint in r['name'] and r not in featured),None)
  if hit:featured.append(hit)
 for r in package_rows:
  if len(featured)==4:break
  if r not in featured and '测试' not in r['name']:featured.append(r)
 if len(featured)!=4:raise ValueError('four distinct real outfit products are required for the native banner')
 t=replace(t,'hotnew sell ipg','\t'+'\t'.join(str(v) for r in featured for v in (r['sku'],6))+'\n')
 # Native flag zero hides the extra external URL link. Main banner clicks
 # resolve the actual product SKU (14089E310 / 14089D930).
 t=replace(t,'default promotion page','\t'+'\t'.join(str(v) for r,frame in zip(featured,[311,312,313,314]) for v in (r['sku'],frame,0,0))+'\n')
 # The filter table is both an input and an output of this build, so reading
 # it back to seed aliases would echo the previous run and never converge.
 # Aliases therefore come from an optional curated override file only and
 # otherwise repeat the product name, which makes reruns byte-identical.
 alias_path=OUT/'alias_overrides.json'
 overrides=json.loads(alias_path.read_text(encoding='utf-8')) if alias_path.is_file() else {}
 aliases={int(k):v for k,v in overrides.items()}
 f='#PVF_File\n[cera shop item info]\n'
 f+=''.join(f'\t{r["sku"]}\t{r["id"]}\n\t{quoted(r["name"])}\n\t{quoted(aliases.get(r["sku"],r["name"]))}\n' for r in pieces+package_rows)
 f+='[/cera shop item info]\n'
 mileage=read(SCRIPT/'etc/mileageshop.etc')
 for tag in ['purchasing limit','item second','item event','item','premium','creature','package','not stackable buy','recommended avatar list','immediately adaptive product']:
  mileage=replace(mileage,tag,'')
 planned=[(mainrel,t),('etc/cerashopfilter.dat',f),('etc/mileageshop.etc',mileage)]+new_sources
 added=[rel for rel,body in planned if not (SCRIPT/rel).exists()]
 modified=[rel for rel,body in planned if (SCRIPT/rel).exists() and (SCRIPT/rel).read_bytes()!=body.encode('utf8')]
 missing_index=[r for r in package_rows if r['id'] not in live_index]
 summary={'eligible_single_pieces':len(eligible),'single_pieces_on_sale':len(pieces),'pieces_withheld_into_packages':len(withdrawn),'existing_skus_retained':sum(r['id'] in oldbyid for r in pieces),'new_piece_skus':sum(r['id'] not in oldbyid for r in pieces),'outfit_packages':len(package_rows),'distinct_package_names':len(set(r['name'] for r in package_rows)),'name_layers':name_layers,'packs_with_series_name':sum(1 for x in labels if x['series']),'packs_with_main_piece_name':sum(1 for x in labels if x['main']),'new_package_templates':sum(r['id'] not in live_index for r in package_rows),'single_price_cera':500,'outfit_price_cera':3000,'single_kinds':dict(collections.Counter(r['kind'] for r in pieces)),'native_promotion_mode':0,'featured':[{'sku':r['sku'],'template':r['id'],'name':r['name'],'frame':frame} for r,frame in zip(featured,[311,312,313,314])],'source_hashes':{'eligible':hashlib.sha256(eligible_bytes).hexdigest(),'outfit_manifest':hashlib.sha256(outfit_bytes).hexdigest()},'planned_typed_bytes':len(t.encode('utf8'))+len(f.encode('utf8'))+sum(len(s.encode('utf8')) for _,s in new_sources),'seconds':round(time.time()-started,3),'applied':args.apply}
 summary['source_changes']={'added':len(added),'modified':len(modified),'unchanged':len(planned)-len(added)-len(modified),'index_appends':len(missing_index),'noop':not added and not modified and not missing_index}
 changed_paths=added+modified+(['list/stackable.lst'] if missing_index else [])
 summary['source_changes']['sync_paths']=len(changed_paths)
 catalog_plan={'new_packages':[r for r in package_rows if r['id'] not in live_index],
  'retained_package_templates':[r['id'] for r in package_rows if r['id'] in live_index],
  'withdrawn_single_ids':sorted(set(oldbyid)&package_union),
  'retained_single_ids':sorted(r['id'] for r in pieces),'changed_paths':changed_paths}
 (OUT/'catalog_plan.json').write_text(json.dumps(catalog_plan,ensure_ascii=False,separators=(',',':')),encoding='utf8')
 if policy is not None:
  summary['named_series']=series_report
  summary['named_series']['equivalent_ids_withheld']=len(equivalent_package_ids)
  summary['named_series']['current_singles_withheld']=len(set(oldbyid)&package_union)
  summary['named_series']['policy_source']='explicit_candidate_update' if args.series_candidates else str(policy_path)
  summary['named_series']['policy_bytes']=len(json.dumps(policy,ensure_ascii=False,separators=(',',':')).encode('utf8'))
 if args.apply:
  if ELIGIBLE.read_bytes()!=eligible_bytes or OUTFITS.read_bytes()!=outfit_bytes:raise ValueError('input manifest changed during generation; rerun with frozen source inputs')
  if args.series_candidates and args.series_candidates.read_bytes()!=series_bytes:raise ValueError('named series input changed during generation; rerun with frozen source inputs')
  if policy_bytes is not None and policy_path.read_bytes()!=policy_bytes:raise ValueError('formal catalog policy changed during generation; rerun with current policy')
  write(mainrel,t);write('etc/cerashopfilter.dat',f);write('etc/mileageshop.etc',mileage)
  for rel,body in new_sources:write(rel,body)
  # Other agents may append unrelated items; read the live list at commit time.
  snapshot('list/stackable.lst')
  indexpath=SCRIPT/'list/stackable.lst';current=read(indexpath);now=index(indexpath)
  assert all(r['id'] not in now or now[r['id']]==r['path'] for r in package_rows)
  addition=''.join('\t'+str(r['id'])+'\n\t'+r['path']+'\n' for r in package_rows if r['id'] not in now)
  with indexpath.open('a',encoding='utf8',newline='\n') as stream:
   if current and not current.endswith('\n'):stream.write('\n')
   stream.write(addition)
  (OUT/'stackable_index_append.txt').write_text(addition,encoding='utf8')
  (OUT/'paths.txt').write_text('\n'.join(changed_paths)+('\n' if changed_paths else ''),encoding='utf8')
  (OUT/'single_skus.json').write_text(json.dumps(pieces,ensure_ascii=False,separators=(',',':')),encoding='utf8')
  (OUT/'package_skus.json').write_text(json.dumps(package_rows,ensure_ascii=False,separators=(',',':')),encoding='utf8')
  if args.series_candidates:
   policy_path.write_text(json.dumps(policy,ensure_ascii=False,separators=(',',':')),encoding='utf8')
  # The client group table follows the packages actually written above.
  package_jobs.write_header(package_rows,SCRIPT,Path(__file__).resolve().parents[4]/'补丁合集/cashshop/package_job_groups.h')
 summary['seconds']=round(time.time()-started,3)
 report=json.dumps(summary,ensure_ascii=False,indent=2)
 (OUT/'build_report.json').write_text(report,encoding='utf8')
 (OUT/('apply_report.json' if args.apply else 'dry_run_report.json')).write_text(report,encoding='utf8')
 print(json.dumps(summary,ensure_ascii=False,indent=2))

if __name__=='__main__':main()
