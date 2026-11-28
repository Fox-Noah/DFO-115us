"""Place the epic body passive-object resources that the design files declare.

A resource is one small text closure: an .obj/.act/.atk/.ani set cloned into the
LocalEpic tree, the passive-object ids that name it, and the relative
references that tie the pieces together. The design author writes every text
verbatim; this tool never picks a number, an id, an enum, a Chinese string or a
path, and never edits formatting.

It is a verifier first. It reads the five main design files, checks every
declared source against the live script tree and every declared reference and
registration against the live tables, then decides per resource whether it may
be written. A resource that is not approved, or whose root is not being
revised, or whose ids never come back to the root, is reported and left alone.

Usage:
  python -X utf8 apply_epic_resources.py --root .
      --design-dir Server/server/content/equipment-balance
      --work 任务区/史诗本体特色复核_20261026 [--apply]

The default run writes the three review artefacts under --work and changes no
script file. --apply additionally requires the involved main design files to be
ready or complete, the resource itself to be ready or ready_source_contract, and
at least one of its roots to be under revision; otherwise the whole batch is
refused instead of partially written.

Exit codes: 0 done, 1 configuration or source error, 2 --apply refused by the
approval gate, 3 a source changed after it was read (nothing written).
"""
from pathlib import Path
import argparse
import collections
import json
import posixpath
import re
import sys
import zipfile
from datetime import datetime

HERE = Path(__file__).resolve().parent
DESIGN_FILES = ('epic-design-shoes.json', 'epic-design-armor.json',
                'epic-design-weapons.json', 'epic-design-jewelry.json',
                'epic-design-special.json')
# A main design file must be frozen before its resources may be written.
CONFIG_STATUSES = frozenset(('ready', 'complete'))
# A resource status is the author's own approval for this closure.
RESOURCE_STATUSES = frozenset(('ready', 'ready_source_contract'))
TARGET_PREFIX = 'PassiveObject/EquipmentPassiveObject/LocalEpic'
SOURCE_PREFIX = 'PassiveObject'
TEXT_SUFFIXES = ('.obj', '.act', '.atk', '.ani')
FORBIDDEN_SUFFIXES = ('.pvf', '.dat')
REGISTRY = 'list/passiveobject.lst'
PLAN_FILE = 'epic-resource-plan.json'
PATHS_FILE = 'epic-resource-paths.txt'
SUMMARY_FILE = 'epic-resource-summary.json'
BEFORE_ARCHIVE = 'epic-resource-before.zip'
BOM = b'\xef\xbb\xbf'
ID_LINE = re.compile(r'^\t(\d+)\r?$')
PATH_LINE = re.compile(r'^\t(.*?)\r?$')
LINE_BREAK = re.compile(r'\r?\n')


class DesignError(RuntimeError):
    """A configuration or source problem that stops the whole round."""


class SourceDrift(DesignError):
    """A source changed after this round read it; nothing is written."""


def fail(message):
    raise DesignError(message)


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


def lf(value):
    return value.replace('\r\n', '\n').replace('\r', '\n')


def declared_path(raw, label):
    """Keep the author's spelling; reject anything unsafe or out of tree."""
    if not isinstance(raw, str) or not raw.strip():
        fail('%s: 路径必须是非空字符串' % label)
    value = raw.replace('\\', '/').strip()
    parts = value.split('/')
    if value.startswith('/') or ':' in value:
        fail('%s: 拒绝绝对路径或盘符（%s）' % (label, raw))
    if any(part in ('', '.', '..') for part in parts):
        fail('%s: 路径含空段、. 或 ..（%s）' % (label, raw))
    if parts[0].lower() == 'script':
        fail('%s: 请使用 script 相对路径，不要带 script 前缀（%s）' % (label, raw))
    return value


def require_suffix(value, label, under):
    if value.lower().endswith(FORBIDDEN_SUFFIXES):
        fail('%s: 拒绝 pvf/dat 归档路径（%s）' % (label, value))
    if not value.lower().endswith(TEXT_SUFFIXES):
        fail('%s: 后缀必须是 .obj/.act/.atk（%s）' % (label, value))
    if not value.lower().startswith(under.lower() + '/'):
        fail('%s: 必须在 %s/ 下（%s）' % (label, under, value))


