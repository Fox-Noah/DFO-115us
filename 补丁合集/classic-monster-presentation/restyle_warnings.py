"""Reuse the original DNF magic circle in ANI; suppress generic red carpets.

NPK data is read by npkutil only. No new artwork or NPK mutation is needed.
The ANI image matrix is refitted to the original cropped image bounds. Frame
timing, interpolation, sounds, attack boxes, ACT triggers and hit data survive.
"""
import argparse
import collections
import gzip
import json
from pathlib import Path
import re

CLASSIC = 'Common/CommonEffect/TerribleMagicCursor.img'
SIMPLE = re.compile(r'\[CREATE SIMPLE WARNING\](.*?)\[/CREATE SIMPLE WARNING\]\r?\n?', re.I | re.S)
FRAMES = re.compile(r'(?m)^\[FRAME\d+\]')
RED_PALETTES = {'red', 'clositer_red', 'dusky_red', 'borderline_red', 'asrahan_red',
                'foa_red', 'ergon_red', 'templeofdeath_red', 'joongcheon_red', 'moonlake_red',
                'venus', 'delezie', 'memory_of_feat_ii', 'memoryoffeat2', 'juris_rectangular_2phase'}
NONRED_PALETTES = {'blue', 'yellow', 'green', 'violet', 'shadow', 'borderline_yello',
                   'borderline_purple', 'borderline_green', 'asrahan_white', 'asrahan_black',
                   'foa_green', 'joongcheon_yellow', 'guide_white', 'juris_rectangular',
                   'juris_admire', 'juris_despair', 'juris_2phase', 'warning_inactive',
                   'starsky_grey', 'gray', 'white', 'black', 'none'}


def red_simple_warning(match):
    color = field(match[1], 'COLOR')
    key = color[1].strip().strip('`').lower() if color else 'red'
    # Actual color-table entries Venus/Delezie/Memory use the same red floor
    # RGB as Asrahan_Red. Preserve the authored safe/non-red palettes; unknown
    # placeholder colors cannot provide an intentional non-red warning.
    return key in RED_PALETTES or key.endswith('_red') or key not in NONRED_PALETTES


def field(text, name):
    return re.search(r'(?im)^\[' + re.escape(name) + r'\]\r?\n([^\[]*)', text)


def numbers(text, name, default):
    m = field(text, name)
    if not m:
        return default
    if 'RAW\t' in m[1]:
        raise ValueError('expression field: ' + name)
    return [float(x) for x in m[1].split()]


def set_field(text, name, values):
    nl = '\r\n' if '\r\n' in text else '\n'
    def render(value):
        out = format(value, '.9g') if isinstance(value, float) else str(value)
        if name == 'IMAGE RATE' and not any(c in out.lower() for c in '.e'):
            out += '.0'
        return out
    rendered = '\t' + '\t'.join(render(x) for x in values) + nl
    m = field(text, name)
    if m:
        return text[:m.start(1)] + rendered + text[m.end(1):]
    # Add a rendering field immediately after the frame heading.
    end = text.index('\n') + 1
    return text[:end] + '[' + name + ']' + nl + rendered + text[end:]


def red_tint(rgba):
    r, g, b = rgba[:3]
    return r >= g * 1.2 and r >= b * 1.2 and r > 0


def neutral_tint(rgba):
    return max(rgba[:3]) - min(rgba[:3]) <= 2


