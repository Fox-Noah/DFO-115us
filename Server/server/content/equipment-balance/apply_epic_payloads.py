"""Register and write independent epic-body APD payloads.

The epic body roots need their own appendage files so the body effect and the
four local random options never share one appendage id: a shared id is capped by
[max overlap] 1 and they would overwrite each other.

This entry reads the top-level appendages array that the main design files
already carry. A separate modern sub-document is merged into the main
configuration by the owning group; this tool never reads a sub-document, so the
same payload can not be gathered twice.

It does not allocate ids, does not choose an enum, does not tune parameters and
does not repair formatting. It verifies each entry against the live appendage
registry and the live script text, builds the whole round in memory, keeps the
exact original bytes, and only then writes.

A root normally names its payload with a literal [appendage] line inside an EQU
change. Two exact native indirect contracts are accepted: continuation damage
holds its single child id in float data; remodel Multiple holds mode 0/1 and
child id in its first two int cells, and scales the child's int/float vector by
the source equipment's real remodel stage before restoring the template. The
latter child must only be reached through its parent, never also directly hung
on the EQU. Both payloads belong to the same MAIN and retain the existing active
owner and cycle gates. No other parent type or arbitrary numeric reference is
inferred.

Usage:
  python -X utf8 apply_epic_payloads.py --root .
      --design-dir Server/server/content/equipment-balance
      --work 任务区/史诗本体特色复核_20261026 [--apply]

The default run only writes work/epic-payload-plan.json. --apply additionally
requires the involved main configurations to declare status "ready" or
"complete"; a draft still yields a readable proposal. --apply writes
work/epic-payload-paths.txt and work/epic-payload-before.zip, which holds the
exact original bytes of the existing sources it overwrites (never a PVF copy,
and never an entry for a file that does not exist yet).

Exit codes: 0 done, 1 configuration or source error, 2 --apply refused by the
status gate, 3 a source changed after it was read (nothing written).
"""
from pathlib import Path
from datetime import datetime
import argparse
import collections
import json
import re
import sys
import zipfile

HERE = Path(__file__).resolve().parent
DESIGN_FILES = (
    ('shoes', 'epic-design-shoes.json'),
    ('armor', 'epic-design-armor.json'),
    ('weapons', 'epic-design-weapons.json'),
    ('jewelry', 'epic-design-jewelry.json'),
    ('special', 'epic-design-special.json'),
)
APPLY_STATUSES = frozenset(('ready', 'complete'))
# The body namespace this configuration owns. Nothing outside it is touched.
NAMESPACE = 'appendage/equipment/local_epic_body'
NAMESPACE_DIR = 'equipment/local_epic_body'
# Script-relative registry that maps appendage id to the .apd it loads.
REGISTRY = 'list/appendage.lst'
BEFORE_ARCHIVE = 'epic-payload-before.zip'
PATHS_FILE = 'epic-payload-paths.txt'
PLAN_FILE = 'epic-payload-plan.json'
ENTRY_SUFFIX = '.apd'
BOM = b'\xef\xbb\xbf'
# Both accepted spellings name the same file; the registry line this round
# appends uses the registry's own relative spelling, not a made-up one.
PATH_PREFIXES = (NAMESPACE + '/', NAMESPACE_DIR + '/')
ID_PAIR = re.compile(r'^\t(\d+)\r?$')
PATH_LINE = re.compile(r'^\t(.+?)\r?$')
LINE_BREAK = re.compile(r'\r?\n')


class DesignError(RuntimeError):
    """A configuration or source problem that stops the whole round."""


class SourceDrift(DesignError):
    """A target source changed after this round read it; nothing is written."""


def fail(message):
    raise DesignError(message)


def stamp(moment=None):
    return (moment or datetime.now()).replace(microsecond=0).isoformat()


def lf(value):
    return value.replace('\r\n', '\n').replace('\r', '\n')


def read_json(path):
    try:
        raw = path.read_bytes()
    except OSError as error:
        fail('%s: 无法读取（%s）' % (path, error))
    try:
        return json.loads(raw.decode('utf-8-sig'))
    except (UnicodeDecodeError, ValueError) as error:
        fail('%s: JSON 无法解析（%s）' % (path, error))


def write_json(path, value):
    path.write_text(json.dumps(value, ensure_ascii=False, indent=2) + '\n',
                    encoding='utf8')


