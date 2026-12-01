"""Check real XUI geometry against native 28px controls and the approved budget."""
from pathlib import Path
import argparse
import importlib.util
import itertools
import re
import unittest
import xml.etree.ElementTree as ET
import zipfile

ROOT = Path(__file__).resolve().parents[3]
LAYOUT = Path(__file__).resolve().parents[1] / 'layout.py'
PATHS = ('ui/soulstorage/newsoulstoragemain.xui', 'ui/submaterial/submaterialchoice.xui')
BEFORE = ROOT / '知识区/归档/任务区必要原证/世界掉落与等级同步_20261022/灵魂侧栏布局修正/xui-before.zip'


def pair(node, attribute):
    return tuple(float(value.strip()) for value in node.attrib[attribute].split(':', 1)[1].split(','))


def number(node, attribute):
    return float(node.attrib[attribute].split(':', 1)[1])


def find(root, identifier):
    return root.find(f'.//*[@ID="STR:{identifier}"]')


def inside(inner, outer):
    x, y, width, height = inner
    ox, oy, ow, oh = outer
    return x >= ox and y >= oy and x + width <= ox + ow and y + height <= oy + oh


def overlaps(first, second):
    x, y, width, height = first
    sx, sy, sw, sh = second
    return x < sx + sw and sx < x + width and y < sy + sh and sy < y + height


