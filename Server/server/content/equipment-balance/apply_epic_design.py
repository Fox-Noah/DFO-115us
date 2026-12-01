"""Apply reviewed epic ability-root design configurations to the current script text.

Design files come from the classification/adjudication step. This tool does not
decide balance, does not invent tokens, IDs, units or formatting, and never
guesses: it verifies a configuration against the current catalog and the
authoritative script/ tree, builds the entire round in memory, keeps the exact
original bytes, and only then writes back while preserving each file's BOM and
newline habit.

Usage:
  python -X utf8 apply_epic_design.py --root .
      --catalog <任务目录>/catalog.json --design-dir <配置目录>
      --work <本轮任务目录> [--apply]

The default run is a proposal: it writes only work/epic-plan.json,
work/epic-paths.txt and work/epic-summary.json. --apply additionally requires
every present design file to declare status "ready" or "complete"; a draft
still yields a readable proposal. --apply also appends the exact original bytes
of this round's targets to work/epic-before.zip without replacing any recorded
entry.

Only revise roots are applied. keep and dependency roots are reported and never
written, so an unreviewed root cannot pass as approved.

Exit codes: 0 done, 1 configuration/source error, 2 --apply refused by the
status gate, 3 a target source changed after it was read (nothing written).
"""
from pathlib import Path
from datetime import datetime
import argparse
import collections
import json
import re
import sys
import zipfile

from epic_scope import ScopeGate
import speed_design

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / 'custom-options'))
from presentation import format_equipment_script
DESIGN_FILES = (
    ('shoes', 'epic-design-shoes.json'),
    ('armor', 'epic-design-armor.json'),
    ('weapons', 'epic-design-weapons.json'),
    ('jewelry', 'epic-design-jewelry.json'),
    ('special', 'epic-design-special.json'),
)
# Real catalog kinds each fixed design file owns; any other kind is a
# cross-category root and stops the round instead of being silently taken.
CATEGORY_KINDS = {
    'shoes': frozenset(('shoes',)),
    'armor': frozenset(('coat', 'pants', 'shoulder', 'waist')),
    'weapons': frozenset(('weapon',)),
    'jewelry': frozenset(('amulet', 'wrist', 'ring')),
    'special': frozenset(('support', 'magic stone', 'earring')),
}
VERDICTS = ('keep', 'revise', 'dependency')
APPLY_STATUSES = frozenset(('ready', 'complete'))
# A whole player-facing description block; the only replacement kind that may be
# mirrored onto an alias that already carries the same original block.
DESCRIPTION_TAGS = ('basic explain', 'detail explain', 'explain')
# A whole block: the tag line plus exactly one complete quoted cell, nothing else.
DESCRIPTION_BLOCK = re.compile(r'^\[(' + '|'.join(DESCRIPTION_TAGS) +
                               r')\][ \t]*\n[ \t]*\x60[^\x60]*\x60[ \t]*\n?$')
# Per-op required fields. Annotation keys are carried for the reader only and
# never change a decision; any other key is a likely typo and stops the round.
REQUIRED_KEYS = {
    'replace': ('before', 'after'),
    'append_block': ('text',),
}
ANNOTATION_KEYS = frozenset(('op', 'target_path', 'note'))
ARCHIVE_SUFFIXES = frozenset(('.pvf', '.dat'))
EQU_SUFFIX = '.equ'
DEPENDENCY_SUFFIXES = frozenset(('.apd', '.obj', '.act', '.atk'))
BOM = b'\xef\xbb\xbf'
BEFORE_ARCHIVE = 'epic-before.zip'
# \x60 is the backtick PVF text-cell quote, spelled out so this file stays ASCII.
SET_RECORD = re.compile(r'(?m)^\[equipment part set\][ \t]*\n[ \t]*(\d+)\n'
                        r'[ \t]*([^\n]+)\n[ \t]*\x60([^\x60]*)\x60')


class DesignError(RuntimeError):
    """A configuration or source problem that stops the whole round."""


class SourceDrift(DesignError):
    """A target source changed after this round read it; nothing is written."""


def fail(message):
    raise DesignError(message)


def stamp(moment=None):
    return (moment or datetime.now()).replace(microsecond=0).isoformat()


def file_stamp(path):
    return stamp(datetime.fromtimestamp(path.stat().st_mtime))


def lf(value):
    return value.replace('\r\n', '\n').replace('\r', '\n')