def read_text(path, label):
    """Read a live source as UTF-8 with or without BOM, LF-normalised."""
    try:
        raw = path.read_bytes()
    except OSError as error:
        fail('%s: 无法读取（%s）' % (label, error))
    body = raw[len(BOM):] if raw.startswith(BOM) else raw
    try:
        text = body.decode('utf-8')
    except UnicodeDecodeError as error:
        fail('%s: 不是 UTF-8 源文件（%s）' % (label, error))
    return lf(text)


def positive_int(value, label):
    if not isinstance(value, int) or isinstance(value, bool) or value <= 0:
        fail('%s: 必须是正整数（%r）' % (label, value))
    return value


class Registry:
    """The live passive-object table, kept byte-exact for appending."""

    def __init__(self, script):
        self.relative = REGISTRY
        self.path = script / REGISTRY
        if not self.path.is_file():
            fail('%s: 缺少被动对象注册表' % self.path)
        self.original = self.path.read_bytes()
        self.bom = self.original.startswith(BOM)
        body = self.original[len(BOM):] if self.bom else self.original
        try:
            self.text = body.decode('utf-8')
        except UnicodeDecodeError as error:
            fail('%s: 注册表不是 UTF-8（%s）' % (self.path, error))
        self.newline = '\r\n' if '\r\n' in self.text else '\n'
        self.by_id = {}
        self.by_path = {}
        self.entries = 0
        self.parse()

    def parse(self):
        lines = LINE_BREAK.split(self.text)
        if not lines or lines[0].strip() != '#PVF_File':
            fail('%s: 首行不是 #PVF_File，格式与现役不同' % self.path)
        index = 1
        while index + 1 < len(lines):
            id_match = ID_LINE.match(lines[index])
            path_match = PATH_LINE.match(lines[index + 1])
            if not id_match or not path_match:
                break
            ident = int(id_match.group(1))
            value = path_match.group(1).strip()
            key = value.replace('\\', '/').lower()
            known = self.by_id.get(ident)
            if known is not None and known != key:
                fail('%s: 表内 id %d 已绑定两个路径（%s / %s）'
                     % (self.path, ident, known, key))
            self.by_id[ident] = key
            if key:
                self.by_path.setdefault(key, []).append(ident)
            self.entries += 1
            index += 2
        if self.entries == 0:
            fail('%s: 未解析到任何 id/path 条目，格式与现役不同' % self.path)

    def appended_bytes(self, pairs):
        """Append exactly these entries; existing bytes stay untouched."""
        body = self.text
        if not body.endswith('\n'):
            body += self.newline
        chunks = []
        for ident, value in pairs:
            chunks.append('\t' + str(ident) + self.newline)
            chunks.append('\t' + value + self.newline)
        encoded = (body + ''.join(chunks)).encode('utf8')
        return (BOM + encoded) if self.bom else encoded


class Resource:
    """One declared resource after structural validation."""

    def __init__(self, file_name, config_status, record, index):
        self.file = file_name
        self.config_status = config_status
        self.label = '%s resources[%d]' % (Path(file_name).stem, index)
        self.key = ''
        self.status = None
        self.root_ids = []
        self.root_verdicts = {}
        self.files = []
        self.registrations = []
        self.references = []
        self.state = 'pending_status'
        self.note = ''
        self.file_records = []
        self.registration_records = []
        self.direct_ids = set()
        self.reachable_ids = set()
        self.source = record

    def revise_roots(self):
        return [r for r in self.root_ids
                if self.root_verdicts.get(r) == 'revise']

    def approved(self):
        return self.status in RESOURCE_STATUSES


