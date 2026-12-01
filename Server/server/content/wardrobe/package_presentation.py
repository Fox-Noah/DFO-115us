"""Apply reviewed static icons to the existing wardrobe package definitions."""
import argparse
from functools import lru_cache
import json
from pathlib import Path
import re
import zipfile

ICON_SOURCE = Path(__file__).with_name('package_icons.json')


@lru_cache(maxsize=1)
def icon_bindings():
    source = json.loads(ICON_SOURCE.read_text(encoding='utf-8-sig'))
    if source['schema'] != 1:
        raise ValueError('unsupported package icon schema')
    return source['bindings']


def package_icon(template_id, avatar_ids):
    binding = icon_bindings().get(str(template_id))
    if binding is None:
        raise ValueError(f'{template_id}: select an actual package icon in package_icons.json')
    image, frame, member_id, _native_source_id = binding
    if member_id not in avatar_ids:
        raise ValueError(f'{template_id}: icon representative is outside package contents')
    return image, frame


def render_icon(text, template_id, avatar_ids):
    image, frame = package_icon(template_id, avatar_ids)
    newline = '\r\n' if '\r\n' in text else '\n'
    pattern = r'(?m)^\[icon\]\r?\n\t[^\r\n]*\r?\n\t\d+(?:\r?\n|\Z)'
    matches = list(re.finditer(pattern, text))
    if len(matches) != 1:
        raise ValueError(f'{template_id}: expected one static icon block')
    block = '[icon]' + newline + '\t' + image + newline + '\t' + str(frame) + newline
    found = matches[0]
    return text[:found.start()] + block + text[found.end():]


def apply(script_root, output, write):
    output.mkdir(parents=True, exist_ok=True)
    changed = []
    for key in sorted(icon_bindings(), key=int):
        relative = f'stackable/cash/wardrobe_sets/{key}.stk'
        path = script_root / relative
        before = path.read_bytes()
        text = before.decode('utf-8')
        contents = re.search(r'(?ms)^\[package data\]\r?\n(.*?)^\[/package data\]', text)
        if contents is None:
            raise ValueError(f'{key}: package contents missing')
        numbers = [int(value) for value in re.findall(r'\d+', contents[1])]
        after = render_icon(text, int(key), numbers[::2]).encode('utf-8')
        if before != after:
            changed.append((relative, before, after))
    if write and changed:
        with zipfile.ZipFile(output / 'package-icons-before.zip', 'a', compression=zipfile.ZIP_DEFLATED) as archive:
            saved = set(archive.namelist())
            for relative, before, after in changed:
                if relative not in saved:
                    archive.writestr(relative, before)
                (script_root / relative).write_bytes(after)
    paths = [relative for relative, _before, _after in changed]
    (output / 'package-icon-paths.txt').write_text(''.join(p + '\n' for p in paths), encoding='utf-8')
    result = {'packages': len(icon_bindings()), 'modified': len(paths), 'applied': write}
    (output / 'package-icon-apply.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(result, ensure_ascii=False))


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--script-root', type=Path, required=True)
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--apply', action='store_true')
    args = parser.parse_args()
    apply(args.script_root.resolve(), args.output.resolve(), args.apply)
