"""Awakening progression levels; original skill identities stay unchanged."""
import json
from pathlib import Path


def load(path=None):
    source = Path(path) if path is not None else Path(__file__).with_name('awakening-levels.json')
    config = json.loads(source.read_text(encoding='utf8'))
    for slot in config['equipment_slots']:
        slot['minimum_level'] = config['equipment_minimum_level']
    return config


def required_level(original_level):
    return next(row['minimum_level'] for row in load()['stages']
                if row['original_active_level'] == original_level)
