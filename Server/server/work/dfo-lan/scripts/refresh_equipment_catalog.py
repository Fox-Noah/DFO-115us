# -*- coding: utf-8 -*-
"""Keep the server's equipment catalog locked to the client's live PVF.

Ruling 20260918: both ends must read the same Script.pvf. The server cannot
parse the encrypted client archive (its reader wants the inner plaintext), so
the launcher runs this before starting the server: compare the catalog's
recorded PVF checksum with the live file; on mismatch re-derive, through the
pvfUtility CLI (the only sanctioned PVF parser), every catalog field the
server actually consumes:

    [minimum level] [grade] [rarity] [durability]      -> numeric tokens
    [attach type] [equipment type] [usable job]
    [usable grow type]                                  -> tag/numeric tokens

Everything else in a row is left untouched. A matching checksum is a fast
no-op (~seconds of hashing), so normal starts pay almost nothing.

Incremental refresh (20260921): a changed PVF used to force a full
re-decompile of every catalog row even when no equipment entry had changed.
The refresh is now diff-driven: `hash-index` returns each row's entry-body
SHA-256 without the decompile/text conversion, the result is compared with the
sidecar the previous refresh wrote, and only rows whose body actually changed
are decompiled and re-derived. A skill-only PVF edit therefore costs one hash
pass and zero row work. If the CLI lacks `hash-index`, or no sidecar exists
yet, the refresh falls back to the full path unchanged (fail-open, never
blocks a launch).
"""
import argparse, datetime, hashlib, json, os, re, subprocess, sys, tempfile

DEFAULT_CLI = r'工具区/pvf-cli\Pvf110.Cli.dll'
NUMERIC_FIELDS = ('[minimum level]', '[grade]', '[rarity]', '[durability]')
TAG_FIELDS = ('[attach type]',)
MISSING_ABORT_RATIO = 0.05


def sha256_of(path):
    h = hashlib.sha256()
    with open(path, 'rb') as f:
        for chunk in iter(lambda: f.read(1 << 22), b''):
            h.update(chunk)
    return h.hexdigest()


def block_value_int(text, key):
    m = re.search(r'^' + re.escape(key) + r'[ \t]*\r?\n[ \t]+(-?\d+)[ \t]*$', text, re.M)
    return int(m.group(1)) if m else None


def block_value_tag(text, key):
    m = re.search(r'^' + re.escape(key) + r'[ \t]*\r?\n[ \t]+(\[[^\]]+\])[ \t]*$', text, re.M)
    return m.group(1) if m else None


def block_list_until_close(text, key):
    m = re.search(r'^' + re.escape(key) + r'[ \t]*\r?\n(.*?)^\[/' + re.escape(key[1:-1]) + r'\][ \t]*$',
                  text, re.M | re.S)
    if not m:
        return None
    return m.group(1)


def tag_tokens(old, lines):
    out = []
    for line in lines:
        m = re.match(r'^[ \t]+(\[[^\]]+\])[ \t]*$', line)
        if not m:
            continue
        text = m.group(1)
        value = 0
        for tok in old:
            if tok.get('type') == 6 and tok.get('text') == text:
                value = tok.get('value', 0)
                break
        out.append({'type': 6, 'value': value, 'text': text})
    return out


def int_tokens(lines):
    out = []
    for line in lines:
        m = re.match(r'^[ \t]+(-?\d+)[ \t]*$', line)
        if m:
            out.append({'type': 0, 'value': int(m.group(1))})
    return out


