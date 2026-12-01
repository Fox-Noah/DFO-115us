#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
115US 客户端 DFO.exe · 补丁合集 统一应用 / 回滚 / 校验工具

补丁本体定义在各子目录的 patch.json 中；本脚本只做「读定义 → 前提校验 → 写入 → 回读」。

用法（在本目录下执行）：
    python _apply_patches.py --list                      列出全部补丁与在役状态
    python _apply_patches.py --check                     只校验目标文件现状，不改任何字节
    python _apply_patches.py --apply                     应用全部「可应用且未打」的补丁
    python _apply_patches.py --apply 02                  只应用 02
    python _apply_patches.py --apply 02 04 06            应用指定若干
    python _apply_patches.py --revert 02                 回滚 02（写回 old 字节）
    python _apply_patches.py --target D:\\path\\DFO.exe   指定目标（默认 ..\\DFO.exe）

安全约定：
  * 写前先对**全部**将要改动的段做完整前提校验；任一段不符即中止，不写入任何字节
  * 校验通过后自动备份为 <目标>.bak-<YYYYmmdd-HHMMSS>-pre-<补丁号>
  * 写入完成后逐段回读比对，输出 PASS / FAIL
"""

import argparse
import datetime
import glob
import json
import os
import shutil
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
DEFAULT_TARGET = os.path.normpath(os.path.join(HERE, '..', 'DFO.exe'))


def load_patches():
    out = []
    for pj in sorted(glob.glob(os.path.join(HERE, '*', 'patch.json'))):
        with open(pj, encoding='utf-8') as f:
            d = json.load(f)
        d['_dir'] = os.path.dirname(pj)
        out.append(d)
    return out


def seg_bytes(seg, key):
    b = bytes.fromhex(seg[key])
    if len(b) != seg['len']:
        raise ValueError('补丁段 %s 的 %s 长度 %d != 声明 %d'
                         % (seg['foa'], key, len(b), seg['len']))
    return b


def state_of(fh, seg):
    fh.seek(int(seg['foa'], 16))
    cur = fh.read(seg['len'])
    if cur == seg_bytes(seg, 'old'):
        return 'old'
    if cur == seg_bytes(seg, 'new'):
        return 'new'
    return 'unknown'


def cmd_list(patches):
    print('%-4s%-26s%-16s%s' % ('ID', '补丁', '在役状态', '对当前在役 EXE'))
    for p in patches:
        st = '已打' if p.get('applied_in_service') else '未打'
        if p.get('required') and not p.get('applied_in_service'):
            st += ' · 必需'
        app = '可应用' if p.get('applicable_now', True) else '不适用（布局不同）'
        print('%-4s%-26s%-16s%s' % (p['id'], p['name'], st, app))


def cmd_check(patches, target, ids):
    print('目标: %s  (%d B)' % (target, os.path.getsize(target)))
    with open(target, 'rb') as fh:
        for p in patches:
            if ids and p['id'] not in ids:
                continue
            if not ids and not p.get('applicable_now', True):
                print('  [%s] %-24s 不适用（该版布局不同，未校验）' % (p['id'], p['name']))
                continue
            labels = {'old': '未打', 'new': '已打', 'unknown': '前提不符'}
            st = [labels[state_of(fh, s)] for s in p['segments']]
            verdict = st[0] if len(set(st)) == 1 else '混合:' + '/'.join(st)
            print('  [%s] %-24s %s' % (p['id'], p['name'], verdict))


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--list', action='store_true')
    ap.add_argument('--check', action='store_true')
    ap.add_argument('--apply', nargs='*')
    ap.add_argument('--revert', nargs='+')
    ap.add_argument('--target', default=DEFAULT_TARGET)
    a = ap.parse_args()

    patches = load_patches()
    if not os.path.exists(a.target):
        sys.exit('目标文件不存在: %s' % a.target)

    if a.list:
        cmd_list(patches)
        return
    if a.check:
        cmd_check(patches, a.target, a.apply or a.revert)
        return
    if a.apply is None and a.revert is None:
        ap.print_help()
        return

    mode = 'apply' if a.apply is not None else 'revert'
    ids = a.apply if a.apply else a.revert
    src, dst = ('old', 'new') if mode == 'apply' else ('new', 'old')
    # 无参数（全量）时跳过对当前版本不适用的补丁；显式指定则仍尝试，由前提校验兜底
    if ids:
        todo = [p for p in patches if p['id'] in ids]
    else:
        todo = [p for p in patches if p.get('applicable_now', True)]

    plan, skip = [], []
    with open(a.target, 'rb') as fh:
        for p in todo:
            for seg in p['segments']:
                st = state_of(fh, seg)
                if st == src:
                    plan.append((p, seg, dst))
                elif st == dst:
                    skip.append((p, seg))
                else:
                    fh.seek(int(seg['foa'], 16))
                    print('中止：补丁 %s 站点 %s 前提不符（当前字节 %s），未写入任何字节'
                          % (p['id'], seg['foa'], fh.read(seg['len']).hex(' ')))
                    sys.exit(1)
    if not plan:
        print('无需改动：目标文件已是所求状态。')
        return

    ts = datetime.datetime.now().strftime('%Y%m%d-%H%M%S')
    bak = '%s.bak-%s-pre-%s' % (a.target, ts, '-'.join(sorted({p['id'] for p, _, _ in plan})))
    shutil.copy2(a.target, bak)
    print('备份: %s' % bak)
    if skip:
        print('跳过（已是目标态）: %s' % ', '.join(sorted({p['id'] for p, _ in skip})))

    with open(a.target, 'r+b') as fh:
        for p, seg, d in plan:
            fh.seek(int(seg['foa'], 16))
            fh.write(seg_bytes(seg, d))
            print('  写入 [%s] %s <- %s' % (p['id'], seg['foa'], seg[d]))

    ok = True
    with open(a.target, 'rb') as fh:
        for p, seg, d in plan:
            if state_of(fh, seg) != d:
                ok = False
                print('  FAIL 回读 %s' % seg['foa'])
    print('回读: %s' % ('ALL PASS' if ok else 'FAIL'))
    sys.exit(0 if ok else 1)


if __name__ == '__main__':
    main()