def encode_script_strings(value):
    """Keep quoted cells on one physical line for the script compiler."""
    return re.sub(r'`(?:\\.|[^`\\])*`',
                  lambda m: m[0].replace('\r\n', r'\n').replace('\r', r'\r')
                                   .replace('\n', r'\n').replace('\t', r'\t'),
                  value, flags=re.S)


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


def suffix_of(relative):
    return Path(relative).suffix.lower()


def needle_pattern(needle):
    """Match an LF-normalized needle against raw text of either newline habit."""
    return re.compile('\r?\n'.join(re.escape(part) for part in needle.split('\n')))


def found_spans(text, needle):
    return [match.span() for match in needle_pattern(needle).finditer(text)]


def count_of(text, needle):
    return sum(1 for _ in needle_pattern(needle).finditer(text))


def first_newline(text):
    match = re.search(r'\r?\n', text)
    return match.group(0) if match else '\n'


def ending_newline(text):
    if text.endswith('\r\n'):
        return '\r\n'
    if text.endswith('\n'):
        return '\n'
    return first_newline(text)


def newline_for(matched, text):
    match = re.search(r'\r?\n', matched)
    return match.group(0) if match else first_newline(text)


def description_tag(needle):
    """Return the description tag only for a whole single block replacement."""
    match = DESCRIPTION_BLOCK.match(needle)
    return match.group(1) if match else None


def script_relative(rel, label):
    """Reject absolute, escaping and archive paths before touching the disk."""
    if not isinstance(rel, str):
        fail('%s: 路径必须是字符串，实际 %r' % (label, rel))
    value = rel.replace('\\', '/').strip()
    if not value:
        fail('%s: 空路径' % label)
    parts = value.split('/')
    if value.startswith('/') or ':' in value or any(p in ('', '.', '..') for p in parts):
        fail('%s: 路径越界或不合法（%s）' % (label, rel))
    if suffix_of(value) in ARCHIVE_SUFFIXES:
        fail('%s: 不允许 pvf/dat 归档路径（%s）' % (label, rel))
    return value


def source_path(script, rel, label):
    value = script_relative(rel, label)
    path = script / value
    try:
        resolved = path.resolve()
        base = script.resolve()
    except OSError as error:
        fail('%s: 无法解析路径 %s（%s）' % (label, rel, error))
    if base not in resolved.parents:
        fail('%s: 路径越界，不在 root/script 之下（%s）' % (label, rel))
    if not resolved.is_file():
        fail('%s: 源文件不存在（%s）' % (label, rel))
    return resolved


def check_suffix(catalog, rel, is_set, label):
    suffix = suffix_of(rel)
    if suffix == EQU_SUFFIX:
        return
    if is_set and suffix in catalog.set_suffixes:
        return
    if suffix in DEPENDENCY_SUFFIXES and rel.lower().startswith(('passiveobject/', 'appendage/equipment/')):
        return
    fail('%s: 只允许装备、登记套装或明确审定的装备效果依赖（%s）' % (label, rel))


def validate_change(change, label):
    if not isinstance(change, dict):
        fail('%s: changes 项必须是对象' % label)
    op = change.get('op')
    if op not in REQUIRED_KEYS:
        fail('%s: 未知 op %r（只支持 replace/append_block）' % (label, op))
    allowed = ANNOTATION_KEYS | frozenset(REQUIRED_KEYS[op])
    unknown = sorted(set(change) - allowed)
    if unknown:
        fail('%s: %s 含未知字段 %s' % (label, op, ','.join(unknown)))
    for key in REQUIRED_KEYS[op]:
        value = change.get(key)
        if not isinstance(value, str) or (not value and key != 'after'):
            fail('%s: %s 缺少字符串 %s' % (label, op, key))
    if op == 'replace':
        if not lf(change['before']).strip():
            fail('%s: replace 的 before 只有空白' % label)
    else:
        if not lf(change['text']).strip():
            fail('%s: append_block 的 text 只有空白' % label)
    target = change.get('target_path')
    if target is not None and (not isinstance(target, str) or not target.strip()):
        fail('%s: target_path 必须是非空字符串' % label)
    return op