def rewrite_ani(before, assets, counts):
    m = re.search(r'(?im)^\[IMAGE PATH\]\r?\n(.*?)^\[/IMAGE PATH\]', before, re.S)
    if not m:
        return before
    image_paths = [v.strip().strip('`').lower().replace('\\', '/') for v in m[1].splitlines() if v.strip()]
    if not any(p in assets for p in image_paths):
        return before
    starts = list(FRAMES.finditer(before))
    if not starts:
        return before
    header = before[:starts[0].start()]
    result = []
    added = False
    new_index = len(image_paths)
    original_frames = [before[s.start():starts[i+1].start() if i+1 < len(starts) else len(before)]
                       for i, s in enumerate(starts)]
    # Invisible keys still supply transform endpoints to interpolation. They
    # must use the same fitted coordinate system as the adjacent visible key.
    references = []
    last = None
    for ordinal, frame in enumerate(original_frames):
        image = numbers(frame, 'IMAGE EX', None)
        if image and len(image) == 2 and image[0] >= 0:
            last = (*map(int, image), ordinal)
        references.append(last)
    following = None
    for i in range(len(original_frames)-1, -1, -1):
        image = numbers(original_frames[i], 'IMAGE EX', None)
        if image and len(image) == 2 and image[0] >= 0:
            following = (*map(int, image), i)
        if references[i] is None:
            references[i] = following
    for i, start in enumerate(starts):
        frame = original_frames[i]
        try:
            image = numbers(frame, 'IMAGE EX', None)
            if image is None or len(image) != 2 or references[i] is None:
                result.append(frame)
                continue
            hidden = image[0] < 0
            slot, index, reference_ordinal = references[i]
            if slot >= len(image_paths) or image_paths[slot] not in assets:
                result.append(frame)
                continue
            asset = assets[image_paths[slot]]
            tint = numbers(frame, 'RGBA', [255, 255, 255, 255])
            reference_tint = numbers(original_frames[reference_ordinal], 'RGBA', [255,255,255,255]) if hidden else tint
            # Blue/green/violet/safe-area variants retain their existing artwork.
            if not (red_tint(reference_tint) or
                    (not asset.get('neutral_requires_red_tint') and neutral_tint(reference_tint))):
                counts['nonred_frames_retained'] += 1
                result.append(frame)
                continue
            geo = asset.get('geometry')
            if geo and not 0 <= index < geo['frame_count']:
                # Some old fully transparent keys point beyond the IMG's frame
                # table. Keep them invisible without inventing frame geometry.
                frame = set_field(frame, 'IMAGE EX', [-1, 0])
                counts['invalid_image_keys_hidden'] += 1
                result.append(frame)
                continue
            circle = 'circle' in image_paths[slot] and geo is not None
            ring = circle
            if ring:
                ring = index in (0, 1, 3) if geo['frame_count'] == 7 else index < 12
            if not ring:
                frame = set_field(frame, 'IMAGE EX', [-1, 0])
                if not hidden:
                    counts['carpet_frames_hidden'] += 1
            if circle:
                info = geo['frames'][index]
                w, h = info['w'], info['h']
                old_pos = numbers(frame, 'IMAGE POS', [0, 0])
                old_rate = numbers(frame, 'IMAGE RATE', [1, 1])
                if len(old_pos) != 2 or len(old_rate) != 2 or w <= 0 or h <= 0:
                    raise ValueError('unsupported image geometry')
                # The four stable classic ring frames all have the same crop:
                # 152x46 at (20,37); original origin is (-96,-60).
                centre = [info['base_x'] + w/2, info['base_y'] + h/2]
                pos = [round((old_pos[0]+centre[0])*152/w - 96),
                       round((old_pos[1]+centre[1])*46/h - 60)]
                rate = [old_rate[0]*w/152, old_rate[1]*h/46]
                pulse = (0, 1, 2, 3, 3, 3, 3, 3, 3, 2, 1, 0)
                classic_frame = 3 if geo['frame_count'] == 7 else pulse[min(index, 11)]
                if ring and not hidden:
                    frame = set_field(frame, 'IMAGE EX', [new_index, classic_frame])
                frame = set_field(frame, 'IMAGE POS', pos)
                frame = set_field(frame, 'IMAGE RATE', rate)
                # Remove the red multiplier, retaining opacity and intensity.
                if red_tint(tint) or neutral_tint(tint):
                    intensity = max(tint[:3])
                    frame = set_field(frame, 'RGBA', [intensity, intensity, intensity, tint[3]])
                effect = field(frame, 'GRAPHIC EFFECT')
                if effect:
                    frame = frame[:effect.start(1)] + '\tLINEARDODGE\n' + frame[effect.end(1):]
                else:
                    frame = set_field(frame, 'GRAPHIC EFFECT', ['LINEARDODGE'])
                if ring and not hidden:
                    added = True
                    counts['circle_frames_restyled'] += 1
                else:
                    counts['invisible_circle_endpoints_fitted'] += 1
        except (ValueError, IndexError):
            counts['expression_frames_retained'] += 1
        result.append(frame)
    if added:
        nl = '\r\n' if '\r\n' in header else '\n'
        header = header.replace('[/IMAGE PATH]', '\t' + CLASSIC + nl + '[/IMAGE PATH]', 1)
    after = header + ''.join(result)
    # Non-rendering events and timing must be byte-identical.
    for tag in ('DELAY', 'INTERPOLATION', 'ATTACK BOX', 'DAMAGE BOX', 'PLAY SOUND', 'LOOP', 'FRAME MAX'):
        pattern = r'(?im)^\[' + tag + r'\]\r?\n[^\[]*'
        assert re.findall(pattern, before) == re.findall(pattern, after), tag
    return after


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--root', type=Path, required=True)
    p.add_argument('--task', type=Path, required=True)
    p.add_argument('--assets', type=Path, default=Path(__file__).with_name('warning_assets.json'))
    p.add_argument('--apply', action='store_true')
    args = p.parse_args()
    assets = json.loads(args.assets.read_text('utf-8'))
    counts = collections.Counter()
    paths = []
    before_out = args.task / ('warning_source_before.jsonl.gz' if args.apply else 'warning_plan_before.jsonl.gz')
    with gzip.open(before_out, 'xt', encoding='utf-8') as receipt:
        for group, filename in (('ani', 'warning_ani_source_paths.txt'), ('act', 'warnings_source_paths.txt')):
            for name in (args.task/filename).read_text('utf-8').splitlines():
                path = args.root/name.replace('\\', '/')
                # Shared templates also render the non-red native warning
                # palettes. Red SIMPLE warnings are suppressed at their call
                # sites; these templates remain available for safe indicators.
                if group == 'ani' and '/contents/system/systemsimplewarning/' in path.as_posix().lower():
                    continue
                before = path.read_bytes().decode('utf-8')
                if group == 'ani':
                    after = rewrite_ani(before, assets, counts)
                else:
                    def remove_red(m):
                        if red_simple_warning(m):
                            counts['simple_red_warnings_removed'] += 1
                            return ''
                        return m[0]
                    after = SIMPLE.sub(remove_red, before)
                    # BEHAVIOR numbering and attack trigger control survive.
                    assert before.count('[BEHAVIOR]') == after.count('[BEHAVIOR]')
                if after != before:
                    relative = path.relative_to(args.root).as_posix().removeprefix('script/')
                    receipt.write(json.dumps({'path': relative, 'before': before}, ensure_ascii=False) + '\n')
                    paths.append(relative)
                    counts[group + '_files'] += 1
                    if args.apply:
                        path.write_bytes(after.encode('utf-8'))
    (args.task/'warning_paths.txt').write_text('\n'.join(paths)+'\n', 'utf-8')
    report = {'applied': args.apply, 'counts': dict(counts), 'paths': len(paths),
              'before_bytes_compressed': before_out.stat().st_size, 'artwork': CLASSIC}
    (args.task/'warning_result.json').write_text(json.dumps(report, indent=2)+'\n', 'utf-8')
    print(json.dumps(report))


if __name__ == '__main__':
    main()