class Round:
    """Validate the whole batch in memory, report it, then optionally write."""

    def __init__(self, root, design_dir, work):
        self.root = Path(root)
        self.script = self.root / 'script'
        self.design_dir = Path(design_dir)
        self.work = Path(work)
        if not self.script.is_dir():
            fail('%s: 不是项目根，缺少 script 目录' % self.root)
        if not self.design_dir.is_dir():
            fail('%s: design-dir 不是目录' % self.design_dir)
        self.started = datetime.now().replace(microsecond=0).isoformat()
        self.configs = []
        self.roots = {}
        self.resources = []
        self.registry = None
        self.created = []
        self.register = []
        self.register_kept = []
        self.ownership = {}
        self.gate = []
        self.planned_ids = {}
        self.planned_paths = {}
        self.written = 0

    # -- configuration ----------------------------------------------------
    def load(self):
        for name in DESIGN_FILES:
            path = self.design_dir / name
            if not path.exists():
                fail('%s: 主配置缺失，无法确认其已并入的子稿资源' % name)
            data = read_json(path)
            status = data.get('status')
            entry = {'file': name, 'status': status,
                     'apply_ready': status in CONFIG_STATUSES,
                     'roots': 0, 'resources': 0}
            self.configs.append(entry)
            rows = data.get('roots') or []
            if not isinstance(rows, list):
                fail('%s: roots 必须是列表' % name)
            for row in rows:
                if not isinstance(row, dict):
                    fail('%s: roots 项必须是对象' % name)
                ident = positive_int(row.get('root_id'), '%s roots 项 root_id' % name)
                if ident in self.roots:
                    fail('%s: root_id %d 重复出现' % (name, ident))
                self.roots[ident] = {'file': name, 'verdict': row.get('verdict'),
                                     'row': row}
            entry['roots'] = len(rows)
            records = data.get('resources')
            if records is None:
                continue
            if not isinstance(records, list):
                fail('%s: 顶层 resources 必须是列表' % name)
            entry['resources'] = len(records)
            for index, record in enumerate(records):
                self.resources.append(Resource(name, status, record, index))

    def validate(self):
        for resource in self.resources:
            self.validate_identity(resource)
            self.validate_files(resource)
            self.validate_registrations(resource)
            self.validate_references(resource)
        self.check_batch_conflicts()

    def validate_identity(self, resource):
        record = resource.source
        if not isinstance(record, dict):
            fail('%s: 必须是对象' % resource.label)
        for key in ('key', 'status', 'root_ids', 'files', 'registrations'):
            if key not in record:
                fail('%s: 缺少 %s' % (resource.label, key))
        if not isinstance(record['key'], str) or not record['key'].strip():
            fail('%s: key 必须是非空字符串' % resource.label)
        resource.key = record['key']
        resource.status = record['status']
        owners = record['root_ids']
        if not isinstance(owners, list) or not owners:
            fail('%s: root_ids 必须是非空列表' % resource.label)
        for owner in owners:
            ident = positive_int(owner, '%s root_ids 项' % resource.label)
            if ident in resource.root_ids:
                fail('%s: root_ids 内 %d 重复' % (resource.label, ident))
            known = self.roots.get(ident)
            if known is None:
                fail('%s: root %d 不在任何主配置 roots 中' % (resource.label, ident))
            if known['file'] != resource.file:
                fail('%s: root %d 属于 %s，资源必须与其根同文件'
                     % (resource.label, ident, known['file']))
            resource.root_ids.append(ident)
            resource.root_verdicts[ident] = known['verdict']

    def validate_files(self, resource):
        records = resource.source['files']
        if not isinstance(records, list) or not records:
            fail('%s: files 必须是非空列表' % resource.label)
        for index, item in enumerate(records):
            label = '%s files[%d]' % (resource.label, index)
            if not isinstance(item, dict):
                fail('%s: 必须是对象' % label)
            for key in ('op', 'source_path', 'source_before', 'target_path', 'text'):
                if key not in item:
                    fail('%s: 缺少 %s' % (label, key))
            if item['op'] != 'clone_text':
                fail('%s: 未知 op %r（只支持 clone_text）' % (label, item['op']))
            source_rel = declared_path(item['source_path'], label + ' source_path')
            require_suffix(source_rel, label + ' source_path', SOURCE_PREFIX)
            target_rel = declared_path(item['target_path'], label + ' target_path')
            require_suffix(target_rel, label + ' target_path', TARGET_PREFIX)
            text = item['text']
            if not isinstance(text, str) or not text.strip():
                fail('%s: text 必须是完整文本' % label)
            before = item['source_before']
            if not isinstance(before, str) or not before.strip():
                fail('%s: source_before 必须是完整原文' % label)
            source_path = self.script / source_rel
            if not source_path.is_file():
                fail('%s: 源文件不存在（%s）' % (label, source_rel))
            if read_text(source_path, source_rel) != lf(before):
                fail('%s: source_before 与现役 %s 不一致（LF 归一化后必须完全相等）'
                     % (label, source_rel))
            resource.files.append({'source_path': source_rel,
                                   'target_path': target_rel, 'text': text,
                                   'chars': len(text)})

    def validate_registrations(self, resource):
        records = resource.source['registrations']
        if not isinstance(records, list) or not records:
            fail('%s: registrations 必须是非空列表' % resource.label)
        targets = {item['target_path'].lower() for item in resource.files}
        seen = {}
        for index, item in enumerate(records):
            label = '%s registrations[%d]' % (resource.label, index)
            if not isinstance(item, dict):
                fail('%s: 必须是对象' % label)
            for key in ('list_path', 'id', 'path'):
                if key not in item:
                    fail('%s: 缺少 %s' % (label, key))
            list_path = item['list_path']
            if not isinstance(list_path, str) or \
                    list_path.replace('\\', '/').lower() != REGISTRY.lower():
                fail('%s: 只处理 %s（%r）' % (label, REGISTRY, list_path))
            ident = positive_int(item['id'], label + ' id')
            rel = declared_path(item['path'], label + ' path')
            require_suffix(rel, label + ' path', TARGET_PREFIX)
            if rel.lower() not in targets:
                fail('%s: 注册路径 %s 不是本资源的 files 目标' % (label, rel))
            if ident in seen and seen[ident] != rel.lower():
                fail('%s: id %d 在本资源内绑定两个路径' % (label, ident))
            seen[ident] = rel.lower()
            resource.registrations.append({'id': ident, 'path': rel})

    def validate_references(self, resource):
        records = resource.source.get('relative_references') or []
        if not isinstance(records, list):
            fail('%s: relative_references 必须是列表' % resource.label)
        targets = {item['target_path'].lower() for item in resource.files}
        for index, item in enumerate(records):
            label = '%s relative_references[%d]' % (resource.label, index)
            if not isinstance(item, dict):
                fail('%s: 必须是对象' % label)
            for key in ('from', 'field', 'text', 'resolved'):
                if key not in item:
                    fail('%s: 缺少 %s' % (label, key))
            from_rel = declared_path(item['from'], label + ' from')
            require_suffix(from_rel, label + ' from', TARGET_PREFIX)
            if from_rel.lower() not in targets:
                fail('%s: from %s 不是本资源的 files 目标' % (label, from_rel))
            text = item['text']
            if not isinstance(text, str) or not text.strip():
                fail('%s: text 必须是非空引用文本' % label)
            value = text.replace('\\', '/').strip()
            if value.startswith('/') or ':' in value:
                fail('%s: 引用拒绝绝对路径或盘符（%s）' % (label, text))
            # ANI IMAGE PATH addresses the existing client image namespace,
            # not a path relative to the script/ANI directory. This branch
            # accepts only an unchanged image reference from this clone's
            # guarded live source; authoring a new image needs resource work.
            if (from_rel.lower().endswith('.ani') and
                    str(item['field']).strip().strip('[]').casefold() == 'image path'):
                image_path = declared_path(value, label + ' image path')
                if not image_path.lower().endswith('.img'):
                    fail('%s: ANI image path 必须指向 .img' % label)
                owner_file = next(f for f in resource.files
                                  if f['target_path'].lower() == from_rel.lower())
                pattern = r'(?ms)^\[IMAGE PATH\]\s*\n(.*?)^\[/IMAGE PATH\]'
                def image_paths(body):
                    return {line.strip().strip('`').replace('\\', '/').casefold()
                            for block in re.findall(pattern, lf(body))
                            for line in block.splitlines() if line.strip()}
                source_text = read_text(self.script / owner_file['source_path'],
                                        owner_file['source_path'])
                if (image_path.casefold() not in image_paths(source_text) or
                        image_path.casefold() not in image_paths(owner_file['text'])):
                    fail('%s: 只接受原 ANI 与候选均明确引用的现役图片' % label)
                declared = declared_path(item['resolved'], label + ' resolved')
                if declared.casefold() != image_path.casefold():
                    fail('%s: ANI image path 与声明的客户端图片身份不一致' % label)
                resource.references.append({'from': from_rel, 'field': item['field'],
                                            'text': text, 'resolved': image_path,
                                            'kind': 'unchanged-client-image',
                                            'source_path': owner_file['source_path'],
                                            'exists': None})
                continue
            base = posixpath.dirname(from_rel)
            resolved = posixpath.normpath(posixpath.join(base, value))
            if resolved.startswith('..') or resolved.startswith('/'):
                fail('%s: 引用规范化后越界（%s）' % (label, resolved))
            if not resolved.lower().startswith(SOURCE_PREFIX.lower() + '/'):
                fail('%s: 引用规范化后不在 %s/ 下（%s）'
                     % (label, SOURCE_PREFIX, resolved))
            declared = item['resolved']
            declared = declared.replace('\\', '/').strip() \
                if isinstance(declared, str) else ''
            if declared.lower() != resolved.lower():
                fail('%s: 声明的 resolved %r 与实际解析 %r 不一致'
                     % (label, item['resolved'], resolved))
            exists = (self.script / resolved).is_file()
            if not exists and resolved.lower() not in targets:
                fail('%s: 引用目标既不存在也不是本批新文件（%s）' % (label, resolved))
            resource.references.append({'from': from_rel, 'field': item['field'],
                                        'text': text, 'resolved': resolved,
                                        'exists': exists})

    def check_batch_conflicts(self):
        """One batch may not claim a target twice, nor bind one id twice."""
        targets = {}
        ids = {}
        for resource in self.resources:
            for item in resource.files:
                key = item['target_path'].lower()
                if key in targets:
                    fail('%s 与 %s 声明了同一目标：%s'
                         % (resource.label, targets[key], item['target_path']))
                targets[key] = resource.label
            for registration in resource.registrations:
                ident = registration['id']
                if ident in ids and ids[ident][1] != resource.label:
                    fail('注册 id %d 同时被 %s 与 %s 使用'
                         % (ident, ids[ident][1], resource.label))
                ids[ident] = (registration['path'].lower(), resource.label)

    # -- deciding ---------------------------------------------------------
    def classify(self):
        for resource in self.resources:
            if not resource.revise_roots():
                resource.state = 'inactive'
                resource.note = '没有 verdict=revise 的 root，未激活'
                continue
            if not resource.approved():
                resource.state = 'pending_status'
                resource.note = ('status=%r，只有 ready / ready_source_contract '
                                 '才能写入' % resource.status)
                continue
            direct = self.direct_reference_ids(resource)
            if not direct:
                resource.state = 'unresolved_reference'
                resource.note = 'revise 根的 changes 未引用任何本资源注册 id'
                continue
            missing = self.unreachable_ids(resource, direct)
            if missing:
                resource.state = 'unresolved_reference'
                resource.note = ('注册 id %s 无法从根直接引用的 id 到达'
                                 % ', '.join(map(str, missing)))
                continue
            resource.state = 'candidate'
            resource.note = ''
            self.plan_resource(resource)

    def root_change_text(self, root_id):
        row = self.roots[root_id]['row']
        parts = []
        for change in row.get('changes') or []:
            if not isinstance(change, dict):
                continue
            for key in ('after', 'text'):
                value = change.get(key)
                if isinstance(value, str):
                    parts.append(value)
        return '\n'.join(parts)

    @staticmethod
    def mentions(text, ident):
        return re.search(r'(?<![0-9])' + str(ident) + r'(?![0-9])', text) is not None

    def direct_reference_ids(self, resource):
        direct = set()
        for root_id in resource.revise_roots():
            body = self.root_change_text(root_id)
            for registration in resource.registrations:
                if self.mentions(body, registration['id']):
                    direct.add(registration['id'])
        return direct

    def unreachable_ids(self, resource, direct):
        """Ids the root can never reach, so the resource would be dead weight."""
        registered = {item['id']: item['path'].lower()
                      for item in resource.registrations}
        texts = {item['target_path'].lower(): lf(item['text'])
                 for item in resource.files}
        edges = {}
        for ref in resource.references:
            edges.setdefault(ref['from'].lower(), []).append(ref['resolved'].lower())
        reachable = set(direct)
        seen = set()
        stack = [registered[i] for i in direct]
        while stack:
            current = stack.pop()
            if current in seen:
                continue
            seen.add(current)
            for ident, path in registered.items():
                if path == current:
                    reachable.add(ident)
            for ident in registered:
                body = texts.get(current)
                if body and self.mentions(body, ident):
                    reachable.add(ident)
            stack.extend(edges.get(current, []))
        resource.direct_ids = set(direct)
        resource.reachable_ids = reachable
        return sorted(set(registered) - reachable)

    def plan_resource(self, resource):
        for item in resource.files:
            self.plan_file(resource, item)
        for registration in resource.registrations:
            self.plan_registration(resource, registration)

    def plan_file(self, resource, item):
        rel = item['target_path']
        path = self.script / rel
        record = {'resource': resource.key, 'path': rel,
                  'source_path': item['source_path'], 'text_chars': item['chars'],
                  'action': None, 'note': ''}
        resource.file_records.append(record)
        if not path.exists():
            record['action'] = 'create'
            self.created.append((resource, item, path))
            return
        if read_text(path, rel) == lf(item['text']):
            if self.ownership.get(rel.lower()) == resource.key:
                record['action'] = 'idempotent'
                record['note'] = '此前由本工具登记归属且文本相同'
            else:
                record['action'] = 'present_same_text'
                record['note'] = '目标已存在且文本相同，但无本工具归属记录；不写入'
            return
        record['action'] = 'refused_existing_differs'
        record['note'] = '目标已存在且文本不同；本工具不改写既有文件，交主控处理'

    def plan_registration(self, resource, registration):
        ident = registration['id']
        rel = registration['path']
        key = rel.lower()
        record = {'resource': resource.key, 'id': ident, 'path': rel,
                  'action': None, 'note': ''}
        resource.registration_records.append(record)
        bound = self.registry.by_id.get(ident)
        if bound is not None:
            if bound != key:
                fail('%s: id %d 已绑定 %s，与声明的 %s 不同'
                     % (resource.label, ident, bound, rel))
            record['action'] = 'idempotent'
            record['note'] = '表中已存在同 id 同绑定'
            self.register_kept.append({'id': ident, 'path': rel})
            return
        if ident in self.planned_ids:
            fail('%s: id %d 在本批内已被其他资源申请' % (resource.label, ident))
        if key in self.planned_paths:
            fail('%s: 路径 %s 在本批内被多个新 id 绑定' % (resource.label, rel))
        holders = self.registry.by_path.get(key) or []
        if holders:
            record['note'] = ('该路径已由现役 id %s 绑定，按规则不重判历史共用'
                              % ','.join(map(str, holders)))
        record['action'] = 'append'
        self.planned_ids[ident] = key
        self.planned_paths[key] = ident
        self.register.append((ident, rel))

    # -- gate -------------------------------------------------------------
    def involved_configs(self):
        names = []
        for resource in self.resources:
            if resource.state == 'candidate':
                if resource.file not in names:
                    names.append(resource.file)
        return names

    def check_gate(self):
        reasons = []
        for name in self.involved_configs():
            config = next(c for c in self.configs if c['file'] == name)
            if not config['apply_ready']:
                reasons.append('%s: status=%r，--apply 需要 ready 或 complete'
                               % (name, config['status']))
        for resource in self.resources:
            if resource.state == 'unresolved_reference':
                reasons.append('%s: %s' % (resource.key, resource.note))
                continue
            if resource.approved():
                continue
            # A root under revision whose payload is still pending would ship a
            # reference to an id this batch refuses to create.
            for root_id in resource.revise_roots():
                body = self.root_change_text(root_id)
                if any(self.mentions(body, item['id'])
                       for item in resource.registrations):
                    reasons.append(
                        '%s: revise 根 %d 引用仍为 %r 的资源 %s，整批拒绝'
                        % (resource.file, root_id, resource.status, resource.key))
                    break
        self.gate = reasons
        return reasons

    # -- output -----------------------------------------------------------
    def counts(self):
        files = collections.Counter()
        registrations = collections.Counter()
        states = collections.Counter()
        for resource in self.resources:
            states[resource.state] += 1
            for record in resource.file_records:
                files[record['action']] += 1
            for record in resource.registration_records:
                registrations[record['action']] += 1
        return {'resources': len(self.resources),
                'candidate': states['candidate'],
                'pending_status': states['pending_status'],
                'inactive': states['inactive'],
                'unresolved_reference': states['unresolved_reference'],
                'files': dict(sorted(files.items())),
                'registrations': dict(sorted(registrations.items())),
                'registration_append': len(self.register),
                'paths': len(self.changed_paths())}

    def changed_paths(self):
        out = [item['target_path'] for resource, item, path in self.created]
        if self.register:
            out.append(REGISTRY)
        return out

    def resource_view(self, resource):
        return {
            'key': resource.key, 'file': resource.file,
            'config_status': resource.config_status,
            'status': resource.status, 'state': resource.state,
            'note': resource.note,
            'root_ids': resource.root_ids,
            'root_verdicts': {str(k): v for k, v in resource.root_verdicts.items()},
            'direct_reference_ids': sorted(resource.direct_ids),
            'reachable_ids': sorted(resource.reachable_ids),
            'files': resource.file_records,
            'registrations': resource.registration_records,
            'references': resource.references,
        }

    def plan_document(self, previous, applied):
        return {
            'tool': 'apply_epic_resources.py', 'schema': 1,
            'generated_at': self.started, 'apply': applied,
            'noop': not self.changed_paths(),
            'inputs': {'root': str(self.root), 'design_dir': str(self.design_dir),
                       'work': str(self.work)},
            'gate': {'allowed': not self.gate, 'reasons': self.gate,
                     'involved_configs': self.involved_configs()},
            'counts': self.counts(),
            'configs': self.configs,
            'resources': [self.resource_view(r) for r in self.resources],
            'previous_receipt': previous,
        }

    def summary_document(self, previous, applied, paths_state):
        return {
            'tool': 'apply_epic_resources.py', 'schema': 1,
            'generated_at': self.started, 'apply': applied,
            'noop': not self.changed_paths(),
            'inputs': {'root': str(self.root), 'design_dir': str(self.design_dir),
                       'work': str(self.work)},
            'gate': {'allowed': not self.gate, 'reasons': self.gate,
                     'involved_configs': self.involved_configs()},
            'counts': self.counts(),
            'registry': {'path': REGISTRY,
                         'entries': self.registry.entries if self.registry else 0,
                         'append': [{'id': i, 'path': p} for i, p in self.register],
                         'kept': self.register_kept},
            'written': {'paths': self.changed_paths() if applied else [],
                        'count': self.written},
            'paths_file': paths_state,
            'previous_receipt': previous,
        }

    # -- writing ----------------------------------------------------------
    def save_before(self, archive):
        """Only real existing originals; a new file needs no empty backup."""
        existing = set()
        if archive.exists():
            try:
                with zipfile.ZipFile(archive) as handle:
                    existing = set(handle.namelist())
            except zipfile.BadZipFile:
                fail('%s: 不是有效 ZIP，拒绝覆盖既有原字节' % archive)
        if REGISTRY in existing:
            return []
        with zipfile.ZipFile(archive, 'a', zipfile.ZIP_DEFLATED) as handle:
            handle.writestr(REGISTRY, self.registry.original)
        return [REGISTRY]

    def check_drift(self):
        for resource, item, path in self.created:
            if path.exists():
                return '新目标在读取后出现：%s' % item['target_path']
        if self.register and self.registry.path.read_bytes() != self.registry.original:
            return '注册表在读取后被改动：%s' % REGISTRY
        return ''

    def write(self):
        drift = self.check_drift()
        if drift:
            raise SourceDrift('未写入任何文件：' + drift)
        if self.register:
            self.save_before(self.work / BEFORE_ARCHIVE)
        for resource, item, path in self.created:
            if path.exists():
                raise SourceDrift('新目标在写入前出现：%s' % item['target_path'])
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(item['text'].encode('utf8'))
        if self.register:
            if self.registry.path.read_bytes() != self.registry.original:
                raise SourceDrift('注册表在写入前被改动：%s' % REGISTRY)
            self.registry.path.write_bytes(
                self.registry.appended_bytes(self.register))
        self.written = len(self.created) + (1 if self.register else 0)
        return self.written

    def log_lines(self):
        counts = self.counts()
        return [
            'resources=%d candidate=%d pending_status=%d inactive=%d '
            'unresolved_reference=%d'
            % (counts['resources'], counts['candidate'], counts['pending_status'],
               counts['inactive'], counts['unresolved_reference']),
            'files=%s registrations=%s new_ids=%d paths=%d'
            % (json.dumps(counts['files'], ensure_ascii=False),
               json.dumps(counts['registrations'], ensure_ascii=False),
               counts['registration_append'], counts['paths']),
        ]