class Document:
    """One script file: exact original bytes plus the round's working text.

    The working text keeps the file's own newlines so every byte outside an
    edit stays identical, including the mixed-newline sources. All matching is
    LF-normalized instead, which is the same comparison an LF buffer would give
    without rewriting untouched lines.
    """

    def __init__(self, rel, path):
        self.rel = rel
        self.path = path
        try:
            data = path.read_bytes()
        except OSError as error:
            fail('%s: 无法读取源文件（%s）' % (rel, error))
        self.original = data
        self.bom = data.startswith(BOM)
        body = data[len(BOM):] if self.bom else data
        try:
            self.text = body.decode('utf-8')
        except UnicodeDecodeError as error:
            fail('%s: 不是 UTF-8 源文件（%s）' % (rel, error))
        self.pending = self.text
        self.edits = 0
        self.speed_settled = False

    @property
    def changed(self):
        return self.pending != self.text

    @property
    def crlf(self):
        return '\r\n' in self.text

    @property
    def mixed(self):
        return self.crlf and re.search(r'(?<!\r)\n', self.text) is not None

    def settle_speed(self):
        """Apply the explicit whole-item design after domain generation."""
        if self.speed_settled:
            return
        self.speed_settled = True
        self.pending = speed_design.settle(self.rel, self.pending)

    def result_bytes(self):
        self.settle_speed()
        body = format_equipment_script(self.pending).encode('utf8')
        return BOM + body if self.bom else body


class Catalog:
    """Current catalog plus the real set registry used to admit set targets."""

    def __init__(self, script, data):
        self.script = script
        entries = data.get('entries')
        if not isinstance(entries, list):
            fail('catalog: 缺少 entries 列表')
        self.entries = {}
        for entry in entries:
            if not isinstance(entry, dict):
                fail('catalog: entries 项必须是对象')
            ident = entry.get('id')
            if not isinstance(ident, int) or isinstance(ident, bool):
                fail('catalog: entry 缺少整数 id（%r）' % (ident,))
            self.entries[ident] = entry
        self.set_paths, self.set_suffixes = self.read_sets()

    def read_sets(self):
        path = self.script / 'etc/equipmentpartset.etc'
        if not path.exists():
            fail('%s: 缺少装备套装登记表，无法核实 set_info 目标' % path)
        text = lf(path.read_text('utf-8-sig'))
        rows = {}
        suffixes = set()
        for match in SET_RECORD.finditer(text):
            name = match.group(2).strip()
            rows[int(match.group(1))] = 'equipment/' + name
            suffixes.add(Path(name).suffix.lower())
        return rows, suffixes

    def entry(self, ident):
        return self.entries.get(ident)


def apply_replace(document, before, after, label):
    after = encode_script_strings(after)
    text = document.pending
    spans = found_spans(text, before)
    if not spans:
        present = count_of(text, after) if after else 0
        if present == 1:
            return 'already-applied'
        if present > 1:
            fail('%s: %s 上 before 不存在而 after 出现 %d 处，无法判定是否已应用'
                 % (label, document.rel, present))
        fail('%s: %s 上 replace 的 before 在现役源中不存在' % (label, document.rel))
    if len(spans) > 1:
        fail('%s: %s 上 replace 的 before 出现 %d 处，必须唯一'
             % (label, document.rel, len(spans)))
    start, end = spans[0]
    newline = newline_for(text[start:end], text)
    document.pending = text[:start] + after.replace('\n', newline) + text[end:]
    document.edits += 1
    return 'apply'


def append_body(text, label):
    """Keep the designed block text exact; never add blank lines or comments."""
    value = encode_script_strings(lf(text))
    if not value.strip():
        fail('%s: append_block 的 text 为空' % label)
    return value


def apply_append(document, body, label):
    text = document.pending
    present = count_of(text, body)
    if present == 1:
        return 'already-applied'
    if present > 1:
        fail('%s: %s 上 append_block 文本已存在 %d 处，不能自动判幂等'
             % (label, document.rel, present))
    newline = ending_newline(text)
    # Exactly one connecting newline; none when the source already ends a line.
    separator = '' if text.endswith('\n') else newline
    document.pending = text + separator + body.replace('\n', newline)
    document.edits += 1
    return 'apply'


