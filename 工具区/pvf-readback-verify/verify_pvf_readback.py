#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""115US PVF 类型化回读校验工具（通用化版，源自任务区多份 verify_archive.py）。

用途
----
把「script/ 明文源」与「现役 Script.pvf 归档」逐单元格比对，证明打包结果与源一致。
判据是官方 CLI 的 typed cells（唯一权威），不是自己解析 PVF 二进制。

流程
----
1. 读 --paths 清单（每行一个相对 script/ 的路径，正斜杠或反斜杠均可，# 开头为注释）；
2. 非 .str 走 batch-json-records（typed cells），与源文本还原出的 (type, value)
   序列逐项比对（长度、类型、字符串正文）；
3. .str 走 hash-index（原始字节 SHA-256 + 长度）比对，因为它们是 RAW 落盘；
4. 输出 JSON 回执：计数、错误明细、PVF/sk.dat 身份、耗时。

用法
----
    python verify_pvf_readback.py --paths PATHS.txt \
        --pvf CLIENT_DIR/Script.pvf --skdat CLIENT_DIR/sk.dat \
        --client-exe CLIENT_DIR/DFO.exe --script-dir CLIENT_DIR/script \
        --cli SERVER_DIR/bin/pvf-sync.exe \
        --out readback.json

边界
----
* 只读：不改 script/、不改 PVF，不启动客户端或服务端。
* 清单中的路径在 script/ 缺失或在归档中缺失都计为错误，不静默跳过。
* 前态与回滚不归本工具；本工具只证明「现役归档 == 现役明文源」。
"""
from __future__ import annotations

import argparse
import collections
import hashlib
import json
import os
import re
import struct
import subprocess
import sys
import time
from pathlib import Path

NUM = re.compile(r'[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?\Z')
TAG = re.compile(r'\[[^\]\r\n]+\]\Z')
QUOTE = chr(0x60)
ESCAPES = {'\\': '\\', 'r': '\r', 'n': '\n', 't': '\t', QUOTE: QUOTE}


def decode_escape(text: str) -> str:
    out = []
    index = 0
    while index < len(text):
        if text[index] == '\\' and index + 1 < len(text) and text[index + 1] in ESCAPES:
            out.append(ESCAPES[text[index + 1]])
            index += 2
        else:
            out.append(text[index])
            index += 1
    return ''.join(out)


def canonical_cells(text: str):
    """把源文本还原成可与官方 typed cells 比较的 (tag, value) 序列。"""
    for line_no, line in enumerate(text.splitlines(), 1):
        if line == '#PVF_File':
            continue
        if line.startswith('RAW\t'):
            yield ('RAW', line[4:].lower())
            continue
        if line.startswith('\t'):
            for raw in [v for v in line.split('\t')[1:] if v] or ['']:
                if raw.startswith('{S08}'):
                    yield (8, decode_escape(raw[5:]))
                elif len(raw) >= 2 and raw.startswith(QUOTE) and raw.endswith(QUOTE):
                    yield (6, decode_escape(raw[1:-1]))
                elif re.fullmatch(r'[+-]?\d+', raw):
                    yield (0, (int(raw) + 2 ** 31) % 2 ** 32 - 2 ** 31)
                elif NUM.fullmatch(raw):
                    yield (2, float(raw))
                else:
                    yield (6, decode_escape(raw))
        elif TAG.fullmatch(line):
            yield (3, line)
        else:
            raise ValueError('Unexpected S03 value at line %d: %r' % (line_no, line[:100]))


def expected_cells(text: str):
    for tag, value in canonical_cells(text):
        if tag == 'RAW':
            payload = bytes.fromhex(value)
            if len(payload) % 5:
                raise ValueError('Bad RAW width')
            for offset in range(0, len(payload), 5):
                yield payload[offset], struct.unpack_from('<i', payload, offset + 1)[0]
        elif tag == 2:
            yield tag, struct.unpack('<i', struct.pack('<f', value))[0]
        else:
            yield tag, value


def load_paths(path: Path):
    out = []
    for line in path.read_text('utf-8-sig').splitlines():
        line = line.strip()
        if not line or line.startswith('#'):
            continue
        out.append(line.replace('\\', '/'))
    return out


def compare_typed(cli, env, cwd, work, rel_paths, script_dir, errors, counts):
    typed_paths = work / 'typed_paths.txt'
    typed_paths.write_text(''.join(p + '\n' for p in rel_paths), 'utf-8')
    seen = set()
    proc = subprocess.Popen([cli, 'batch-json-records', str(typed_paths)],
                            env=env, cwd=str(cwd), stdout=subprocess.PIPE,
                            stderr=subprocess.DEVNULL, text=True, encoding='utf-8')
    for line in proc.stdout:
        row = json.loads(line)
        rel = row['path']
        seen.add(rel)
        if row.get('error'):
            errors.append([rel, 'archive error', row['error']])
            continue
        source = script_dir / rel
        if not source.exists():
            errors.append([rel, 'source missing'])
            continue
        try:
            expected = list(expected_cells(source.read_text('utf-8-sig')))
        except Exception as exc:  # noqa: BLE001 - 单文件失败记录后继续
            errors.append([rel, 'source parse', str(exc)])
            continue
        cells = row['cells']
        counts['typed_files'] += 1
        counts['typed_cells'] += len(cells)
        if len(expected) != len(cells):
            errors.append([rel, 'cell count', len(expected), len(cells)])
            continue
        for index, ((tag, value), cell) in enumerate(zip(expected, cells)):
            if tag in (3, 6) and isinstance(value, str):
                actual = cell.get('text')
            elif tag == 8 and isinstance(value, str):
                actual = cell.get('reference')
            else:
                actual = cell.get('value')
            if cell.get('type') != tag or actual != value:
                errors.append([rel, index, tag, value, cell.get('type'), actual])
            counts['type_' + str(cell.get('type'))] += 1
    proc.wait()
    if set(rel_paths) != seen:
        errors.append(['typed path set',
                       sorted(set(rel_paths) - seen)[:20],
                       sorted(seen - set(rel_paths))[:20]])
    return proc.returncode


def compare_raw(cli, env, cwd, work, rel_paths, script_dir, errors, counts):
    hash_in = work / 'raw_paths.txt'
    hash_out = work / 'raw_hashes.tsv'
    hash_in.write_text(''.join(p + '\n' for p in rel_paths), 'utf-8')
    proc = subprocess.run([cli, 'hash-index', str(hash_in), str(hash_out)],
                          env=env, cwd=str(cwd), capture_output=True, text=True,
                          encoding='utf-8')
    if proc.returncode:
        errors.append(['raw hash-index', proc.returncode, (proc.stderr or '')[:400]])
        return proc.returncode
    seen = set()
    for line in hash_out.read_text('utf-8-sig').splitlines():
        parts = line.split('\t')
        if len(parts) != 3:
            continue
        rel, expected_hash, expected_size = parts
        source = script_dir / rel
        if not source.exists():
            errors.append([rel, 'source missing'])
            continue
        blob = source.read_bytes()
        seen.add(rel)
        counts['raw_files'] += 1
        if hashlib.sha256(blob).hexdigest().lower() != expected_hash.lower() \
                or len(blob) != int(expected_size):
            errors.append([rel, 'raw mismatch', expected_hash, expected_size,
                           hashlib.sha256(blob).hexdigest(), len(blob)])
    if seen != set(rel_paths):
        errors.append(['raw path set', sorted(set(rel_paths) - seen)[:20]])
    return 0


def main():
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('--paths', required=True, help='相对 script/ 的路径清单')
    ap.add_argument('--pvf', required=True)
    ap.add_argument('--skdat')
    ap.add_argument('--client-exe')
    ap.add_argument('--script-dir', required=True)
    ap.add_argument('--cli', required=True, help='pvf-sync.exe 或等价 CLI 入口')
    ap.add_argument('--out', required=True)
    ap.add_argument('--work-dir', help='中间清单落盘目录，默认取 --out 所在目录')
    args = ap.parse_args()

    out = Path(args.out).resolve()
    work = Path(args.work_dir).resolve() if args.work_dir else out.parent
    work.mkdir(parents=True, exist_ok=True)
    script_dir = Path(args.script_dir).resolve()
    rel_paths = load_paths(Path(args.paths))
    typed = [p for p in rel_paths if not p.endswith('.str')]
    raw = [p for p in rel_paths if p.endswith('.str')]

    env = dict(os.environ, PVF_PATH=str(Path(args.pvf).resolve()))
    if args.skdat:
        env['PVF_SKDAT'] = str(Path(args.skdat).resolve())
    if args.client_exe:
        env['PVF_CLIENT_EXE'] = str(Path(args.client_exe).resolve())

    errors: list = []
    counts: collections.Counter = collections.Counter()
    started = time.monotonic()
    exit_code = 0
    if typed:
        exit_code = compare_typed(args.cli, env, script_dir.parent, work, typed,
                                  script_dir, errors, counts) or exit_code
    if raw:
        exit_code = compare_raw(args.cli, env, script_dir.parent, work, raw,
                                script_dir, errors, counts) or exit_code

    with open(args.pvf, 'rb') as handle:
        pvf_sha = hashlib.file_digest(handle, 'sha256').hexdigest()
    result = {
        'schema': 'dnf115-pvf-readback-v1',
        'exit_code': exit_code,
        'elapsed_seconds': round(time.monotonic() - started, 3),
        'paths_total': len(rel_paths),
        'counts': dict(counts),
        'errors': errors,
        'error_count': len(errors),
        'pvf_bytes': Path(args.pvf).stat().st_size,
        'pvf_sha256': pvf_sha,
        'client_started': False,
        'runtime_tested': False,
    }
    if args.skdat and Path(args.skdat).exists():
        with open(args.skdat, 'rb') as handle:
            result['sk_sha256'] = hashlib.file_digest(handle, 'sha256').hexdigest()
    out.write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', 'utf-8')

    summary = {k: v for k, v in result.items() if k != 'errors'}
    summary['first_errors'] = errors[:3]
    print(json.dumps(summary, ensure_ascii=False, indent=2))
    return 1 if (exit_code or errors) else 0


if __name__ == '__main__':
    sys.exit(main())
