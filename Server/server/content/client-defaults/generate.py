"""Generate the two consumers from anonymous, publishable setting defaults."""
from pathlib import Path
import json

SOURCE = Path(__file__).resolve().parent
SERVER = SOURCE.parent.parent
DEFAULTS = json.loads((SOURCE / 'defaults.json').read_text(encoding='utf-8'))
if DEFAULTS.get('schema') != 1 or set(DEFAULTS) != {'schema', 'common', 'account', 'character'}:
    raise RuntimeError('Invalid client defaults author.')
ROSTER_RULES = SERVER / 'work/dfo-lan/configs/character-rules.odyssey-release.json'
roster = json.loads(ROSTER_RULES.read_text(encoding='utf-8'))
base = roster['max_characters']
bonus = roster['default_character_slots_bonus']
maximum = roster['native_max_characters']
if (any(type(value) is not int for value in [base, bonus, maximum])
        or base < 1 or bonus < 0 or base + bonus != maximum or maximum > 65534):
    raise RuntimeError('Character slot author does not match the declared native maximum.')
runtime_defaults = dict(DEFAULTS)
runtime_defaults['roster'] = {'base_characters': base, 'target_bonus': bonus,
                              'native_max_characters': maximum}
for target, data in [
    (SERVER / 'work/dfo_probe_tools/client-defaults.json', runtime_defaults),
    (SERVER / 'work/dfo-lan/internal/game/protocol/templates/client-option-defaults.json',
     {key: DEFAULTS[key] for key in ['schema', 'account', 'character']}),
]:
    raw = (json.dumps(data, ensure_ascii=False, indent=2) + '\n').encode('utf-8')
    target.write_bytes(raw)
    print(target.relative_to(SERVER).as_posix())