class Round:
    """Verify the configuration, plan every edit in memory, report, then write."""

    def __init__(self, root, catalog_path, design_dir, work):
        self.root = Path(root)
        self.script = self.root / 'script'
        self.work = Path(work)
        self.design_dir = Path(design_dir)
        self.catalog_path = Path(catalog_path)
        if not self.script.is_dir():
            fail('%s: 不是项目根，缺少 script 目录' % self.root)
        if not self.catalog_path.exists():
            fail('%s: catalog 不存在（先运行 epic_catalog.py）' % self.catalog_path)
        self.catalog = Catalog(self.script, read_json(self.catalog_path))
        self.documents = {}
        self.files = []
        self.roots = []
        self.planned = []
        self.paths = {}
        self.alias_notes = []
        self.unresolved = []
        self.gate = []
        self.scope = ScopeGate(self.work / 'original-levels.json')
        self.seen_roots = {}
        self.replace_guard = {}
        self.dedup = {}
        self.decisions = collections.Counter()
        self.status = collections.Counter()
        self.ops = collections.Counter()
        self.alias_status = collections.Counter()
        self.applied_by_origin = collections.Counter()
        self.started = stamp()
        self.written = 0

    # -- loading and verification ----------------------------------------
    def load(self):
        for order, (category, name) in enumerate(DESIGN_FILES):
            path = self.design_dir / name
            record = {'file': name, 'category': category, 'order': order,
                      'path': str(path), 'present': path.exists(), 'status': None,
                      'apply_ready': False, 'roots': 0, 'keep': 0, 'revise': 0,
                      'dependency': 0, 'missing': 0, 'changes': 0}
            self.files.append(record)
            if not path.exists():
                self.gate.append('%s: 设计文件缺失，不静默应用' % name)
                continue
            data = read_json(path)
            if data.get('schema') != 1:
                fail('%s: schema 必须为 1，实际 %r' % (name, data.get('schema')))
            declared = data.get('category')
            if declared is not None and declared != category:
                fail('%s: category 声明为 %r，与固定分类 %r 不符'
                     % (name, declared, category))
            status = data.get('status')
            record['status'] = status
            record['apply_ready'] = status in APPLY_STATUSES
            if not record['apply_ready']:
                self.gate.append('%s: status=%r，--apply 需要 ready 或 complete'
                                 % (name, status))
            rows = data.get('roots')
            if not isinstance(rows, list):
                fail('%s: 缺少 roots 列表' % name)
            record['roots'] = len(rows)
            for index, row in enumerate(rows):
                self.load_root(name, category, record, index, row)
        if self.scope.violations:
            self.gate.append('scope: %d violation(s); see scope.violations' %
                             len(self.scope.violations))

    def load_root(self, file_name, category, record, index, row):
        label = '%s roots[%d]' % (file_name, index)
        if not isinstance(row, dict):
            fail('%s: 根必须是对象' % label)
        for key in ('root_id', 'root_path', 'name'):
            if key not in row:
                fail('%s: 缺少 %s' % (label, key))
        ident = row['root_id']
        if not isinstance(ident, int) or isinstance(ident, bool):
            fail('%s: root_id 必须是整数，实际 %r' % (label, ident))
        rel = script_relative(row['root_path'], label + ' root_path')
        if ident in self.seen_roots:
            fail('%s: root_id %d 重复（已出现在 %s）'
                 % (label, ident, self.seen_roots[ident]))
        self.seen_roots[ident] = file_name
        entry = self.catalog.entry(ident)
        if entry is None:
            fail('%s: root_id %d 不在 catalog 中（目录中不存在该根）' % (label, ident))
        if entry.get('path') != rel:
            fail('%s: root_id %d 的 root_path %r 与 catalog 实际根 %r 不符'
                 % (label, ident, rel, entry.get('path')))
        kind = entry.get('kind')
        if kind not in CATEGORY_KINDS[category]:
            fail('%s: root_id %d 的 kind=%r 不属于 %s 分类（%s）'
                 % (label, ident, kind, category,
                    '/'.join(sorted(CATEGORY_KINDS[category]))))
        verdict = row.get('verdict')
        if verdict not in VERDICTS:
            self.decisions['missing'] += 1
            record['missing'] += 1
            self.unresolved.append({'issue': 'missing-decision', 'file': file_name,
                                    'root_id': ident, 'path': rel,
                                    'verdict': verdict})
            verdict = 'missing'
            self.gate.append('%s: root %d 缺少有效 verdict（%r）'
                             % (file_name, ident, row.get('verdict')))
        else:
            self.decisions[verdict] += 1
            record[verdict] += 1
        changes = row.get('changes')
        if changes is None:
            changes = []
        if not isinstance(changes, list):
            fail('%s: changes 必须是列表' % label)
        if changes and verdict in ('keep', 'dependency'):
            # Reported, never applied: only revise roots may change a source.
            self.unresolved.append({
                'issue': ('changes-on-keep' if verdict == 'keep'
                          else 'changes-on-dependency'),
                'file': file_name, 'root_id': ident, 'path': rel,
                'verdict': verdict, 'changes': len(changes)})
        evidence = row.get('evidence')
        if not isinstance(evidence, list) or not evidence:
            fail('%s: 根 %d 缺少 evidence' % (label, ident))
        if not str(row.get('reason') or '').strip():
            fail('%s: 根 %d 缺少 reason' % (label, ident))
        if verdict == 'revise':
            record['changes'] += len(changes)
        change_record = {'file': file_name, 'category': category, 'root_id': ident,
                         'path': rel, 'name': str(row.get('name') or ''),
                         'verdict': verdict, 'change_count': len(changes)}
        extra_targets = {}
        for target in row.get('extra_targets', []):
            if not isinstance(target, dict):
                fail('%s: extra_targets 必须逐项登记 path/via/reason' % label)
            target_path = script_relative(target.get('path'), label + ' extra_target')
            via = target.get('via')
            if (not isinstance(via, list) or len(via) < 2 or
                    script_relative(via[0], label + ' via root').lower() != rel.lower() or
                    script_relative(via[-1], label + ' via target').lower() != target_path.lower() or
                    not str(target.get('reason') or '').strip()):
                fail('%s: extra_target 缺少从本体到目标的明确引用链及理由' % label)
            if (suffix_of(target_path) not in DEPENDENCY_SUFFIXES or
                    not target_path.lower().startswith(('passiveobject/', 'appendage/equipment/'))):
                fail('%s: extra_target 不是装备效果依赖路径 %s' % (label, target_path))
            for step in via:
                source_path(self.script, step, label + ' dependency via')
            extra_targets[target_path.lower()] = dict(target, path=target_path)
        change_record['extra_targets'] = extra_targets
        self.scope.check_root(row)
        self.roots.append(change_record)
        plans = []
        for change_index, change in enumerate(changes):
            op = validate_change(change, '%s change[%d]' % (label, change_index))
            if verdict != 'revise':
                continue
            plan = self.plan_change(change_record, change_index, op, change)
            if plan:
                plans.append(plan)
        if verdict == 'revise':
            self.record_aliases(change_record, plans)

    # -- planning --------------------------------------------------------
    def resolve_target(self, record, change, label):
        relative = change.get('target_path')
        if relative is None:
            return record['path'], False
        rel = script_relative(relative, label + ' target_path')
        if rel.lower() == record['path'].lower():
            return record['path'], False
        if rel.lower() in record.get('extra_targets', {}):
            return record['extra_targets'][rel.lower()]['path'], False
        entry = self.catalog.entry(record['root_id'])
        info = entry.get('set_info') if entry else None
        if not isinstance(info, dict) or not info.get('path'):
            fail('%s: 根 %d 没有关联 set_info，不能使用显式 target_path'
                 % (label, record['root_id']))
        if info['path'].lower() != rel.lower():
            fail('%s: target_path %r 不是该根关联 set_info 的 %r（%s）'
                 % (label, rel, info['path'], record['root_id']))
        if self.catalog.set_paths.get(info.get('id')) != rel:
            fail('%s: target_path %r 未在装备套装登记表登记' % (label, rel))
        if suffix_of(rel) not in self.catalog.set_suffixes:
            fail('%s: set 目标后缀 %r 不是登记后缀' % (label, suffix_of(rel)))
        return rel, True

    def plan_change(self, record, index, op, change):
        label = '%s root %d change[%d]' % (record['file'], record['root_id'], index)
        rel, is_set = self.resolve_target(record, change, label)
        if op == 'replace':
            before = lf(change['before'])
            after = lf(change['after'])
            tag = description_tag(before)
            self.add_edit(record, rel, is_set, op, before, after, label)
            return {'tag': tag, 'before': before, 'after': after} if tag else None
        body = append_body(change['text'], label)
        self.add_edit(record, rel, is_set, op, None, body, label)
        return None

    def add_edit(self, record, rel, is_set, op, before, after, label,
                 origin='design'):
        check_suffix(self.catalog, rel, is_set, label)
        if op == 'replace':
            # The same before must never be rewritten to two different texts.
            if self.replace_guard.setdefault((rel, before), after) != after:
                fail('%s: %s 上同一 before 的 replace 目标文本不一致（冲突）'
                     % (label, rel))
            key = (rel, op, before, after)
        else:
            key = (rel, op, after)
        if key in self.dedup:
            # One shared change for the same target counts once.
            self.status['dedup'] += 1
            self.ops[op] += 1
            self.credit(record, rel, is_set, op, origin)
            return 'dedup'
        self.dedup[key] = record['root_id']
        if op == 'replace' and before == after:
            return self.remember(record, rel, is_set, op, 'noop',
                                 before, after, origin)
        document = self.document(rel, label)
        status = (apply_replace(document, before, after, label) if op == 'replace'
                  else apply_append(document, after, label))
        self.ops[op] += 1
        if status == 'apply':
            self.applied_by_origin[origin] += 1
        return self.remember(record, rel, is_set, op, status, before, after, origin)

    def remember(self, record, rel, is_set, op, status, before, after, origin):
        self.status[status] += 1
        self.planned.append({
            'path': rel, 'is_set_target': is_set, 'op': op, 'status': status,
            'file': record['file'], 'root_id': record['root_id'], 'origin': origin,
            'anchor': (before or '')[:80].replace('\n', '\\n'),
            'after': (after or '')[:80].replace('\n', '\\n'),
            'anchor_chars': len(before or ''), 'after_chars': len(after or '')})
        summary = self.credit(record, rel, is_set, op, origin)
        if status == 'apply':
            summary['changes'] += 1
        return status

    def credit(self, record, rel, is_set, op, origin):
        """Register this root against a target path once per operation."""
        summary = self.paths.get(rel)
        if summary is None:
            summary = {'is_set': is_set, 'roots': [], 'changes': 0,
                       'ops': collections.Counter(), 'sources': set()}
            self.paths[rel] = summary
        if record['root_id'] not in summary['roots']:
            summary['roots'].append(record['root_id'])
        summary['ops'][op] += 1
        summary['sources'].add(origin)
        return summary

    def document(self, rel, label):
        document = self.documents.get(rel)
        if document is None:
            document = Document(rel, source_path(self.script, rel, label))
            self.documents[rel] = document
        return document

    # -- aliases ---------------------------------------------------------
    def record_aliases(self, record, plans):
        """Root effects inherit through the real import; never copy a whole kit.

        Only a whole basic/detail/explain block replacement may be mirrored onto
        an alias that already carries that exact original block once. Aliases
        without the block stay untouched and are reported for the main control.
        """
        entry = self.catalog.entry(record['root_id'])
        aliases = entry.get('aliases') if entry else None
        if not isinstance(aliases, list) or len(aliases) < 2:
            return
        descriptions = [plan for plan in plans if plan]
        for alias in aliases:
            path = alias.get('path') if isinstance(alias, dict) else None
            if not isinstance(path, str) or path == record['path']:
                continue
            relation = 'inherited-native-import'
            if descriptions:
                relation = self.alias_relation(path, record, descriptions)
            self.alias_status[relation] += 1
            self.alias_notes.append({'root_id': record['root_id'],
                                     'root_path': record['path'],
                                     'alias_id': alias.get('id'),
                                     'alias_path': path,
                                     'relation': relation})

    def alias_relation(self, path, record, plans):
        """Mirror a whole description block only onto an exact single copy."""
        document = self.document(path, 'alias %s' % path)
        present = 0
        for plan in plans:
            spans = found_spans(document.pending, plan['before'])
            if len(spans) > 1:
                return 'ambiguous-not-touched'
            if spans:
                present += 1
        if not present:
            head = re.search(r'(?m)^\[' + re.escape(plans[0]['tag']) + r'\][ \t\r]*$',
                             document.pending)
            return 'independent-description' if head else 'inherited-no-block'
        if present != len(plans):
            return 'partial-block-not-touched'
        label = 'root %d alias %s' % (record['root_id'], path)
        statuses = [self.add_edit(record, path, False, 'replace', plan['before'],
                                  plan['after'], label, origin='alias-description')
                    for plan in plans]
        if all(status in ('already-applied', 'noop') for status in statuses):
            return 'already-synced'
        return 'synced'

    # -- reporting -------------------------------------------------------
    def changed_paths(self):
        return [rel for rel, summary in self.paths.items() if summary['changes']]

    def plan_rows(self):
        rows = []
        for rel, summary in self.paths.items():
            document = self.documents.get(rel)
            rows.append({
                'path': rel,
                'is_set_target': summary['is_set'],
                'design_roots': summary['roots'],
                'change_count': summary['changes'],
                'ops': dict(summary['ops']),
                'sources': sorted(summary['sources']),
                'bom': document.bom if document else None,
                'newline': 'crlf' if document and document.crlf else 'lf',
                'mixed_newlines': bool(document and document.mixed),
                'chars_before': len(document.text) if document else None,
                'chars_after': len(document.pending) if document else None,
                'edits': [item for item in self.planned
                          if item['path'] == rel and item['status'] == 'apply'],
                'alias_notes': [note for note in self.alias_notes
                                if note['root_id'] in summary['roots']],
            })
        return rows

    def catalog_coverage(self):
        kinds = collections.Counter()
        for ident, entry in self.catalog.entries.items():
            if ident not in self.seen_roots:
                kinds[str(entry.get('kind'))] += 1
        covered = sum(1 for ident in self.catalog.entries if ident in self.seen_roots)
        return {'entries': len(self.catalog.entries),
                'design_roots': len(self.seen_roots),
                'matched': covered,
                'unregistered': len(self.catalog.entries) - covered,
                'unregistered_by_kind': dict(sorted(kinds.items()))}

    def inputs(self):
        return {'root': str(self.root), 'catalog': str(self.catalog_path),
                'design_dir': str(self.design_dir), 'work': str(self.work)}

    def plan_document(self, previous, applied):
        changed = self.changed_paths()
        document = {
            'tool': 'apply_epic_design.py', 'schema': 1,
            'generated_at': self.started, 'noop': not changed, 'apply': applied,
            'inputs': self.inputs(),
            'apply_gate': {'allowed': not self.gate, 'reasons': list(self.gate)},
            'scope': self.scope.report(),
            'decisions': dict(self.decisions),
            'design': self.files,
            'paths': self.plan_rows(),
            'alias': self.alias_notes,
            'unresolved': self.unresolved,
        }
        document['previous_receipt'] = previous
        return document

    def summary_document(self, previous, applied, paths_state):
        changed = self.changed_paths()
        return {
            'tool': 'apply_epic_design.py', 'schema': 1,
            'generated_at': self.started, 'noop': not changed, 'apply': applied,
            'inputs': self.inputs(),
            'design': self.files,
            'decisions': {'keep': self.decisions['keep'],
                          'revise': self.decisions['revise'],
                          'dependency': self.decisions['dependency'],
                          'missing': self.decisions['missing']},
            'apply_gate': {'allowed': not self.gate, 'reasons': list(self.gate)},
            'scope': self.scope.report(),
            'catalog_coverage': self.catalog_coverage(),
            'changes': {'by_op': dict(self.ops),
                        'proposed': self.status['apply'],
                        'proposed_by_origin': dict(self.applied_by_origin),
                        'written': self.written if applied else 0,
                        'already_applied': self.status['already-applied'],
                        'noop': self.status['noop'],
                        'dedup': self.status['dedup'],
                        'alias_synced': self.alias_status['synced']},
            'paths': {'planned': len(changed),
                      'written': self.written if applied else 0,
                      'paths_file': paths_state},
            'pending': {
                'dependency_roots': self.decisions['dependency'],
                'keep_roots': self.decisions['keep'],
                'revise_roots': self.decisions['revise'],
                'roots_without_change_plan': sum(
                    1 for record in self.roots
                    if record['verdict'] == 'revise' and not record['change_count']),
                'not_applied_roots': sum(1 for record in self.roots
                                         if record['verdict'] != 'revise')},
            'unresolved': {
                'missing_decisions': self.decisions['missing'],
                'changes_on_non_revise': sum(
                    1 for item in self.unresolved
                    if item['issue'] in ('changes-on-keep',
                                         'changes-on-dependency')),
                'items': self.unresolved},
            'alias_relations': dict(self.alias_status),
            'previous_receipt': previous,
        }

    # -- writing ---------------------------------------------------------
    def save_before(self, documents, archive):
        """Append this round's exact original bytes; never replace a record."""
        existing = set()
        if archive.exists():
            try:
                with zipfile.ZipFile(archive) as handle:
                    existing = set(handle.namelist())
            except zipfile.BadZipFile:
                fail('%s: 不是有效 ZIP，拒绝覆盖既有原字节记录' % archive)
        added = []
        with zipfile.ZipFile(archive, 'a', zipfile.ZIP_DEFLATED) as handle:
            for document in sorted(documents, key=lambda item: item.rel):
                if document.rel in existing:
                    continue
                handle.writestr(document.rel, document.original)
                added.append(document.rel)
        return added

    def write(self):
        """Re-check every target byte-exactly, snapshot, then write back."""
        pending = [d for d in self.documents.values() if d.changed]
        for document in pending:
            if document.path.read_bytes() != document.original:
                raise SourceDrift('源文件在读取后被改动，未写入任何文件以保护其他任务：%s'
                                  % document.rel)
        if pending:
            self.save_before(pending, self.work / BEFORE_ARCHIVE)
        for document in pending:
            if document.path.read_bytes() != document.original:
                raise SourceDrift('源文件在写入前被改动，已停止：%s' % document.rel)
            document.path.write_bytes(document.result_bytes())
        self.written = sum(1 for document in pending if document.edits)
        return self.written

    def log_lines(self):
        return [
            'decisions keep=%d revise=%d dependency=%d missing=%d'
            % (self.decisions['keep'], self.decisions['revise'],
               self.decisions['dependency'], self.decisions['missing']),
            'changes replace=%d append_block=%d proposed=%d already=%d noop=%d '
            'dedup=%d alias_synced=%d'
            % (self.ops['replace'], self.ops['append_block'], self.status['apply'],
               self.status['already-applied'], self.status['noop'],
               self.status['dedup'], self.alias_status['synced']),
            'alias relations=%s'
            % json.dumps(dict(self.alias_status), ensure_ascii=False),
        ]