def refreshed_fields(old_fields, text):
    """Return (new_fields, changed) with the consumed fields re-derived from
    one decompiled block; absent-in-source keys are removed."""
    new = dict(old_fields)
    changed = False

    def put(key, tokens):
        nonlocal changed
        if not tokens:
            if key in new:
                del new[key]
                changed = True
            return
        if new.get(key) != tokens:
            new[key] = tokens
            changed = True

    for key in NUMERIC_FIELDS:
        v = block_value_int(text, key)
        put(key, [{'type': 0, 'value': v}] if v is not None else None)

    for key in TAG_FIELDS:
        v = block_value_tag(text, key)
        put(key, tag_tokens(new.get(key, []), ['\t' + v]) if v is not None else None)

    # [equipment type]: tag line then one numeric line.
    tag = block_value_tag(text, '[equipment type]')
    if tag is not None:
        tail = re.search(r'^' + re.escape('[equipment type]') +
                         r'[ \t]*\r?\n[ \t]+\[[^\]]+\][ \t]*\r?\n[ \t]+(-?\d+)[ \t]*$', text, re.M)
        tokens = tag_tokens(new.get('[equipment type]', []), ['\t' + tag])
        if tail:
            tokens = tokens + [{'type': 0, 'value': int(tail.group(1))}]
        put('[equipment type]', tokens)

    body = block_list_until_close(text, '[usable job]')
    if body is not None:
        put('[usable job]', tag_tokens(new.get('[usable job]', []), body.splitlines(True)))

    body = block_list_until_close(text, '[usable grow type]')
    if body is not None:
        put('[usable grow type]', int_tokens(body.splitlines(True)))
        if not new.get('[usable grow type]'):
            del new['[usable grow type]']
    elif '[usable grow type]' in new and not block_list_until_close(text, '[usable grow type]'):
        # Key genuinely absent from source: keep only if the source really has
        # no such block. block_list_until_close returned None for both cases
        # (absent and malformed), so only remove when the block is absent.
        if not re.search(r'^\[usable grow type\]', text, re.M):
            del new['[usable grow type]']
            changed = True

    return new, changed


def write_lines(path, lines):
    with open(path, 'w', encoding='utf-8', newline='\n') as f:
        for line in lines:
            f.write(line + '\n')


def read_entry_hashes(cli, pvf_path, paths_file, index_file):
    """条目本体哈希：每行 <path>\\t<sha256>\\t<len>；返回 {path: sha256}。

    `-` 表示该路径在 PVF 中不存在，不入字典（下次同样缺失 -> 视为未变化）。
    命令不可用或失败返回 None，调用方回退全量。
    """
    env = dict(os.environ, PVF_PATH=pvf_path)
    try:
        rc = subprocess.run(['dotnet', cli, 'hash-index', paths_file, index_file],
                            stdout=subprocess.DEVNULL, stderr=subprocess.PIPE,
                            text=True, env=env).returncode
    except OSError as exc:
        print(f'equipment-catalog lock: hash-index unavailable ({exc}); full refresh')
        return None
    if rc != 0:
        print(f'equipment-catalog lock: hash-index rc={rc}; full refresh')
        return None
    out = {}
    try:
        with open(index_file, encoding='utf-8', errors='replace') as f:
            for line in f:
                parts = line.rstrip('\n').split('\t')
                if len(parts) >= 3 and parts[2] != '-1':
                    out[parts[0]] = parts[1]
    except OSError:
        return None
    return out


def load_sidecar(path):
    try:
        with open(path, encoding='utf-8') as f:
            entries = json.load(f).get('entries')
        return entries if isinstance(entries, dict) else None
    except Exception:
        return None


def save_sidecar(path, entries, pvf_path):
    tmp = path + '.tmp'
    with open(tmp, 'w', encoding='utf-8') as f:
        json.dump({
            'note': ('entry-body sha256 of the catalog rows; the refresh decompiles only rows '
                     'whose value changed, so keep this in step with the catalog'),
            'pvf': pvf_path.replace(os.sep, '/'),
            'entries': entries,
        }, f, ensure_ascii=False)
    os.replace(tmp, path)


