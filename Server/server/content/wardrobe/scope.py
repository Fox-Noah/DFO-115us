"""Finalize sparse native outfits using real equipment slots and hide-equipment fields."""
STANDARD_SLOTS = {'hat','hair','face','breast','coat','pants','waist','shoes'}


def finalize_scope(candidates, equips, eligible_ids):
    kept, excluded = [], []
    for o in candidates:
        missing = STANDARD_SLOTS - {equips[i]['slot'] for i in o['original_avatar_ids']}
        parts = [equips[i] for i in o['original_avatar_ids']]
        hidden = {slot for e in parts for slot in e.get('hide_equipment', [])}
        reason = None
        if not set(o['avatar_ids']) <= eligible_ids:
            reason = 'contains_system_default_or_ineligible_avatar'
        elif missing - hidden:
            reason = 'missing_body_slots_without_native_whole_body_evidence'
        elif o['missing_standard_slots']:
            reason = 'no_compatible_native_transparent_avatar'
        if reason:
            excluded.append({'outfit_id':o['outfit_id'],'key':o['key'],'reason':reason,
                             'original_avatar_ids':o['original_avatar_ids'],
                             'missing_slots':sorted(missing),'uncovered_slots':sorted(missing-hidden),
                             'sources':o['sources']})
            continue
        if o['transparent_padding_ids']:
            o['whole_body_evidence'] = {
                'kind':'native_hide_equipment_covers_every_missing_standard_slot',
                'missing_slots':sorted(missing),'explicit_hidden_missing_slots':sorted(missing & hidden),
                'covering_parts':[{k:e.get(k) for k in ('id','path','slot','name','hide_equipment')}
                                  for e in parts if set(e.get('hide_equipment',[])) & missing],
                'uncovered_slots':[],
                'consumer':'115US native equipment [hide equipment] slot visibility table',
                'source':o['sources'][0],
            }
        kept.append(o)
    return kept, excluded