def apd_type(text):
    """The [type] cell of an APD, with or without its backtick quoting."""
    match = re.search(r'(?m)^\[type\][ \t]*$\n[ \t]*([^\n]*)', lf(text))
    if not match:
        return ''
    value = match.group(1).strip()
    if len(value) >= 2 and value[0] == value[-1] == '\x60':
        value = value[1:-1].strip()
    return value


def apd_float_cell(text):
    """Every number of the single [float data] cell, in source order."""
    body = lf(text)
    match = re.search(r'(?m)^\[float data\][ \t]*$\n(.*?)^\[/float data\][ \t]*$',
                      body, re.S)
    if not match:
        return []
    return [token.group(0) for token in re.finditer(r'-?\d+(?:\.\d+)?', match.group(1))]


def apd_remodel_vector(text, kind):
    """One complete numeric vector for the exact remodel Multiple contract.

    Unlike the legacy continuation reader, this never extracts digits from a
    string or another block. Native mode 0 selects ints; mode 1 selects floats.
    """
    matches = re.findall(r'(?m)^\[' + kind + r' data\][ \t]*$\n'
                         r'(.*?)^\[/' + kind + r' data\][ \t]*$',
                         lf(text), re.S)
    if len(matches) != 1:
        return []
    tokens = matches[0].split()
    pattern = (r'[+-]?\d+' if kind == 'int' else
               r'[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?')
    return tokens if all(re.fullmatch(pattern, token) for token in tokens) else []


def same_number(token, ident):
    """88005, 88005.0 and 88005.000 name one id; 88005.5 does not."""
    try:
        value = float(token)
    except (TypeError, ValueError):
        return False
    if value != int(value):
        return False
    return int(value) == ident


def design_path(raw, label):
    """Map a configured path onto this namespace without guessing.

    Returns (script_relative, spelling). Both spellings name one real file, so
    either is accepted; nothing outside the namespace is ever reachable.
    """
    if not isinstance(raw, str) or not raw.strip():
        fail('%s: path 必须是非空字符串' % label)
    value = raw.replace('\\', '/').strip()
    parts = value.split('/')
    if value.startswith('/') or ':' in value or any(p in ('', '.', '..') for p in parts):
        fail('%s: 路径越界或不合法（%s）' % (label, raw))
    if not value.lower().endswith(ENTRY_SUFFIX):
        fail('%s: 只允许 %s（%s）' % (label, ENTRY_SUFFIX, raw))
    for prefix in PATH_PREFIXES:
        if value.startswith(prefix):
            spelling = ('appendage-relative' if prefix == PATH_PREFIXES[1]
                        else 'script-relative')
            return NAMESPACE + '/' + value[len(prefix):], spelling
    fail('%s: path 必须在 %s/ 之下（%s）' % (label, NAMESPACE, raw))


def normalize_registry_path(value):
    """Fold the separator spellings Windows resolves to the same file."""
    return value.replace('\\', '/').strip().lower()


class Registry:
    """The live appendage id-to-path table, kept byte-exact for appending."""

    def __init__(self, script, relative):
        self.relative = relative
        self.path = script / relative
        if not self.path.is_file():
            fail('%s: 缺少 appendage 注册表' % self.path)
        try:
            raw = self.path.read_bytes()
        except OSError as error:
            fail('%s: 无法读取注册表（%s）' % (self.path, error))
        self.original = raw
        self.bom = raw.startswith(BOM)
        body = raw[len(BOM):] if self.bom else raw
        try:
            self.text = body.decode('utf-8')
        except UnicodeDecodeError as error:
            fail('%s: 注册表不是 UTF-8（%s）' % (self.path, error))
        self.newline = '\r\n' if '\r\n' in self.text else '\n'
        self.ids = {}
        self.paths = {}
        self.entries = 0
        self.read_lines()

    def read_lines(self):
        lines = LINE_BREAK.split(self.text)
        if not lines or lines[0].strip() != '#PVF_File':
            fail('%s: 注册表首行不是 #PVF_File，格式与现役不同' % self.path)
        index = 1
        while index + 1 < len(lines):
            id_match = ID_PAIR.match(lines[index])
            path_match = PATH_LINE.match(lines[index + 1])
            if not id_match or not path_match:
                break
            ident = int(id_match.group(1))
            value = path_match.group(1).strip()
            if not value:
                break
            key = normalize_registry_path(value)
            if ident in self.ids and self.ids[ident] != key:
                fail('%s: 注册表内 id %d 已指向两处（%s / %s）'
                     % (self.path, ident, self.ids[ident], key))
            # The live registry deliberately lets several ids load one file, so
            # this table stays id -> path and never claims a path is exclusive.
            self.ids[ident] = key
            self.paths.setdefault(key, []).append(ident)
            self.entries += 1
            index += 2
        if self.entries == 0:
            fail('%s: 未解析到任何 id/path 条目，格式与现役不同' % self.path)

    def lookup_id(self, ident):
        return self.ids.get(ident)

    def lookup_path(self, key):
        """Every id that loads this path; the registry does allow sharing."""
        return list(self.paths.get(key) or ())

    def appended_bytes(self, pairs):
        """Append only this batch's lines; no re-sort, no other field touched."""
        body = self.text
        if not body.endswith('\n'):
            body += self.newline
        chunks = []
        for ident, value in pairs:
            chunks.append('\t' + str(ident) + self.newline)
            chunks.append('\t' + value + self.newline)
        encoded = (body + ''.join(chunks)).encode('utf8')
        return (BOM + encoded) if self.bom else encoded


