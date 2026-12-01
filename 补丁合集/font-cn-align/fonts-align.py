"""把 115US 的 Fonts\\ 目录对齐国服（地下城与勇士:创新世纪）的字体文件集。

国服 `Fonts\\` 只有 8 个 Noto 文件，没有 simsun.ttc / gulim.ttc —— 它的
`InitFontSystem` 绑定 `Fonts\\simsun.ttc` / `Fonts\\gulim.ttc` 时会找不到文件，
从而按 face 名 `SimSun` 回落。因此 115US 要与国服「效果相同」，只剩两条路：

  1. 把 `Fonts\\simsun.ttc` 换回**真正的 Windows SimSun**（= C:\\Windows\\Fonts\\simsun.ttc，
     与国服回落命中的是同一份字节），字体链自洽、不必依赖回落顺序；  ← 本脚本采用
  2. 直接删掉该文件，完全复刻国服的「缺文件→回落」。

顺带清掉此前 fontdiff 一路加进来的 5 个 face 别名文件（`notosans-*` / `notoserif-*`）：
那 5 个名字在 115US 的 EXE 类型注册表里根本不存在、在 Script.pvf / XUI / NPK 里也零引用，
属于无效的旁路修补；国服的 Fonts\\ 也没有这些文件。

用法:
    python fonts-align.py status
    python fonts-align.py apply
    python fonts-align.py revert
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

# 真 SimSun：优先取本项目内的原始备份，其次取系统字体
SIMSUN_SOURCES = [
    CLIENT / '任务区' / '深度汉化_20261013' / 'work' / 'fonts_backup_original' / 'simsun.ttc',
    Path(r'C:\Windows\Fonts\simsun.ttc'),
]
SIMSUN_MD5 = '73cfc7ea003795574ce8ea5da111fc42'

ALIAS_FILES = [
    'notosans-regular.otf',
    'notosans-bold.otf',
    'notoserif-black.otf',
    'notoserif-bold.otf',
    'notoserif-semibold.otf',
]


def md5(path: Path) -> str:
    h = hashlib.md5()
    with path.open('rb') as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b''):
            h.update(chunk)
    return h.hexdigest()


def pick_simsun() -> Path:
    for src in SIMSUN_SOURCES:
        if src.exists() and md5(src) == SIMSUN_MD5:
            return src
    raise RuntimeError('no genuine SimSun (md5 %s) available' % SIMSUN_MD5)


def status() -> dict:
    cur = FONTS / 'simsun.ttc'
    out = {
        'fonts_dir': str(FONTS),
        'file_count': len(list(FONTS.glob('*'))),
        'simsun_present': cur.exists(),
        'simsun_md5': md5(cur) if cur.exists() else None,
        'simsun_is_genuine': cur.exists() and md5(cur) == SIMSUN_MD5,
        'alias_present': [f for f in ALIAS_FILES if (FONTS / f).exists()],
        'backup_dir': str(BACKUP),
    }
    out['aligned'] = out['simsun_is_genuine'] and not out['alias_present']
    return out


def backup(paths) -> None:
    BACKUP.mkdir(parents=True, exist_ok=True)
    for p in paths:
        if p.exists():
            dst = BACKUP / p.name
            if not dst.exists():
                shutil.copy2(p, dst)


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('mode', choices=('status', 'apply', 'revert'))
    args = ap.parse_args()

    if not FONTS.is_dir():
        print(json.dumps({'error': f'no Fonts dir: {FONTS}'}, ensure_ascii=False))
        return 2

    if args.mode == 'status':
        print(json.dumps(status(), ensure_ascii=False, indent=2))
        return 0

    if args.mode == 'revert':
        if not BACKUP.is_dir():
            print(json.dumps({'error': 'no backup to revert from'}, ensure_ascii=False))
            return 2
        restored = []
        for f in ('simsun.ttc',) + tuple(ALIAS_FILES):
            src = BACKUP / f
            if src.exists():
                shutil.copy2(src, FONTS / f)
                restored.append(f)
        print(json.dumps({'state': 'revert', 'restored': restored,
                          'status': status()}, ensure_ascii=False, indent=2))
        return 0

    # apply：先整份备份将被触碰的文件，再动手
    touched = [FONTS / 'simsun.ttc'] + [FONTS / f for f in ALIAS_FILES]
    backup(touched)

    src = pick_simsun()
    shutil.copy2(src, FONTS / 'simsun.ttc')
    if md5(FONTS / 'simsun.ttc') != SIMSUN_MD5:
        print(json.dumps({'error': 'simsun.ttc copy verify failed'}, ensure_ascii=False))
        return 3

    removed = []
    for f in ALIAS_FILES:
        p = FONTS / f
        if p.exists():
            (BACKUP / f).unlink(missing_ok=True)
            shutil.move(str(p), str(BACKUP / f))
            removed.append(f)

    print(json.dumps({'state': 'apply', 'simsun_from': str(src),
                      'removed_aliases': removed, 'status': status()},
                     ensure_ascii=False, indent=2))
    return 0


if __name__ == '__main__':
    sys.exit(main())
