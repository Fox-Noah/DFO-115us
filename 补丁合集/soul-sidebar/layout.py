"""Update the two soul-sidebar XUI sources; the normal PVF sync owns packing."""
from pathlib import Path
import argparse
import re
import zipfile
import xml.etree.ElementTree as ET

PATHS = ["ui/soulstorage/newsoulstoragemain.xui", "ui/submaterial/submaterialchoice.xui"]


def set_attrs(tag: str, values: dict[str, str]) -> str:
    for name, value in values.items():
        pattern = r'\b' + re.escape(name) + r'="[^"]*"'
        attribute = f'{name}="{value}"'
        if re.search(pattern, tag):
            tag = re.sub(pattern, lambda _: attribute, tag)
        else:
            end = tag.rfind('/>') if tag.endswith('/>') else tag.rfind('>')
            tag = tag[:end].rstrip() + ' ' + attribute + ' ' + tag[end:]
    return tag


def control(text: str, identifier: str, values: dict[str, str]) -> str:
    pattern = r'<\w+\b(?=[^>]*\bID="STR:' + re.escape(identifier) + r'")[^>]*>'
    text, count = re.subn(pattern, lambda match: set_attrs(match[0], values), text)
    if count != 1:
        raise ValueError(f'expected one {identifier} control, got {count}')
    return text


def transform(path: str, text: str) -> str:
    if path == PATHS[0]:
        text, count = re.subn(r'<POPUPWINDOW\b[^>]*>',
                             lambda match: set_attrs(match[0], {'Size': 'VECTOR:80, 180'}), text)
        if count != 1:
            raise ValueError('expected one soul popup')
        # Frame 83 is 32x33. CNBoardImage consumes explicit image scales in
        # addition to its logical size; Size alone left the old frame tiny.
        pattern = (r'<(?:CNBoardImage|CNUIControlImage)\b(?=[^>]*\bID="STR:1000")'
                   r'[^>]*>.*?</(?:CNBoardImage|CNUIControlImage)>')
        match = re.search(pattern, text, re.S)
        if not match:
            raise ValueError('soul background control not found')
        block = match[0]
        opening = re.match(r'<[^>]+>', block)[0]
        frame = set_attrs(re.sub(r'^<\w+', '<CNBoardImage', opening), {
            'ImagePack': 'STR:Interface/NinePatch_Resource/NinePatch_Resource.img',
            'BoardDrawType': 'STR:SCALE', 'IsNinePatch': 'BOOL:true',
            'ImageXScale': 'NUM:2.437500', 'ImageYScale': 'NUM:5.484848',
            'NinePatchAreaXNum': 'NUM:1', 'NinePatchAreaX_0': 'VECTOR:2, 30',
            'NinePatchAreaYNum': 'NUM:1', 'NinePatchAreaY_0': 'VECTOR:2, 31',
            'Pos': 'VECTOR:1, -2', 'Size': 'VECTOR:78, 181', 'imageIndex': 'NUM:83',
        })
        block = frame + block[len(opening):]
        block = re.sub(r'</(?:CNBoardImage|CNUIControlImage)>$', '</CNBoardImage>', block)
        block, count = re.subn(r'<CNUIControlText\b[^>]*>', lambda match: set_attrs(match[0], {
            'Pos': 'VECTOR:1, 5', 'Size': 'VECTOR:76, 11',
            'string': 'STR:灵魂', 'stringLenth': 'NUM:76',
        }), block)
        if count != 1:
            raise ValueError('expected one soul title')
        exemplar = re.search(r'<CNUIControlImage\b(?=[^>]*\bID="STR:img_menu_highlight_6")[^>]*>', block)[0]
        for index in (7, 8):
            if f'ID="STR:img_menu_highlight_{index}"' not in block:
                extra = exemplar.replace('highlight_6"', f'highlight_{index}"')
                block = block.replace('</CNBoardImage>', '            ' + extra + '\r\n        </CNBoardImage>')
        for index in range(9):
            if index < 7:
                x, y = 30 * (index % 2), 8 + 30 * (index // 2)
            else:
                x, y = 30 * (index - 7), 134
            block = control(block, f'img_menu_highlight_{index}', {'Pos': f'VECTOR:{x}, {y}'})
        text = text[:match.start()] + block + text[match.end():]
        text = control(text, 'PosNewSoulStartAndHeightGap', {'Pos': 'VECTOR:10, 14', 'Size': 'VECTOR:21, 30'})
        text = control(text, 'PosBrilStartAndHeightGap', {'Pos': 'VECTOR:10, 140', 'Size': 'VECTOR:21, 30'})
    elif path == PATHS[1]:
        text = control(text, 'OffsetNewSoulStorage', {'Pos': 'VECTOR:0, 223'})
        text = control(text, '1002', {'ButtonName': 'STR:灵魂'})
        # Native construction still needs the retired button. The component
        # hides it again whenever native selection rewrites visibility.
        text = control(text, '1001', {
            'IsVisible': 'BOOL:false', 'IsEnable': 'BOOL:false', 'IsMouseEventIgnored': 'BOOL:true',
        })
    else:
        raise ValueError('unexpected layout: ' + path)
    ET.fromstring(text.rstrip('\x00\r\n'))
    return text


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--script', type=Path, required=True)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--apply', action='store_true')
    args = parser.parse_args()
    originals, edited = {}, {}
    for relative in PATHS:
        raw = (args.script / relative).read_bytes()
        originals[relative] = raw
        edited[relative] = transform(relative, raw.decode('utf-16le')).encode('utf-16le')
    changed = [path for path in PATHS if originals[path] != edited[path]]
    if args.apply and changed:
        args.work.mkdir(parents=True, exist_ok=True)
        before = args.work / 'xui-before.zip'
        if before.exists():
            raise SystemExit('refusing to replace source recovery: ' + str(before))
        with zipfile.ZipFile(before, 'w', zipfile.ZIP_DEFLATED) as archive:
            for relative, raw in originals.items():
                archive.writestr(relative, raw)
        for relative in changed:
            (args.script / relative).write_bytes(edited[relative])
        (args.work / 'paths.txt').write_text('\n'.join(changed) + '\n', encoding='utf-8')
    print(f'validated {len(edited)} XUI sources; changed={len(changed)}; apply={args.apply}')


if __name__ == '__main__':
    main()