def validate(soul_text, choice_text):
    """Native construction supplies row order; the scoped hook folds it to two columns.

    Sizes and positions come from the XML under test, not layout.py constants.
    28px item controls, frame83's 32x33 source and the 80x180 allocation are
    independent native/resource/design constraints. C++ fixtures cover the hook.
    """
    soul = ET.fromstring(soul_text.rstrip('\x00\r\n'))
    choice = ET.fromstring(choice_text.rstrip('\x00\r\n'))
    errors = []
    width, height = pair(soul.find('POPUPWINDOW'), 'Size')
    bounds = (0, 0, width, height)
    if width > 80 or height > 180:
        errors.append('sidebar exceeds its 80x180 allocation')
    board = find(soul, '1000')
    bx, by = pair(board, 'Pos')
    bw, bh = pair(board, 'Size')
    if board.tag != 'CNBoardImage' or board.get('BoardDrawType') != 'STR:SCALE':
        errors.append('background must use the native SCALE board')
    if board.get('ImagePack') != 'STR:Interface/NinePatch_Resource/NinePatch_Resource.img' or number(board, 'imageIndex') != 83:
        errors.append('background must reference proven frame83')
    for axis, pixels, extent in [('X', 32, bw), ('Y', 33, bh)]:
        attribute = f'Image{axis}Scale'
        if attribute not in board.attrib or abs(number(board, attribute) * pixels - extent) > 0.001:
            errors.append(f'background {axis} scale does not cover its declared extent')
    if bx < 0 or bx + bw > width or by + bh > height or by < -2:
        errors.append('background is outside the sidebar allocation')
    title = board.find('CNUIControlText')
    tx, ty = pair(title, 'Pos')
    tw, th = pair(title, 'Size')
    title_rect = (bx + tx, by + ty, tw, th)
    if not inside(title_rect, bounds):
        errors.append('title is outside the sidebar allocation')
    quality = find(soul, 'PosNewSoulStartAndHeightGap')
    special = find(soul, 'PosBrilStartAndHeightGap')
    qx, qy = pair(quality, 'Pos')
    sx, sy = pair(special, 'Pos')
    pitch = pair(quality, 'Size')[1]
    special_pitch = pair(special, 'Size')[1]
    if pitch < 28 or special_pitch < 28:
        errors.append('row/column pitch clips the native 28px item controls')
    items = [(qx + pitch * (i % 2), qy + pitch * (i // 2), 28, 28) for i in range(7)]
    items += [(sx + special_pitch * i, sy, 28, 28) for i in range(2)]
    for index, item in enumerate(items):
        if not inside(item, bounds):
            errors.append(f'item/click rectangle {index} is outside the sidebar')
        if overlaps(item, title_rect):
            errors.append(f'item/click rectangle {index} overlaps the title')
        glow = find(soul, f'img_menu_highlight_{index}')
        gx, gy = pair(glow, 'Pos')
        gw, gh = pair(glow, 'Size')
        glow_rect = (bx + gx, by + gy, gw, gh)
        if not inside(glow_rect, bounds) or not inside(item, glow_rect):
            errors.append(f'highlight {index} does not enclose its item inside the sidebar')
    if any(overlaps(a, b) for a, b in itertools.combinations(items, 2)):
        errors.append('native item/click rectangles overlap')
    if sy - max(item[1] + item[3] for item in items[:7]) < 8:
        errors.append('special materials lack the 8px quality-group separation')
    # Native selector adds this offset to Top and copies the retired button's
    # actual position to the cube button. Popup origin comes from OffsetSubWin.
    top_y = pair(find(choice, 'Top'), 'Pos')[1]
    popup_y = pair(find(choice, 'OffsetSubWin'), 'Pos')[1]
    cube_y = top_y + pair(find(choice, 'OffsetNewSoulStorage'), 'Pos')[1] - popup_y
    if cube_y < max(item[1] + item[3] for item in items) + 8 or cube_y > height + 2:
        errors.append('cube button leaves the compact body or crowds an item')
    retired = find(choice, '1001')
    if retired.get('IsEnable') != 'BOOL:false' or retired.get('IsMouseEventIgnored') != 'BOOL:true':
        errors.append('retired soul button can still receive input')
    if errors:
        raise ValueError('; '.join(errors))
    return {'items': len(items), 'size': [width, height], 'cube_top': cube_y,
            'last_item_bottom': max(item[1] + item[3] for item in items)}


class GeometryTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.current = [(SCRIPT / path).read_bytes().decode('utf-16le') for path in PATHS]
        with zipfile.ZipFile(BEFORE_ZIP) as archive:
            cls.before = [archive.read(path).decode('utf-16le') for path in PATHS]
        spec = importlib.util.spec_from_file_location('soul_sidebar_layout', LAYOUT)
        cls.layout = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(cls.layout)

    def test_actual_sources_fit_native_controls_and_background(self):
        report = validate(*self.current)
        self.assertEqual(report['items'], 9)
        self.assertGreaterEqual(report['cube_top'] - report['last_item_bottom'], 8)

    def test_previous_delivery_is_rejected(self):
        with self.assertRaisesRegex(ValueError, 'allocation.*scale'):
            validate(*self.before)

    def test_transform_repairs_previous_sources_and_is_idempotent(self):
        repaired = [self.layout.transform(path, text) for path, text in zip(PATHS, self.before)]
        validate(*repaired)
        self.assertEqual(repaired, self.current)
        self.assertEqual(repaired, [self.layout.transform(path, text) for path, text in zip(PATHS, repaired)])

    def test_missing_draw_scale_is_rejected(self):
        broken = re.sub(r' ImageYScale="[^"]*"', '', self.current[0])
        with self.assertRaisesRegex(ValueError, 'Y scale'):
            validate(broken, self.current[1])

    def test_old_footer_offset_is_rejected(self):
        broken = self.current[1].replace('Pos="VECTOR:0, 223"', 'Pos="VECTOR:0, 343"')
        with self.assertRaisesRegex(ValueError, 'cube button'):
            validate(self.current[0], broken)

    def test_outside_highlight_is_rejected(self):
        broken = self.layout.control(self.current[0], 'img_menu_highlight_8', {'Pos': 'VECTOR:30, 136'})
        with self.assertRaisesRegex(ValueError, 'highlight 8'):
            validate(broken, self.current[1])

    def test_clipped_native_click_rectangles_are_rejected(self):
        broken = self.layout.control(self.current[0], 'PosNewSoulStartAndHeightGap', {'Size': 'VECTOR:21, 26'})
        with self.assertRaisesRegex(ValueError, '28px item controls'):
            validate(broken, self.current[1])


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--script', type=Path, default=ROOT / 'script')
    parser.add_argument('--before-zip', type=Path, default=BEFORE)
    arguments = parser.parse_args()
    SCRIPT, BEFORE_ZIP = arguments.script, arguments.before_zip
    unittest.main(argv=['layout_fixture'], verbosity=2)
