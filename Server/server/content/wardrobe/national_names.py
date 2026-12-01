"""Accepted Chinese names joined through CN appearance and package contents."""
import json
import re
from pathlib import Path

_path = Path(__file__).with_name('national_name_overrides.json')
_data = json.loads(_path.read_text(encoding='utf-8')) if _path.is_file() else {}

def appearance_key(text):
    def value(tag):
        match = re.search(r'^\[' + re.escape(tag) + r'\][ \t]*\r?\n(.*?)(?=^\[|\Z)', text, re.M | re.S)
        return match[1].strip() if match else ''
    job = value('animation job').strip('[]`').lower()
    kind = value('equipment type').splitlines()
    slot = kind[0].strip('[]`').replace(' avatar', '').lower() if kind else ''
    variation = re.findall(r'-?\d+', value('variation'))
    return '|'.join([job, slot, *variation[:2]]) if job and len(variation) >= 2 else None

def avatar_name(identifier, text):
    entry = _data.get('avatars', {}).get(str(identifier))
    if entry and entry['key'] == appearance_key(text):
        return entry['name']
    return None

def package_name(identifier, avatar_ids, fallback):
    entry = _data.get('packages', {}).get(str(identifier))
    if entry and entry['avatar_ids'] == sorted(avatar_ids):
        return entry['name']
    return fallback

def render_name(text, name):
    pattern = r'(^\[name\][ \t]*\r?\n[ \t]*)`[^`]*`'
    result, count = re.subn(pattern, lambda match: match[1] + '`' + name + '`', text, count=1, flags=re.M)
    if count != 1:
        raise ValueError('expected one quoted wardrobe [name] value')
    return result