def previous_receipt(work):
    """Read-only snapshot of the earlier round plus the ownership it recorded."""
    plan = work / PLAN_FILE
    if not plan.exists():
        return None, {}
    receipt = {'file': PLAN_FILE, 'bytes': plan.stat().st_size}
    try:
        data = json.loads(plan.read_text('utf8'))
    except (OSError, ValueError):
        receipt['unreadable'] = True
        return {PLAN_FILE: receipt}, {}
    receipt['generated_at'] = data.get('generated_at')
    receipt['apply'] = data.get('apply')
    receipt['counts'] = data.get('counts')
    ownership = {}
    if data.get('apply'):
        for resource in data.get('resources') or []:
            for record in resource.get('files') or []:
                if record.get('action') == 'create':
                    ownership[record['path'].lower()] = resource.get('key')
    out = {PLAN_FILE: receipt}
    for name in (PATHS_FILE, SUMMARY_FILE, BEFORE_ARCHIVE):
        path = work / name
        if path.exists():
            out[name] = {'file': name, 'bytes': path.stat().st_size}
    return out, ownership


def main(argv=None):
    parser = argparse.ArgumentParser(
        description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--root', type=Path, required=True, help='项目根')
    parser.add_argument('--design-dir', type=Path, required=True,
                        help='五份主配置所在目录')
    parser.add_argument('--work', type=Path, required=True, help='本轮任务目录')
    parser.add_argument('--apply', action='store_true',
                        help='实际落源（缺省只生成可审阅计划）')
    args = parser.parse_args(argv)
    work = args.work
    work.mkdir(parents=True, exist_ok=True)
    previous, ownership = previous_receipt(work)
    round_ = Round(args.root, args.design_dir, work)
    round_.ownership = ownership
    round_.load()
    round_.validate()
    round_.registry = Registry(round_.script)
    round_.classify()
    round_.check_gate()
    for line in round_.log_lines():
        print(line)
    if args.apply and round_.gate:
        write_json(work / PLAN_FILE, round_.plan_document(previous, False))
        write_json(work / SUMMARY_FILE,
                   round_.summary_document(previous, False, 'refused'))
        print('apply 被拒绝：' + '；'.join(round_.gate))
        return 2
    applied = False
    if args.apply:
        try:
            round_.write()
        except SourceDrift as error:
            write_json(work / PLAN_FILE, round_.plan_document(previous, False))
            write_json(work / SUMMARY_FILE,
                       round_.summary_document(previous, False, 'drift'))
            sys.stderr.write('错误: %s\n' % error)
            return 3
        applied = True
    paths = round_.changed_paths()
    paths_file = work / PATHS_FILE
    if paths:
        paths_file.write_text(''.join(p + '\n' for p in paths), encoding='utf8')
        paths_state = 'written' if applied else 'planned'
    else:
        paths_state = 'kept' if paths_file.exists() else 'absent'
    write_json(work / PLAN_FILE, round_.plan_document(previous, applied))
    write_json(work / SUMMARY_FILE,
               round_.summary_document(previous, applied, paths_state))
    print('apply=%s paths=%d file=%s' % (applied, len(paths), paths_state))
    for path in paths:
        print('  ' + path)
    if not paths:
        print('noop：本轮无实际变化，保留既有清单与收据')
    print('gate=' + ('allowed' if not round_.gate else 'blocked'))
    return 0


if __name__ == '__main__':
    try:
        sys.exit(main())
    except DesignError as error:
        sys.stderr.write('错误: %s\n' % error)
        sys.exit(1)