def previous_receipt(work):
    """Read-only snapshot of an earlier round's receipt; never rewritten."""
    out = {}
    for name in ('epic-summary.json', 'epic-paths.txt'):
        path = work / name
        if not path.exists():
            continue
        info = {'file': name, 'bytes': path.stat().st_size, 'mtime': file_stamp(path)}
        if name.endswith('.txt'):
            info['lines'] = sum(1 for line in path.read_text('utf8').splitlines()
                                if line.strip())
        else:
            try:
                data = json.loads(path.read_text('utf8'))
                info['generated_at'] = data.get('generated_at')
                info['apply'] = data.get('apply')
                info['noop'] = data.get('noop')
                info['decisions'] = data.get('decisions')
                info['changes'] = data.get('changes')
                info['paths'] = data.get('paths')
            except (OSError, ValueError):
                info['unreadable'] = True
        out[name] = info
    archive = work / BEFORE_ARCHIVE
    if archive.exists():
        info = {'file': BEFORE_ARCHIVE, 'bytes': archive.stat().st_size,
                'mtime': file_stamp(archive)}
        try:
            with zipfile.ZipFile(archive) as handle:
                info['targets'] = len(handle.namelist())
        except zipfile.BadZipFile:
            info['unreadable'] = True
        out[BEFORE_ARCHIVE] = info
    return out or None


