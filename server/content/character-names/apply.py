"""Name third awakenings from their existing second-awakening identities."""
import argparse
import json
from pathlib import Path
import re
import sys
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT / 'script'
sys.path.insert(0, str(HERE.parent / 'custom-options'))
PATCHES = next(path for path in (ROOT / '补丁合集', ROOT / 'Server' / 'client-patchs')
               if (path / 'skill-variation-access/dstr_codec.py').is_file())
sys.path.insert(0, str(PATCHES / 'skill-variation-access'))
from skill_catalog import registry  # noqa: E402
from dstr_codec import unwrap, wrap  # noqa: E402


def table(text):
    rows = {}
    for match in re.finditer(r'(?m)^(\d+)>([^\r\n]*)', text):
        ident = int(match[1])
        if ident in rows:
            raise ValueError('Duplicate DSTR identity ' + str(ident))
        rows[ident] = match[2]
    return rows


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--apply', action='store_true')
    args = parser.parse_args()
    args.work.mkdir(parents=True, exist_ok=True)
    design = json.loads((HERE / 'design.json').read_text('utf8'))
    dstr = ROOT / 'dstr.dat'
    dstr_before = dstr.read_bytes()
    dstr_text, size = unwrap(dstr_before)
    rows = table(dstr_text)
    before_rows = args.work / 'before-dstr-rows.json'
    saved_rows = {row['id']: row for row in json.loads(before_rows.read_text('utf8'))} if before_rows.exists() else {}
    character_paths = dict(registry(SCRIPT / 'list/character.lst', 'chr'))
    uv_path = 'string/character.uv.str'
    uv_before = (SCRIPT / uv_path).read_bytes()
    uv_text = uv_before.decode('utf-16-le')
    uv_after = uv_text
    updates, changes, identities = {}, {}, []

    for job_key, uv_keys in design['uv_third_name_keys'].items():
        job = int(job_key)
        rel = character_paths[job]
        before = (SCRIPT / rel).read_bytes()
        encoding = 'utf-8-sig' if before.startswith(b'\xef\xbb\xbf') else 'utf8'
        text = before.decode(encoding)
        replacements = []
        for grow, uv_key in enumerate(uv_keys, 1):
            base = 0x6059cbe + job * 21 + grow - 1
            second, old = rows[base + 10], rows[base + 15]
            if not second or re.search(r'Undecided|未定|待定', second, re.I):
                raise ValueError(f'Missing actual second-awakening name: {job}/{grow}')
            target = design['third_awakening_prefix'] + second
            original = saved_rows.get(base + 15, {}).get('before', old)
            accepted_names = (original, old, target)
            for ident in (base + 15, base + 15 + 400000000):
                if ident not in rows:
                    if ident == base + 15:
                        raise ValueError('Missing native third-awakening name ' + str(ident))
                    continue
                accepted = accepted_names if ident == base + 15 else (*accepted_names, *design['mirror_placeholders'])
                if rows[ident] not in accepted:
                    raise ValueError('DSTR mirror differs ' + str(ident))
                updates[ident] = target
            if job in design['legacy_dstr_jobs'] and grow <= 4:
                ident = 400002469 + design['legacy_dstr_jobs'].index(job) * 13 + grow - 1
                if rows.get(ident) not in accepted_names:
                    raise ValueError('Legacy character-name identity differs ' + str(ident))
                updates[ident] = target
            uv_pattern = re.compile(rf'(?m)^(growtype_name_{uv_key}>)([^\r\n]*)')
            matches = list(uv_pattern.finditer(uv_after))
            if len(matches) != 1 or matches[0][2] not in accepted_names:
                raise ValueError('UV profession-name identity differs ' + str(uv_key))
            uv_after = uv_pattern.sub(lambda match: match[1] + target, uv_after)

            native_blocks = 0
            for block in re.finditer(r'(?ms)^\[awakening name\][ \t]*\r?\n(.*?)^\[awakening name translation\]', text):
                parents = list(re.finditer(r'(?m)^\[growtype (\d+)\]', text[:block.start()]))
                self_awakening = job in design['self_awakening_jobs'] and grow == 1
                if not self_awakening and (not parents or int(parents[-1][1]) != grow + 1):
                    continue
                cells = list(re.finditer(r'`([^`]*)`', block[1]))
                if len(cells) != 3 or cells[1][1] != second or cells[2][1] not in accepted_names:
                    raise ValueError(f'CHR awakening names differ: {job}/{grow}')
                cell = cells[2]
                replacements.append((block.start(1) + cell.start(1), block.start(1) + cell.end(1), target))
                native_blocks += 1
            identities.append(dict(job=job, grow=grow, second=second, before=old,
                                   after=target, uv_key=uv_key, native_blocks=native_blocks))
        after_text = text
        for begin, end, value in sorted(replacements, reverse=True):
            after_text = after_text[:begin] + value + after_text[end:]
        after = after_text.encode(encoding)
        if after != before:
            changes[rel] = (before, after)
    if uv_after != uv_text:
        changes[uv_path] = (uv_before, uv_after.encode('utf-16-le'))

    dstr_changes = [dict(id=ident, before=rows[ident], after=value)
                    for ident, value in sorted(updates.items()) if rows[ident] != value]
    dstr_after = re.sub(r'(?m)^(\d+)>([^\r\n]*)',
                        lambda match: match[1] + '>' + updates.get(int(match[1]), match[2]), dstr_text)
    encoded = wrap(dstr_after, size) if dstr_changes else dstr_before
    previous_paths = set()
    archive_path = args.work / 'before-sources.zip'
    if archive_path.exists():
        with zipfile.ZipFile(archive_path) as archive:
            previous_paths.update(archive.namelist())
    authored_paths = sorted(previous_paths | set(changes))
    report = dict(applied=args.apply, professions=len(identities),
                  modified_scripts=len(changes), modified_dstr_rows=len(dstr_changes),
                  authored_scripts=len(authored_paths), authored_dstr_rows=len(set(saved_rows) | {row['id'] for row in dstr_changes}),
                  identities=identities, dstr_changes=dstr_changes)
    (args.work / 'names.json').write_text(json.dumps(report, ensure_ascii=False, indent=2) + '\n', encoding='utf8')
    if args.apply:
        for row in dstr_changes:
            saved_rows.setdefault(row['id'], row)
        before_rows.write_text(json.dumps(list(saved_rows.values()), ensure_ascii=False, indent=2) + '\n', encoding='utf8')
        with zipfile.ZipFile(args.work / 'before-sources.zip', 'a', zipfile.ZIP_DEFLATED) as archive:
            saved = set(archive.namelist())
            for rel, (before, _) in changes.items():
                if rel not in saved:
                    archive.writestr(rel, before)
        if dstr.read_bytes() != dstr_before or any((SCRIPT / rel).read_bytes() != before for rel, (before, _) in changes.items()):
            raise RuntimeError('Shared name source changed during authoring; no write')
        for rel, (_, after) in changes.items():
            (SCRIPT / rel).write_bytes(after)
            if (SCRIPT / rel).read_bytes() != after:
                raise OSError('Character-name source write differs ' + rel)
        if dstr_changes:
            dstr.write_bytes(encoded)
            if unwrap(dstr.read_bytes())[0] != dstr_after:
                raise OSError('DSTR character-name write differs')
    (args.work / 'paths.txt').write_text('\n'.join(authored_paths) + '\n', encoding='utf8')
    print(json.dumps({key: value for key, value in report.items()
                      if key not in ('identities', 'dstr_changes')}, ensure_ascii=False))


if __name__ == '__main__':
    main()