class Document:
    """One existing script file: exact original bytes for the drift guard."""

    def __init__(self, relative, path):
        self.relative = relative
        self.path = path
        try:
            self.original = path.read_bytes()
        except OSError as error:
            fail('%s: 无法读取源文件（%s）' % (relative, error))


class Owner:
    """A design root that points at one payload."""

    def __init__(self, file_name, ident, verdict, references):
        self.file = file_name
        self.id = ident
        self.verdict = verdict
        self.references = references


class Entry:
    """One configured payload after verification."""

    def __init__(self, ident, script_rel, spelling, text, owners):
        self.id = ident
        self.script_rel = script_rel
        self.spelling = spelling
        self.text = text
        self.owners = owners
        # Declared native parents that spawn this payload; resolved after load.
        self.parents = []


class Round:
    """Verify the configuration, plan every edit in memory, report, then write."""

    def __init__(self, root, design_dir, work):
        self.root = Path(root)
        self.script = self.root / 'script'
        self.design_dir = Path(design_dir)
        self.work = Path(work)
        if not self.script.is_dir():
            fail('%s: 不是项目根，缺少 script 目录' % self.root)
        if not self.design_dir.is_dir():
            fail('%s: design-dir 不是目录' % self.design_dir)
        self.started = stamp()
        self.registry = None
        self.files = []
        self.roots = {}
        self.seen = {}
        self.entries = []
        self.unresolved = []
        self.gate = []
        self.documents = {}
        self.created = []
        self.modified = []
        self.already = []
        self.register = []
        self.counts = collections.Counter()
        self.written = 0

    # -- loading ---------------------------------------------------------
    def load(self):
        for order, (category, name) in enumerate(DESIGN_FILES):
            path = self.design_dir / name
            record = {'file': name, 'category': category, 'order': order,
                      'path': str(path), 'present': path.exists(),
                      'status': None, 'apply_ready': False, 'roots': 0,
                      'appendages': 0}
            self.files.append(record)
            if not path.exists():
                self.gate.append('%s: 主配置缺失，无法确认其已并入的子稿载荷' % name)
                continue
            data = read_json(path)
            status = data.get('status')
            record['status'] = status
            record['apply_ready'] = status in APPLY_STATUSES
            rows = data.get('roots')
            if rows is None:
                rows = []
            if not isinstance(rows, list):
                fail('%s: roots 必须是列表' % name)
            record['roots'] = len(rows)
            for row in rows:
                if not isinstance(row, dict):
                    fail('%s: roots 项必须是对象' % name)
                ident = row.get('root_id')
                if not isinstance(ident, int) or isinstance(ident, bool):
                    fail('%s: root 缺少整数 root_id（%r）' % (name, ident))
                if ident in self.roots:
                    fail('%s: root_id %d 在 %s 与 %s 重复'
                         % (name, ident, self.roots[ident]['file'], name))
                self.roots[ident] = {'file': name, 'verdict': row.get('verdict'),
                                     'row': row}
            entries = data.get('appendages')
            if entries is None:
                continue
            if not isinstance(entries, list):
                fail('%s: 顶层 appendages 必须是列表' % name)
            record['appendages'] = len(entries)
            for index, entry in enumerate(entries):
                self.load_entry(name, record, index, entry)

    def load_entry(self, file_name, record, index, entry):
        label = '%s appendages[%d]' % (file_name, index)
        if not isinstance(entry, dict):
            fail('%s: 必须是对象' % label)
        for key in ('id', 'path', 'text', 'owner_roots'):
            if key not in entry:
                fail('%s: 缺少 %s' % (label, key))
        ident = entry['id']
        if not isinstance(ident, int) or isinstance(ident, bool):
            fail('%s: id 必须是整数（%r）' % (label, ident))
        if ident <= 0:
            fail('%s: id 必须是正整数（%r）' % (label, ident))
        parents = entry.get('parent_appendages')
        if parents is None:
            parents = []
        if not isinstance(parents, list):
            fail('%s: parent_appendages 必须是整数列表' % label)
        for parent in parents:
            if not isinstance(parent, int) or isinstance(parent, bool) or parent <= 0:
                fail('%s: parent_appendages 项必须是正整数（%r）' % (label, parent))
            if parent == ident:
                fail('%s: parent_appendages 不能指向自身（%d）' % (label, ident))
        if len(set(parents)) != len(parents):
            fail('%s: parent_appendages 内重复' % label)
        script_rel, spelling = design_path(entry['path'], label)
        text = entry['text']
        if not isinstance(text, str) or not text.strip():
            fail('%s: text 必须是完整原生 APD 文本（不能为空）' % label)
        owners = entry['owner_roots']
        if not isinstance(owners, list) or not owners:
            fail('%s: owner_roots 必须是至少一个 root_id 的列表' % label)
        resolved = []
        for owner in owners:
            if not isinstance(owner, int) or isinstance(owner, bool):
                fail('%s: owner_roots 只能是整数 root_id（%r）' % (label, owner))
            known = self.roots.get(owner)
            if known is None:
                fail('%s: owner_root %d 不在任何主配置的 roots 中' % (label, owner))
            if known['file'] != file_name:
                fail('%s: owner_root %d 属于 %s，必须与载荷同文件'
                     % (label, owner, known['file']))
            resolved.append(Owner(file_name, owner, known['verdict'],
                                  self.references(known['row'], ident)))
        prior = self.seen.get(ident)
        if prior is not None:
            # Same id may only repeat as an exact duplicate of the same payload.
            if prior.text != text or prior.script_rel != script_rel:
                fail('%s: id %d 重复出现且 text/path 不一致' % (label, ident))
            known = {o.id for o in prior.owners}
            for owner in resolved:
                if owner.id not in known:
                    prior.owners.append(owner)
            for parent in parents:
                if parent not in prior.parents:
                    prior.parents.append(parent)
            return
        payload = Entry(ident, script_rel, spelling, text, resolved)
        # resolve_parents enforces the MAIN definition boundary, independently
        # of the roots' references and the eventual active-owner decision.
        payload.file = file_name
        payload.parents = list(parents)
        self.seen[ident] = payload

    @staticmethod
    def reach_kind(owner, entry):
        """'direct', 'parent', 'direct+parent', or '' when the root reach none."""
        direct = bool(owner.references)
        indirect = False
        for parent in getattr(entry, 'chain', ()):
            for parent_owner in parent.owners:
                if parent_owner.id != owner.id:
                    continue
                if parent_owner.references and parent_owner.verdict == 'revise':
                    indirect = True
        if direct and indirect:
            return 'direct+parent'
        if direct:
            return 'direct'
        return 'parent' if indirect else ''

    def reached(self, owner, entry):
        """Whether this root reaches the payload at all, by either route.

        Indirect means the root names a same-MAIN parent whose exact native
        continuation float-id or remodel Multiple mode/int-id contract has
        already been verified. A remodel child cannot also be directly hung.
        """
        return bool(self.reach_kind(owner, entry))

    @staticmethod
    def references(row, ident):
        """Whether a root actually wires this appendage id into its changes."""
        pattern = re.compile(r'\[appendage\][ \t]*\r?\n[ \t]*' + str(ident)
                             + r'(?:\r?\n|$)')
        changes = row.get('changes')
        if not isinstance(changes, list):
            return False
        for change in changes:
            if not isinstance(change, dict):
                continue
            keys = ('text',) if change.get('op') == 'append_block' else ('after',)
            for key in keys:
                value = change.get(key)
                if isinstance(value, str) and pattern.search(lf(value)):
                    return True
        return False

    # -- planning --------------------------------------------------------
    def plan(self):
        self.registry = Registry(self.script, REGISTRY)
        claimed = {}
        for ident, entry in self.seen.items():
            other = claimed.get(entry.script_rel)
            if other is not None and other != ident:
                fail('id %d 与 id %d 配置了同一个目标 %s'
                     % (other, ident, entry.script_rel))
            claimed[entry.script_rel] = ident
        # Parents resolve only once every payload has been read, so the outcome
        # never depends on entry order or which id happens to come first.
        for entry in sorted(self.seen.values(), key=lambda item: item.id):
            self.resolve_parents(entry)
        for entry in sorted(self.seen.values(), key=lambda item: item.id):
            self.plan_entry(entry)

    def resolve_parents(self, entry):
        """Bind declared parents using only two witnessed native contracts.

        continuation damage retains its single float-id rule unchanged.
        remodel Multiple uses int[0] mode (0=int, 1=float), int[1] exact child
        id, and a nonempty child vector of that kind. The factory accepts at
        least two ints; further numeric cells never become guessed references.
        It scales one child template by the real stage and restores it, rather
        than layering child attachments. An unreached parent still leaves the
        payload inactive under the existing root/owner checks.
        """
        entry.chain = []
        if not entry.parents:
            return
        for parent_id in entry.parents:
            parent = self.seen.get(parent_id)
            if parent is None:
                fail('载荷 %d: parent_appendages 指向未配置的 %d'
                     % (entry.id, parent_id))
            if parent.file != entry.file:
                fail('载荷 %d: 父 %d 属于另一份主配置，不能跨文件'
                     % (entry.id, parent_id))
            parent_type = apd_type(parent.text)
            if parent_type == 'continuation damage':
                numbers = apd_float_cell(parent.text)
                if not numbers:
                    fail('载荷 %d: 父 %d 没有 [float data] 值' % (entry.id, parent_id))
                if len(numbers) != 1:
                    fail('载荷 %d: 父 %d 的 [float data] 有 %d 个值，合同要求唯一'
                         % (entry.id, parent_id, len(numbers)))
                if not same_number(numbers[0], entry.id):
                    fail('载荷 %d: 父 %d 的 [float data] 为 %r，与子 id 不符'
                         % (entry.id, parent_id, numbers[0]))
            elif parent_type == 'remodel Multiple':
                numbers = apd_remodel_vector(parent.text, 'int')
                if len(numbers) < 2 or int(numbers[0]) not in (0, 1):
                    fail('载荷 %d: remodel Multiple 父 %d 须有 int[0]=0/1、int[1]=子ID'
                         % (entry.id, parent_id))
                if int(numbers[1]) != entry.id:
                    fail('载荷 %d: remodel Multiple 父 %d 的 int[1]=%s，与子 id 不符'
                         % (entry.id, parent_id, numbers[1]))
                kind = 'int' if int(numbers[0]) == 0 else 'float'
                if not apd_remodel_vector(entry.text, kind):
                    fail('载荷 %d: remodel Multiple 父 %d 的 mode=%s 要求子有非空合法 [%s data]'
                         % (entry.id, parent_id, numbers[0], kind))
                direct = [owner.id for owner in entry.owners
                          if owner.verdict == 'revise' and owner.references]
                if direct:
                    fail('载荷 %d: remodel Multiple 子不能由 EQU 再直挂而双算（roots=%s）'
                         % (entry.id, direct))
            else:
                fail('载荷 %d: 父 %d 的 type 为 %r，只接受 continuation damage 或 remodel Multiple'
                     % (entry.id, parent_id, parent_type))
            entry.chain.append(parent)
        self.check_cycles(entry)

    def check_cycles(self, entry):
        """Follow every declared parent; a loop can never activate a payload."""
        for parent_id in entry.parents:
            seen = [entry.id]
            current = parent_id
            while current is not None:
                if current in seen:
                    fail('载荷 %d: parent_appendages 形成循环（%s）'
                         % (entry.id, ' -> '.join(map(str, seen + [current]))))
                seen.append(current)
                node = self.seen.get(current)
                current = node.parents[0] if node and node.parents else None

    def plan_entry(self, entry):
        active = [o for o in entry.owners if o.verdict == 'revise']
        inactive = [o for o in entry.owners if o.verdict != 'revise']
        record = {
            'id': entry.id,
            'configured_path': entry.script_rel,
            'script_path': entry.script_rel,
            'path_spelling': entry.spelling,
            'text_chars': len(entry.text),
            'owner_roots': [o.id for o in entry.owners],
            'active_roots': [o.id for o in active],
            'inactive_roots': [o.id for o in inactive],
            'owner_files': [],
            'parent_appendages': [p.id for p in getattr(entry, 'chain', ())],
            'active_paths': {str(o.id): self.reach_kind(o, entry)
                             for o in active},
            'action': None,
            'note': '',
        }
        self.entries.append(record)
        self.counts['configured'] += 1
        if not active:
            record['action'] = 'unresolved'
            record['note'] = '没有 verdict=revise 的 owner_root，未激活'
            self.unresolved.append({'issue': 'no-active-owner', 'id': entry.id,
                                    'path': entry.script_rel,
                                    'owner_roots': record['owner_roots']})
            self.counts['unresolved'] += 1
            return
        missing = [o.id for o in active if not self.reached(o, entry)]
        if missing:
            record['action'] = 'unresolved'
            record['note'] = 'revise 根既未直挂该 id，也未通过合法父载荷到达'
            self.unresolved.append({'issue': 'owner-without-reference',
                                    'id': entry.id, 'path': entry.script_rel,
                                    'roots': missing})
            self.counts['unresolved'] += 1
            return
        for owner in active:
            if owner.file not in record['owner_files']:
                record['owner_files'].append(owner.file)
        self.verify_registry(entry, record)
        if record['action'] == 'unresolved':
            return
        self.verify_file(entry, record)

    def verify_registry(self, entry, record):
        known = self.registry.lookup_id(entry.id)
        key = entry.script_rel.lower()
        holders = self.registry.lookup_path(key)
        if known is not None and known != key:
            record['action'] = 'unresolved'
            record['note'] = '注册表中该 id 已指向另一路径 %s' % known
            self.unresolved.append({'issue': 'id-used-by-other-path',
                                    'id': entry.id, 'path': entry.script_rel,
                                    'registered': known})
            self.counts['unresolved'] += 1
            return
        if holders and entry.id not in holders:
            record['action'] = 'unresolved'
            record['note'] = '注册表中该路径已由 id %s 使用' % ','.join(map(str, holders))
            self.unresolved.append({'issue': 'path-used-by-other-id',
                                    'id': entry.id, 'path': entry.script_rel,
                                    'registered': holders})
            self.counts['unresolved'] += 1
            return
        if known is not None:
            record['registry_state'] = 'already'
            return
        record['registry_state'] = 'append'
        self.register.append((entry.id, entry.script_rel))

    def verify_file(self, entry, record):
        path = self.script / entry.script_rel
        try:
            resolved = path.resolve()
            base = (self.script / NAMESPACE).resolve()
        except OSError as error:
            fail('%s: 无法解析目标路径（%s）' % (entry.script_rel, error))
        if base not in resolved.parents:
            fail('%s: 目标不在 %s/ 之下' % (entry.script_rel, NAMESPACE))
        body = entry.text.encode('utf8')
        if not path.exists():
            record['action'] = 'create'
            self.created.append((entry, resolved, body))
            self.counts['created'] += 1
            return
        document = Document(entry.script_rel, resolved)
        if document.original == body:
            record['action'] = 'already'
            record['note'] = '目标已是该文本'
            self.already.append(entry)
            self.counts['already'] += 1
            return
        owners = self.registry.lookup_path(entry.script_rel.lower())
        if entry.id not in owners:
            record['action'] = 'unresolved'
            record['note'] = '目标已存在但不属于本配置登记，不覆盖'
            self.unresolved.append({'issue': 'existing-not-owned',
                                    'id': entry.id, 'path': entry.script_rel})
            self.counts['unresolved'] += 1
            return
        record['action'] = 'modify'
        record['note'] = '本 namespace 已登记且文本变化，本轮记录原文后定向更新'
        self.modified.append((entry, resolved, body, document))
        self.documents[entry.script_rel] = document
        self.counts['modified'] += 1

    # -- reporting -------------------------------------------------------
    def planned(self):
        return [e for e in self.entries if e['action'] in ('create', 'modify')]

    def involved_files(self):
        names = []
        for entry in self.planned():
            for name in entry.get('owner_files') or []:
                if name not in names:
                    names.append(name)
        return names

    def apply_gate(self):
        reasons = list(self.gate)
        for name in self.involved_files():
            record = next((f for f in self.files if f['file'] == name), None)
            if record is None or not record['present'] or record['apply_ready']:
                continue
            reasons.append('%s: status=%r，--apply 需要 ready 或 complete'
                           % (name, record['status']))
        return reasons

    def counts_view(self):
        return {
            'configured': self.counts['configured'],
            'planned': len(self.planned()),
            'created': self.counts['created'],
            'modified': self.counts['modified'],
            'registered': len(self.register),
            'already': self.counts['already'],
            'unresolved': self.counts['unresolved'],
        }

    def plan_document(self, previous, applied):
        gate = self.apply_gate()
        return {
            'tool': 'apply_epic_payloads.py', 'schema': 1,
            'generated_at': self.started,
            'noop': not self.planned(), 'apply': applied,
            'inputs': {'root': str(self.root), 'design_dir': str(self.design_dir),
                       'work': str(self.work)},
            'namespace': NAMESPACE,
            'registry': {
                'path': REGISTRY,
                'entries': self.registry.entries if self.registry else 0,
                'append': [{'id': i, 'path': p} for i, p in self.register],
                'changed': bool(self.register)},
            'apply_gate': {'allowed': not gate, 'reasons': gate,
                           'involved_files': self.involved_files()},
            'counts': self.counts_view(),
            'design': self.files,
            'appendages': self.entries,
            'unresolved': self.unresolved,
            'previous_receipt': previous,
        }

    # -- writing ---------------------------------------------------------
    def save_before(self, documents, archive):
        """Record this round's original bytes; never replace an existing entry."""
        existing = set()
        if archive.exists():
            try:
                with zipfile.ZipFile(archive) as handle:
                    existing = set(handle.namelist())
            except zipfile.BadZipFile:
                fail('%s: 不是有效 ZIP，拒绝覆盖既有原字节记录' % archive)
        added = []
        with zipfile.ZipFile(archive, 'a', zipfile.ZIP_DEFLATED) as handle:
            for document in sorted(documents, key=lambda d: d.relative):
                if document.relative in existing:
                    continue
                handle.writestr(document.relative, document.original)
                added.append(document.relative)
        return added

    def check_drift(self):
        """A new path must still be absent; an existing one must be unchanged."""
        for entry, path, body in self.created:
            if path.exists():
                return '新目标在读取后出现：%s' % entry.script_rel
        for relative, document in self.documents.items():
            if document.path.read_bytes() != document.original:
                return '源文件在读取后被改动：%s' % relative
        if self.register and self.registry.path.read_bytes() != self.registry.original:
            return '注册表在读取后被改动：%s' % REGISTRY
        return ''

    def write(self):
        drift = self.check_drift()
        if drift:
            raise SourceDrift('未写入任何文件：' + drift)
        # Every existing source this round overwrites, plus the registry.
        originals = list(self.documents.values())
        if self.register:
            originals.append(self.registry)
        if originals:
            self.save_before(originals, self.work / BEFORE_ARCHIVE)
        for entry, path, body in self.created:
            if path.exists():
                raise SourceDrift('新目标在写入前出现：%s' % entry.script_rel)
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(body)
        for entry, path, body, document in self.modified:
            if path.read_bytes() != document.original:
                raise SourceDrift('目标在写入前被改动：%s' % entry.script_rel)
            path.write_bytes(body)
        if self.register:
            if self.registry.path.read_bytes() != self.registry.original:
                raise SourceDrift('注册表在写入前被改动：%s' % REGISTRY)
            self.registry.path.write_bytes(
                self.registry.appended_bytes(self.register))
        self.written = (len(self.created) + len(self.modified)
                        + (1 if self.register else 0))
        return self.written

    def changed_paths(self):
        out = [entry.script_rel for entry, path, body in self.created]
        out.extend(entry.script_rel for entry, path, body, doc in self.modified)
        if self.register:
            out.append(REGISTRY)
        return out

    def log_lines(self):
        counts = self.counts_view()
        return [
            'planned=%d created=%d modified=%d registered=%d already=%d unresolved=%d'
            % (counts['planned'], counts['created'], counts['modified'],
               counts['registered'], counts['already'], counts['unresolved']),
            'namespace=%s configured=%d registry_entries=%d'
            % (NAMESPACE, counts['configured'],
               self.registry.entries if self.registry else 0),
        ]