def main(argv=None):
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--root', type=Path, default=HERE.parents[3],
                        help='项目根（默认本文件上溯三级）')
    parser.add_argument('--catalog', type=Path,
                        help='epic_catalog.py 输出（默认 <work>/catalog.json）')
    parser.add_argument('--design-dir', type=Path, default=HERE,
                        help='五份 epic-design-*.json 所在目录')
    parser.add_argument('--work', type=Path, required=True, help='本轮任务目录')
    parser.add_argument('--apply', action='store_true', help='实际写回（缺省只生成提案）')
    args = parser.parse_args(argv)
    work = args.work
    work.mkdir(parents=True, exist_ok=True)
    catalog_path = args.catalog or (work / 'catalog.json')
    round_ = Round(args.root, catalog_path, args.design_dir, work)
    round_.load()
    previous = previous_receipt(work)
    changed = round_.changed_paths()
    paths_file = work / 'epic-paths.txt'
    for line in round_.log_lines():
        print(line)
    if args.apply and round_.gate:
        write_json(work / 'epic-plan.json', round_.plan_document(previous, False))
        write_json(work / 'epic-summary.json',
                   round_.summary_document(previous, False, 'refused'))
        print('apply 被拒绝：' + '；'.join(round_.gate))
        return 2
    applied = False
    if args.apply and changed:
        try:
            round_.write()
        except SourceDrift as error:
            write_json(work / 'epic-plan.json', round_.plan_document(previous, False))
            write_json(work / 'epic-summary.json',
                       round_.summary_document(previous, False, 'drift'))
            sys.stderr.write('错误: %s\n' % error)
            return 3
        applied = True
    if changed:
        paths_state = 'written'
        paths_file.write_text(''.join(r + '\n' for r in changed), encoding='utf8')
    else:
        paths_state = 'kept' if paths_file.exists() else 'absent'
    write_json(work / 'epic-plan.json', round_.plan_document(previous, applied))
    write_json(work / 'epic-summary.json',
               round_.summary_document(previous, applied, paths_state))
    print('paths planned=%d written=%d file=%s'
          % (len(changed), round_.written, paths_state))
    for rel in changed[:20]:
        print('  ' + rel)
    if len(changed) > 20:
        print('  ... 共 %d 条见 epic-paths.txt' % len(changed))
    if not changed:
        print('noop：本轮无实际变化，保留既有清单与收据')
    print('apply=%s gate=%s'
          % (applied, 'allowed' if not round_.gate else 'blocked'))
    return 0


if __name__ == '__main__':
    try:
        sys.exit(main())
    except DesignError as error:
        sys.stderr.write('错误: %s\n' % error)
        sys.exit(3 if isinstance(error, SourceDrift) else 1)
