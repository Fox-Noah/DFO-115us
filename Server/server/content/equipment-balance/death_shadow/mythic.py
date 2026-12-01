"""Generate the approved mythic option groups for guarded injection.

Ten ranks retain the original 1..10 relative-quality positions of existing
instances.  The target equipment switches to separate group IDs on delivery.
"""
from pathlib import Path

ROOT = Path(__file__).resolve().parent
OUT = ROOT / 'myth-candidates' / 'etc' / 'customability' / 'mythoptions'


def rank_values(low, high):
    return [low + ((high - low) * n + 4) // 9 for n in range(10)]


def parameter(effect, basic, detail):
    return ('#PVF_File\n[parameter]\n[custom grade]\n\tD\n'
            '[if]\n[time]\n\t500\t1\t0\n[/if]\n[then]\n[target]\n\tmyself\n\t-1\n'
            '[equipment duration]\n\t0\n' + effect + '[/then]\n'
            '[parameter basic explain]\n\t`' + basic + '`\n'
            '[parameter detail explain]\n\t`' + detail + '`\n[/parameter]\n')


def write_group(name, low, high, kind):
    folder = OUT / name
    folder.mkdir(parents=True, exist_ok=True)
    listing = ['#PVF_File']
    for rank, value in enumerate(rank_values(low, high), 1):
        if kind == 'critical':
            effect = f'[stat by condition]\n\tadd increase critical damage\n\t%\n\t{value}\n'
            basic = f'暴击时，伤害额外提高#{value}%%#'
            detail = f'{basic} ({low}%%~{high}%%)'
        elif kind == 'dark':
            effect = f'[add absolute damage buff]\n\t0\n\tdark\n\t%\n\t{value}\n'
            basic = f'攻击时，附加#{value}%%#的暗属性伤害。'
            detail = f'{basic} ({low}%%~{high}%%)'
        else:
            effect = ''.join(f'[stat by condition]\n\t{x} speed\n\t+\n\t{value * 10}\n'
                             for x in ('attack', 'cast', 'move'))
            basic = f'攻击、施法、移动速度提高#{value}%%#'
            detail = f'{basic} ({low}%%~{high}%%)'
        file = f'{name}_{rank}.etc'
        (folder / file).write_text(parameter(effect, basic, detail), encoding='utf8', newline='\n')
        listing.extend((f'\t{rank}', f'\t{name}/{file}'))
    (OUT / f'{name}.lst').write_text('\n'.join(listing) + '\n', encoding='utf8', newline='\n')


if __name__ == '__main__':
    write_group('local_shadow_critical', 25, 50, 'critical')
    write_group('local_shadow_dark', 10, 20, 'dark')
    write_group('local_shadow_speed', 15, 30, 'speed')
    print('Prepared three mythic groups with ten preserved quality positions each.')