def parse_blocks(text):
    blocks = {}
    cur, buf = None, []
    for line in text.splitlines(True):
        m = re.match(r'^=== (\S+) \(', line)
        if m:
            if cur:
                blocks[cur] = ''.join(buf)
            cur, buf = m.group(1), []
        elif cur is not None:
            buf.append(line)
    if cur:
        blocks[cur] = ''.join(buf)
    return blocks


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument('--pvf', required=True, help='client Script.pvf (the lock target)')
    ap.add_argument('--catalog', required=True)
    ap.add_argument('--cli', default=os.environ.get('PVF_CLI_DLL', DEFAULT_CLI))
    ap.add_argument('--workdir', default=None)
    ap.add_argument('--full', action='store_true', help='ignore the body-hash sidecar and re-derive every row')
    args = ap.parse_args()

    if not os.path.isfile(args.pvf):
        print(f'equipment-catalog lock: PVF not found: {args.pvf}; keeping existing catalog')
        return 0
    checksum = sha256_of(args.pvf)

    cat = json.load(open(args.catalog, encoding='utf-8'))
    src = cat.get('source', {})
    if src.get('checksum') == checksum and src.get('format') == 'pvf110-live':
        print(f'equipment-catalog lock: checksum match ({checksum[:12]}...), catalog is current')
        return 0

    workdir = args.workdir or os.path.join(os.path.dirname(os.path.abspath(args.catalog)), '.catalog-refresh')
    os.makedirs(workdir, exist_ok=True)
    paths_file = os.path.join(workdir, 'paths.txt')
    all_paths = [r['Path'] for r in cat['rows']]
    write_lines(paths_file, all_paths)

    if not os.path.isfile(args.cli):
        print(f'equipment-catalog lock: pvfUtility CLI missing: {args.cli}; keeping existing catalog')
        return 0

    index_file = os.path.join(workdir, 'index.txt')
    sidecar_path = os.path.join(workdir, 'body-hashes.json')
    decomp_file = os.path.join(workdir, 'decompile.txt')

    # 1) 本体哈希 pass：读条目本体，不做文本转换（比全量解编译便宜得多）。
    known = None if args.full else load_sidecar(sidecar_path)
    current = read_entry_hashes(args.cli, args.pvf, paths_file, index_file)
    if current is None or known is None:
        targets = all_paths
        mode = 'full'
        absent = []
    else:
        targets = [p for p in all_paths if known.get(p) != current.get(p)]
        absent = [p for p in all_paths if p not in current]
        mode = 'diff'

    missing = []
    changed_rows = 0
    if targets:
        changed_paths_file = os.path.join(workdir, 'changed-paths.txt')
        write_lines(changed_paths_file, targets)
        env = dict(os.environ, PVF_PATH=args.pvf)
        with open(decomp_file, 'w', encoding='utf-8') as out:
            rc = subprocess.run(['dotnet', args.cli, 'batch-decompile', changed_paths_file],
                                stdout=out, stderr=subprocess.STDOUT, env=env).returncode
        if rc != 0:
            print(f'equipment-catalog lock: batch-decompile failed rc={rc}; keeping existing catalog')
            return 3
        blocks = parse_blocks(open(decomp_file, encoding='utf-8', errors='replace').read())

        missing = [p for p in targets if p not in blocks]
        if len(missing) > MISSING_ABORT_RATIO * max(1, len(targets)):
            print(f'equipment-catalog lock: {len(missing)} rows absent from PVF output; aborting refresh')
            return 3

        for r in cat['rows']:
            block = blocks.get(r['Path'])
            if block is None:
                continue
            new_fields, changed = refreshed_fields(r['Fields'], block)
            if changed:
                r['Fields'] = new_fields
                changed_rows += 1

    if current is not None:
        # 首次/强制全量时同一趟播种 sidecar，之后即可走增量。
        save_sidecar(sidecar_path, current, args.pvf)

    cat['source'] = {
        'format': 'pvf110-live',
        'note': ('locked to the client PVF by scripts/refresh_equipment_catalog.py; '
                 'wear/drop fields re-derived via pvfUtility batch-decompile on checksum mismatch'),
        'path': args.pvf.replace(os.sep, '/'),
        'size': os.path.getsize(args.pvf),
        'checksum': checksum,
        'loaded_at': datetime.datetime.now(datetime.timezone.utc).isoformat(),
        'rows_changed': changed_rows,
        'rows_absent': len(missing) if mode == 'full' else len(absent),
        'refresh_mode': mode,
        'rows_derived': len(targets),
        'rows_total': len(all_paths),
    }

    fd, tmp = tempfile.mkstemp(dir=os.path.dirname(os.path.abspath(args.catalog)), suffix='.tmp')
    with os.fdopen(fd, 'w', encoding='utf-8') as f:
        json.dump(cat, f, ensure_ascii=False, indent=2)
    os.replace(tmp, args.catalog)
    print(f'equipment-catalog lock: PVF changed -> refreshed {changed_rows} rows '
          f'({len(missing) if mode == "full" else len(absent)} absent) from {args.pvf} '
          f'[{mode}: re-derived {len(targets)}/{len(all_paths)} rows]')
    return 0


if __name__ == '__main__':
    sys.exit(main())
