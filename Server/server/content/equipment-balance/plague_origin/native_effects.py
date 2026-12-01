"""Native Plague jewelry effects that do not choose the ailment damage base.

The final author combines these blocks with the separately resolved poison,
bleeding and three-piece damage consumers before touching the script tree.
"""

DEFENSE = 963285
SPEED = 963286


def _tag(name, *values):
    return '[' + name + ']\n' + ''.join('\t' + str(value) + '\n' for value in values)


def _block(condition, target, action):
    return ('[if]\n' + condition + '[/if]\n[then]\n' +
            _tag('target', *target) + action + '[/then]\n')


def _hit(status, cooldown=None):
    result = _tag('attack success', 1) + _tag('target active status', status)
    return result + (_tag('cooltime', cooldown) if cooldown else '')


def necklace_debuff():
    return _block(_hit('poison'), ('enemy', -1),
                  _tag('duration', 5000) + _tag('appendage', DEFENSE))


def bracelet_heal():
    return _block(_hit('bleeding', 3000), ('myself', -1),
                  _tag('restore', 'hp', '%', '3\t0'))


def ring_speed():
    return _block(_hit('any'), ('myself', -1),
                  _tag('equipment duration', 5000) + _tag('appendage', SPEED))


def ring_slow():
    # The existing ring uses a 6000 ms internal cooldown.
    condition = _tag('attack success', 1) + _tag('cooltime', 6000)
    action = (_tag('probability', 100) + _tag('duration', 5000) +
              _tag('active status', 'slow', 150, 20, 20))
    return _block(condition, ('enemy', -1), action)


def set_resistance():
    condition = (_tag('time', '500\t1\t500') +
                 _tag('stat change', 'hp', '>', '%', 0))
    action = _tag('stat by condition', 'all activestatus resistance', '+', -50)
    return _block(condition, ('all enemy', 500), action)


def _status(names, values, flags, buff):
    return ('#PVF_File\n[type]\n\tchange status\n[duration]\n\t5000\n'
            f'[buff]\n\t{buff}\n[max overlap]\n\t1\n[create limit count]\n\t1\n'
            '[renewal appendage]\n\t1\n[string data]\n' +
            ''.join('\t`' + name + '`\n' for name in names) +
            '[/string data]\n[int data]\n\t' + '\t'.join(map(str, flags)) +
            '\n[/int data]\n[float data]\n\t' + '\t'.join(f'{value:.1f}' for value in values) +
            '\n[/float data]\n')


def payloads():
    return {
        DEFENSE: _status(('equipment physical defense rate',
                          'equipment magical defense rate'), (-15, -15), (1, 1), 0),
        SPEED: _status(('attack speed', 'cast speed', 'move speed'),
                       (200, 200, 200), (0, 0, 0), 1),
    }
