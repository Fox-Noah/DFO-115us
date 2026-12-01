#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""115US 客户端 DFO.exe 补丁字节扫描与现状归档工具（通用化版）。

用途
----
1. 在补丁清单（manifest / patch.json 集合）上判定每个站点在**当前 EXE** 上的三种状态：
   before（原版未打）/ after（已打）/ unknown（前提不符，说明客户端版本或站点已变）。
   站点数据一律从清单读取，不把任何地址写死在工具里，换客户端版本只需换清单。
2. 可选粗扫可写代码洞空白区，作为基线参考（不是可写授权）。
3. 输出 JSON / Markdown 现状报告，供知识区与补丁合集引用。

用法
----
    python collect_exe_patches.py --client CLIENT_DIR/DFO.exe \
        --manifest CLIENT_DIR/补丁合集/unpacked-repatch/manifest.json \
        --patchdir CLIENT_DIR/../补丁合集 \
        --out report.json --md report.md

清单支持两种格式：
  * unpacked-repatch manifest：
    {file_size, image_base, entry_rva, size_of_image, patches:[{name, foa, before_hex, after_hex, group}], guards:[...]}
  * 补丁合集 patch.json：{id, name, segments:[{foa, len, old, new}]}（--patchdir 可传多次）

注意
----
* 只读目标文件，不写入任何字节。本工具**不负责打包/打补丁**，打补丁仍走各清单自带的应用器。
* 字节长度不一致、站点越过文件末尾等一律计为 unknown 并写明原因，不静默跳过。
"""
from __future__ import annotations

import argparse
import glob
import json
import os
import struct
import sys


def parse_int(value, default=None):
    if value is None:
        return default
    if isinstance(value, int):
        return value
    text = str(value).strip()
    if text.lower().startswith('0x'):
        return int(text, 16)
    return int(text, 10)


def load_unpacked_manifest(path):
    with open(path, encoding='utf-8-sig') as fh:
        plan = json.load(fh)
    spans = []
    for item in plan.get('patches', []):
        spans.append({
            'source': os.path.basename(path),
            'group': item.get('group', 'ungrouped'),
            'name': item.get('name') or item.get('foa'),
            'foa': parse_int(item['foa']),
            'before': bytes.fromhex(item['before_hex']),
            'after': bytes.fromhex(item['after_hex']),
            'kind': item.get('kind', ''),
        })
    meta = {
        'kind': 'unpacked-repatch',
        'file_size': parse_int(plan.get('file_size')),
        'image_base': plan.get('image_base'),
        'entry_rva': plan.get('entry_rva'),
        'size_of_image': plan.get('size_of_image'),
        'source_sha256': (plan.get('source') or {}).get('sha256'),
        'guards': [
            {'name': g.get('name'), 'foa': parse_int(g['foa']),
             'expected_hex': g.get('expected_hex', '')}
            for g in plan.get('guards', [])
        ],
    }
    return spans, meta


def load_patchdirs(paths):
    spans, meta = [], []
    for root in paths:
        for pj in sorted(glob.glob(os.path.join(root, '*', 'patch.json'))):
            with open(pj, encoding='utf-8-sig') as fh:
                data = json.load(fh)
            for index, seg in enumerate(data.get('segments', [])):
                spans.append({
                    'source': os.path.relpath(pj, root),
                    'group': str(data.get('id', '?')) + '-' + str(data.get('name', '')),
                    'name': '%s#%d' % (data.get('id', '?'), index),
                    'foa': parse_int(seg['foa']),
                    'before': bytes.fromhex(seg.get('old', '')),
                    'after': bytes.fromhex(seg.get('new', '')),
                    'kind': 'patchjson',
                })
            meta.append({
                'kind': 'patch.json',
                'file': os.path.relpath(pj, root),
                'id': data.get('id'),
                'name': data.get('name'),
                'required': data.get('required', False),
                'applicable_now': data.get('applicable_now', None),
                'applied_in_service': data.get('applied_in_service', None),
                'segments': len(data.get('segments', [])),
            })
    return spans, meta


def read_span(stream, foa, length, file_size):
    if foa is None or foa < 0 or foa + length > file_size:
        return None
    stream.seek(foa)
    return stream.read(length)


def state_of(current, before, after):
    if len(before) != len(after):
        return 'invalid-length', 'before/after 长度不等'
    if current is None:
        return 'unknown', '站点越界或地址无法解析'
    if current == before:
        return 'before', '原版未打'
    if current == after:
        return 'after', '已打'
    return 'unknown', '前提不符（当前字节与清单的 before/after 都不匹配）'


def scan_caves(stream, file_size, min_len=32, limit=40):
    """粗扫连续 0x00/0xCC 填充区。仅作基线参考，不作为可写授权。"""
    caves = []
    chunk = 1 << 20
    run_start, run_byte, run_len = None, None, 0
    offset = 0
    stream.seek(0)
    while offset < file_size and len(caves) < limit:
        block = stream.read(min(chunk, file_size - offset))
        if not block:
            break
        for i, byte in enumerate(block):
            if byte in (0x00, 0xCC):
                if run_byte == byte:
                    run_len += 1
                else:
                    run_start, run_byte, run_len = offset + i, byte, 1
            else:
                if run_len >= min_len and run_start is not None:
                    caves.append({'foa': '0x%X' % run_start, 'length': run_len,
                                  'fill': 'cc' if run_byte == 0xCC else '00'})
                run_start, run_byte, run_len = None, None, 0
        offset += len(block)
    if run_len >= min_len and run_start is not None:
        caves.append({'foa': '0x%X' % run_start, 'length': run_len,
                      'fill': 'cc' if run_byte == 0xCC else '00'})
    return caves


def pe_header_info(path):
    info = {}
    with open(path, 'rb') as fh:
        head = fh.read(0x200)
    if head[:2] != b'MZ':
        return {'error': 'not a PE image (no MZ)'}
    e_lfanew = struct.unpack_from('<I', head, 0x3C)[0]
    with open(path, 'rb') as fh:
        fh.seek(e_lfanew)
        coff = fh.read(0x18 + 0x70)
    if coff[:4] != b'PE\0\0':
        return {'error': 'not a PE image (no PE signature)'}
    machine, nsections = struct.unpack_from('<HH', coff, 4)
    opt = 0x18
    magic = struct.unpack_from('<H', coff, opt)[0]
    entry = struct.unpack_from('<I', coff, opt + 16)[0]
    if magic == 0x20B:
        base = struct.unpack_from('<Q', coff, opt + 24)[0]
    else:
        base = struct.unpack_from('<I', coff, opt + 28)[0]
    size_image = struct.unpack_from('<I', coff, opt + 56)[0]
    size_headers = struct.unpack_from('<I', coff, opt + 60)[0]
    info.update({
        'machine': '0x%04X' % machine,
        'sections': nsections,
        'optional_magic': 'PE32+' if magic == 0x20B else 'PE32',
        'entry_rva': '0x%X' % entry,
        'image_base': '0x%X' % base,
        'size_of_image': '0x%X' % size_image,
        'size_of_headers': '0x%X' % size_headers,
        'e_lfanew': '0x%X' % e_lfanew,
    })
    return info


def main():
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('--client', required=True)
    ap.add_argument('--manifest', action='append', default=[])
    ap.add_argument('--patchdir', action='append', default=[])
    ap.add_argument('--caves', action='store_true', help='附带代码洞粗扫（慢）')
    ap.add_argument('--out', required=True)
    ap.add_argument('--md')
    args = ap.parse_args()

    path = args.client
    file_size = os.path.getsize(path)
    spans, metas = [], []
    for manifest in args.manifest:
        s, m = load_unpacked_manifest(manifest)
        spans.extend(s)
        metas.append(m)
    if args.patchdir:
        s, m = load_patchdirs(args.patchdir)
        spans.extend(s)
        metas.extend(m)

    results = []
    with open(path, 'rb') as fh:
        for span in spans:
            before, after = span['before'], span['after']
            current = read_span(fh, span['foa'], max(len(before), len(after)), file_size)
            state, reason = state_of(current, before, after)
            results.append({
                'source': span['source'],
                'group': span['group'],
                'name': span['name'],
                'kind': span.get('kind', ''),
                'foa': '0x%X' % span['foa'] if span['foa'] is not None else None,
                'len': len(after),
                'state': state,
                'reason': reason,
                'current_hex': current.hex() if current is not None else None,
            })

    summary = {}
    for row in results:
        bucket = summary.setdefault(row['source'],
                                    {'before': 0, 'after': 0, 'unknown': 0,
                                     'invalid-length': 0, 'total': 0})
        bucket[row['state']] = bucket.get(row['state'], 0) + 1
        bucket['total'] += 1

    guards_state = []
    for meta in metas:
        for guard in meta.get('guards', []) or []:
            expected = bytes.fromhex(guard['expected_hex'])
            with open(path, 'rb') as fh:
                current = read_span(fh, guard['foa'], len(expected), file_size)
            guards_state.append({'name': guard['name'],
                                 'foa': '0x%X' % guard['foa'],
                                 'ok': current == expected})

    report = {
        'schema': 'dnf115-exe-patch-state-v1',
        'client': os.path.abspath(path),
        'file_size': file_size,
        'pe': pe_header_info(path),
        'manifests': metas,
        'summary': summary,
        'spans': results,
        'guards': {
            'total': len(guards_state),
            'failed': sum(1 for g in guards_state if not g['ok']),
            'items': guards_state,
        },
    }
    if args.caves:
        with open(path, 'rb') as fh:
            report['caves'] = scan_caves(fh, file_size)

    with open(args.out, 'w', encoding='utf-8') as fh:
        json.dump(report, fh, ensure_ascii=False, indent=2)
        fh.write('\n')

    if args.md:
        lines = ['# DFO.exe 补丁现状扫描', '',
                 '- 目标：%s' % report['client'],
                 '- 文件大小：%d B' % file_size]
        pe = report['pe']
        if 'error' not in pe:
            lines.append('- PE：%s / ImageBase %s / EntryRVA %s / SizeOfImage %s'
                         % (pe['optional_magic'], pe['image_base'], pe['entry_rva'],
                            pe['size_of_image']))
        lines += ['', '| 清单 | 段数 | 已打 | 原版 | 前提不符 |', '|---|---|---|---|---|']
        for source, bucket in sorted(summary.items()):
            lines.append('| %s | %d | %d | %d | %d |' % (
                source, bucket['total'], bucket.get('after', 0), bucket.get('before', 0),
                bucket.get('unknown', 0) + bucket.get('invalid-length', 0)))
        if guards_state:
            lines += ['', '- 消费者守卫：%d 段，失配 %d'
                      % (len(guards_state), report['guards']['failed'])]
        unknown = [r for r in results if r['state'] not in ('before', 'after')]
        if unknown:
            lines += ['', '## 前提不符的站点', '']
            for row in unknown:
                lines.append('- %s %s @ %s — %s'
                             % (row['source'], row['name'], row['foa'], row['reason']))
        with open(args.md, 'w', encoding='utf-8') as fh:
            fh.write('\n'.join(lines) + '\n')

    print(json.dumps({'client': report['client'], 'file_size': file_size,
                      'summary': summary, 'guards_failed': report['guards']['failed']},
                     ensure_ascii=False, indent=2))
    return 0


if __name__ == '__main__':
    sys.exit(main())