def previous_receipt(work):
    """Read-only snapshot of an earlier round; never rewritten."""
    out = {}
    plan = work / PLAN_FILE
    if plan.exists():
        info = {'file': PLAN_FILE, 'bytes': plan.stat().st_size,
                'mtime': stamp(datetime.fromtimestamp(plan.stat().st_mtime))}
        try:
            data = json.loads(plan.read_text('utf8'))
            info['generated_at'] = data.get('generated_at')
            info['apply'] = data.get('apply')
            info['noop'] = data.get('noop')
            info['counts'] = data.get('counts')
        except (OSError, ValueError):
            info['unreadable'] = True
        out[PLAN_FILE] = info
    paths = work / PATHS_FILE
    if paths.exists():
        out[PATHS_FILE] = {
            'file': PATHS_FILE, 'bytes': paths.stat().st_size,
            'mtime': stamp(datetime.fromtimestamp(paths.stat().st_mtime)),
            'lines': sum(1 for line in paths.read_text('utf8').splitlines()
                         if line.strip())}
    archive = work / BEFORE_ARCHIVE
    if archive.exists():
        info = {'file': BEFORE_ARCHIVE, 'bytes': archive.stat().st_size,
                'mtime': stamp(datetime.fromtimestamp(archive.stat().st_mtime))}
        try:
            with zipfile.ZipFile(archive) as handle:
                info['sources'] = len(handle.namelist())
        except zipfile.BadZipFile:
            info['unreadable'] = True
        out[BEFORE_ARCHIVE] = info
    return out or None


