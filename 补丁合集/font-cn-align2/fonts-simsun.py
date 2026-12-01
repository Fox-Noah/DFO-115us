"""把 115US 的 Fonts\\simsun.ttc 换回**真正的 Windows SimSun（宋体）**。

## 为什么要换

115US 的字体绑定表里有一个槽绑的是 面名 `SimSun` + 路径 `Fonts\\simsun.ttc`
（`InitFontSystem` @ `0x145999ca1` 一带）。

- **115US 最早版本**：`Fonts\\simsun.ttc` = 真 Windows SimSun（`md5 73cfc7ea003795574ce8ea5da111fc42`，
  与 `C:\\Windows\\Fonts\\simsun.ttc` 同字节）⇒ 该槽渲染的是**真宋体，笔画清晰**。
- **汉化之后**：这个文件被换成了「名字叫 SimSun/宋体、字形其实是 Noto Sans SC」的 TTC
  （`md5 cb84589ae33e8ab02b6512c5f0ca7b69`）⇒ 该槽渲染的是**黑体、小字号发虚**。
- **国服**：`Fonts\\` 里**根本没有** `simsun.ttc`，所以国服那批 `SimSun` 槽会按面名回落到
  系统里的真宋体（`C:\\Windows\\Fonts\\simsun.ttc`）—— 结果同样是**真宋体**。

⇒ 不管对齐"最早版本"还是对齐"国服"，结论一样：**这个文件应该是真宋体**。

## 用法

    python fonts-simsun.py status
    python fonts-simsun.py apply
    python fonts-simsun.py revert
"""
from __future__ import annotations

import argparse
import hashlib
import json
import shutil
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
CLIENT = Path(__file__).resolve().parents[2]
FONTS = CLIENT / 'Fonts'
BACKUP = HERE / 'fonts-backup'

GENUINE_MD5 = '73cfc7ea003795574ce8ea5da111fc42'      # 真 Windows SimSun
HANIFIED_MD5 = 'cb84589ae33e8ab02b6512c5f0ca7b69'     # 汉化版（Noto 字形，冒充宋体）

SOURCES = [
    CLIENT / '任务区' / '深度汉化_20261013' / 'work' / 'fonts_backup_original' / 'simsun.ttc',
    Path(r'C:\Windows\Fonts\simsun.ttc'),
]


def md5(p: Path) -> str:
    h = hashlib.md5()
    with p.open('rb') as fh:
        for c in iter(lambda: fh.read(1 << 20), b''):
            h.update(c)
    return h.hexdigest()


def genuine() -> Path:
    for s in SOURCES:
        if s.exists() and md5(s) == GENUINE_MD5:
            return s
    raise RuntimeError('找不到真宋体（md5 %s）' % GENUINE_MD5)


def status() -> dict:
    cur = FONTS / 'simsun.ttc'
    m = md5(cur) if cur.exists() else None
    return {
        'file': str(cur),
        'present': cur.exists(),
        'size': cur.stat().st_size if cur.exists() else None,
        'md5': m,
        'is_genuine_simsun': m == GENUINE_MD5,
        'is_hanified_noto': m == HANIFIED_MD5,
        'backup_dir': str(BACKUP),
    }


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('mode', choices=('status', 'apply', 'revert'))
    a = ap.parse_args()
    cur = FONTS / 'simsun.ttc'

    if a.mode == 'status':
        print(json.dumps(status(), ensure_ascii=False, indent=2))
        return 0

    if a.mode == 'revert':
        src = BACKUP / 'simsun.ttc'
        if not src.exists():
            print(json.dumps({'error': 'no backup'}, ensure_ascii=False))
            return 2
        shutil.copy2(src, cur)
        print(json.dumps({'state': 'revert', 'status': status()}, ensure_ascii=False, indent=2))
        return 0

    BACKUP.mkdir(parents=True, exist_ok=True)
    if cur.exists() and not (BACKUP / 'simsun.ttc').exists():
        shutil.copy2(cur, BACKUP / 'simsun.ttc')
    src = genuine()
    shutil.copy2(src, cur)
    if md5(cur) != GENUINE_MD5:
        print(json.dumps({'error': 'copy verify failed'}, ensure_ascii=False))
        return 3
    print(json.dumps({'state': 'apply', 'from': str(src), 'status': status()},
                     ensure_ascii=False, indent=2))
    return 0


if __name__ == '__main__':
    sys.exit(main())
