"""把 115US 客户端的字体链对齐国服（地下城与勇士:创新世纪）。

本模块只做三类改动，全部由 `manifest.json` 声明、逐条带 before/after 字节守卫：

  A-gfx-revert  回退此前 font-clarity / font-cap 打的、与国服不一致的光栅与字号上限补丁
  B-initfont-cn 把 InitFontSystem 里 22 个 xorstr 绑定串的 lea 位移指向国服使用的
                `SimSun` / `Fonts\\simsun.ttc` / `Fonts/gulim.ttc` / `Fonts\\SimSun.ttc`
  C-cave-blob   在 .text 末页零填充区写入 2 个新的（明文 + 0x2CA1 哨兵的）字符串 blob

不改 PE 头、不改段表、不整包覆盖；每个 patch 独立守卫，任一条不匹配即整体拒绝。

用法:
    python patch.py status
    python patch.py apply  --expect-exe-sha256 <当前 sha256>
    python patch.py revert --expect-exe-sha256 <当前 sha256>
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import struct
import sys
from pathlib import Path

SOURCE = Path(__file__).resolve().parent
ROOT = SOURCE.parents[1]
EXE = ROOT / 'DFO.exe'
MANIFEST = SOURCE / 'manifest.json'
RECEIPT = SOURCE / 'deployment.json'
LOG = SOURCE / 'font-cn-align.log'


# ---------------------------------------------------------------- 最小 PE 读取

class PE:
    """只读的最小 PE(x64) 取址器：RVA <-> 文件偏移。"""

    def __init__(self, path: Path):
        self.path = path
        self.blob = path.read_bytes()
        if self.blob[:2] != b'MZ':
            raise RuntimeError('Not an MZ image')
        pe_off = struct.unpack_from('<I', self.blob, 0x3C)[0]
        if self.blob[pe_off:pe_off + 4] != b'PE\0\0':
            raise RuntimeError('Not a PE image')
        coff = pe_off + 4
        machine, nsec = struct.unpack_from('<HH', self.blob, coff)
        if machine != 0x8664:
            raise RuntimeError('Not PE32+ x64')
        opt_size = struct.unpack_from('<H', self.blob, coff + 16)[0]
        opt = coff + 20
        magic = struct.unpack_from('<H', self.blob, opt)[0]
        if magic != 0x20B:
            raise RuntimeError('Not PE32+ magic')
        self.image_base = struct.unpack_from('<Q', self.blob, opt + 24)[0]
        self.sections = []
        sec = opt + opt_size
        for i in range(nsec):
            e = sec + i * 40
            name = self.blob[e:e + 8].rstrip(b'\0').decode('latin-1')
            vsize, vaddr, rsize, raw = struct.unpack_from('<IIII', self.blob, e + 8)
            self.sections.append(dict(name=name, vaddr=vaddr, vsize=vsize,
                                      raw=raw, rsize=rsize))

    def foa(self, va: int) -> int:
        rva = va - self.image_base
        for s in self.sections:
            span = max(s['vsize'], s['rsize'])
            if s['vaddr'] <= rva < s['vaddr'] + span:
                return s['raw'] + (rva - s['vaddr'])
        raise RuntimeError(f'VA {va:#x} not inside any section')

    def read(self, va: int, n: int) -> bytes:
        off = self.foa(va)
        return self.blob[off:off + n]


def sha256(path: Path) -> str:
    h = hashlib.sha256()
    with path.open('rb') as fh:
        for chunk in iter(lambda: fh.read(1 << 20), b''):
            h.update(chunk)
    return h.hexdigest()


def log(line: str) -> None:
    with LOG.open('a', encoding='utf-8') as fh:
        fh.write(line.rstrip('\n') + '\n')


# ---------------------------------------------------------------- 核心

def load_manifest() -> dict:
    return json.loads(MANIFEST.read_text(encoding='utf-8'))


def survey(pe: PE, manifest: dict) -> list[dict]:
    """逐条判断 patch 当前处于 before / after / unknown。"""
    rows = []
    for p in manifest['patches']:
        va = int(p['va'], 16) if isinstance(p['va'], str) else p['va']
        before = bytes.fromhex(p['before'])
        after = bytes.fromhex(p['after'])
        cur = pe.read(va, max(len(before), len(after)))
        state = 'unknown'
        if cur[:len(after)] == after:
            state = 'after'
        elif cur[:len(before)] == before:
            state = 'before'
        elif before == after:
            state = 'noop'
        rows.append(dict(group=p['group'], name=p['name'], va=va, state=state,
                         before=before, after=after, cur=cur, note=p.get('note', '')))
    return rows


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__,
                                 formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument('mode', choices=('status', 'apply', 'revert', 'verify'))
    ap.add_argument('--expect-exe-sha256', dest='expect_sha')
    ap.add_argument('--only', help='只处理名字含该子串的 patch（默认全部）')
    args = ap.parse_args()

    if not EXE.exists():
        print(json.dumps({'error': f'client not found: {EXE}'}, ensure_ascii=False))
        return 2

    manifest = load_manifest()
    pe = PE(EXE)
    if pe.image_base != manifest['image_base']:
        print(json.dumps({'error': 'image base mismatch'}, ensure_ascii=False))
        return 2

    rows = survey(pe, manifest)
    if args.only:
        sel = [r for r in rows if args.only in r['name']]
    else:
        sel = rows

    counts = {}
    for r in rows:
        counts[r['state']] = counts.get(r['state'], 0) + 1

    if args.mode in ('status', 'verify'):
        report = {
            'exe': str(EXE),
            'exe_sha256': sha256(EXE),
            'file_size': EXE.stat().st_size,
            'patch_count': len(rows),
            'state_counts': counts,
            'all_applied': counts.get('after', 0) == len(rows),
            'all_original': counts.get('before', 0) == len(rows),
            'details': [{'group': r['group'], 'name': r['name'], 'va': hex(r['va']),
                         'state': r['state']} for r in sel],
        }
        print(json.dumps(report, ensure_ascii=False, indent=2))
        return 0 if args.mode == 'status' else (0 if counts.get('unknown', 0) == 0 else 1)

    # ---- 写入路径
    current_sha = sha256(EXE)
    if not args.expect_sha or args.expect_sha.lower() != current_sha:
        print(json.dumps({'error': 'need exact --expect-exe-sha256; no write',
                          'exe_sha256': current_sha}, ensure_ascii=False))
        return 2

    want = 'after' if args.mode == 'apply' else 'before'
    todo = [r for r in sel if r['state'] != want and r['state'] != 'noop']
    if any(r['state'] == 'unknown' for r in sel):
        bad = [hex(r['va']) for r in sel if r['state'] == 'unknown']
        print(json.dumps({'error': 'owned bytes do not match either exact state; no write',
                          'va': bad}, ensure_ascii=False))
        return 3
    if not todo:
        print(json.dumps({'state': 'already ' + want, 'exe_sha256': current_sha,
                          'changed': 0}, ensure_ascii=False))
        return 0

    # 冲突检查：两条 patch 的字节区间不得重叠
    spans = sorted((r['va'], r['va'] + max(len(r['before']), len(r['after'])), r['name'])
                   for r in sel)
    for (a1, e1, n1), (a2, e2, n2) in zip(spans, spans[1:]):
        if e1 > a2:
            print(json.dumps({'error': 'overlapping patches', 'a': n1, 'b': n2},
                             ensure_ascii=False))
            return 3

    data = bytearray(pe.blob)
    written = []
    for r in todo:
        off = pe.foa(r['va'])
        want_bytes = r['after'] if want == 'after' else r['before']
        have_bytes = r['cur'][:len(want_bytes)]
        if have_bytes != want_bytes:
            # 逐字节只写真正不同的位置
            for i, (a, b) in enumerate(zip(have_bytes, want_bytes)):
                if a != b:
                    data[off + i] = b
            written.append(hex(r['va']))
    if not written:
        print(json.dumps({'state': 'no byte differed', 'changed': 0}, ensure_ascii=False))
        return 0

    tmp = EXE.with_suffix('.exe.fontcn-align.tmp')
    tmp.write_bytes(bytes(data))
    os.replace(tmp, EXE)
    after_sha = sha256(EXE)

    pe2 = PE(EXE)
    post = survey(pe2, manifest)
    bad = [hex(r['va']) for r in post if r['state'] != want]
    if bad:
        log(f'{args.mode} FAILED post-check: {bad}')
        print(json.dumps({'error': 'post-write check failed', 'va': bad}, ensure_ascii=False))
        return 4

    RECEIPT.write_text(json.dumps({
        'state': args.mode,
        'exe': str(EXE),
        'exe_before_sha256': current_sha,
        'exe_after_sha256': after_sha,
        'changed_vas': written,
        'patch_count': len(rows),
        'client_started_or_stopped_by_ai': False,
    }, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
    log(f'{args.mode} ok: {len(written)} sites, sha {current_sha[:12]} -> {after_sha[:12]}')
    print(json.dumps({'state': args.mode, 'changed_sites': len(written),
                      'exe_sha256': after_sha}, ensure_ascii=False))
    return 0


if __name__ == '__main__':
    sys.exit(main())