def main(argv=None):
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--root', type=Path, default=HERE.parents[3],
                        help='项目根（默认本文件上溯三级）')
    parser.add_argument('--design-dir', type=Path, default=HERE,
                        help='五份主配置所在目录')
    parser.add_argument('--work', type=Path, required=True, help='本轮任务目录')
    parser.add_argument('--apply', action='store_true', help='实际写回（缺省只出计划）')
    args = parser.parse_args(argv)
    work = args.work
    work.mkdir(parents=True, exist_ok=True)
    round_ = Round(args.root, args.design_dir, work)
    round_.load()
    round_.plan()
    previous = previous_receipt(work)
    for line in round_.log_lines():
        print(line)
    gate = round_.apply_gate()
    if args.apply and gate:
        write_json(work / PLAN_FILE, round_.plan_document(previous, False))
        print('apply 被拒绝：' + '；'.join(gate))
        return 2
    applied = False
    if args.apply:
        try:
            round_.write()
        except SourceDrift as error:
            write_json(work / PLAN_FILE, round_.plan_document(previous, False))
            sys.stderr.write('错误: %s\n' % error)
            return 3
        applied = True
    changed = round_.changed_paths()
    paths_file = work / PATHS_FILE
    if applied and changed:
        paths_file.write_text(''.join(p + '\n' for p in changed), encoding='utf8')
        paths_state = 'written'
    elif changed:
        paths_state = 'pending'
    else:
        paths_state = 'kept' if paths_file.exists() else 'absent'
    write_json(work / PLAN_FILE, round_.plan_document(previous, applied))
    counts = round_.counts_view()
    print('apply=%s paths=%d file=%s' % (applied, len(changed), paths_state))
    for value in changed:
        print('  ' + value)
    if not changed:
        print('noop：本轮无实际变化，保留既有清单与收据')
    print('gate=' + ('allowed' if not gate else 'blocked'))
    if not applied and counts['planned']:
        print('提示：%d 项待写，加 --apply 且主配置 status 为 ready/complete 后才落地'
              % counts['planned'])
    return 0


if __name__ == '__main__':
    try:
        sys.exit(main())
    except DesignError as error:
        sys.stderr.write('错误: %s\n' % error)
        sys.exit(1)
