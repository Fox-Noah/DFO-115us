"""Original-level scope gate for reviewed epic changes; no script writes.
Numeric mode compares actual operation text, not ready/status declarations.
Consumer repair declarations are recorded for independent review, not semantic proof.
"""
import json
import re
from pathlib import Path

DISPLAY_TAGS = ("basic explain", "detail explain", "explain",
                "parameter basic explain", "parameter detail explain",
                "buff basic explain", "buff detail explain", "buff detail str")
DISPLAY = re.compile(r"(?m)^[ \t]*\[(?:" + "|".join(map(re.escape, DISPLAY_TAGS)) +
                     r")\][ \t]*\n[ \t]*`[^`]*`[ \t]*(?:\n|$)")
NUMBER = re.compile(r"[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?\Z")
# A quoted cell is indivisible: embedded digits in names/paths cannot disappear.
CELL = re.compile(r"`[^`]*`|\[[^\]\n]*\]|[^\s`]+")


def remodel_display_cells(text):
    """Mask only quoted display cells in the witnessed remodel grammars.

    Keep stage indices, variable-data structure and all tags in the shape.
    Tags inside a quoted cell are ordinary text, never parsed as controls.
    Any unexpected unquoted token leaves the entire block unmasked.
    """
    cells = list(CELL.finditer(text))
    replacements = []
    for start, cell in enumerate(cells):
        tag = cell.group(0)
        if tag not in ("[remodel option text]", "[remodel variable option text]",
                       "[remodel buff option text]"):
            continue
        closing = "[/" + tag[1:]
        end = next((n for n in range(start + 1, len(cells))
                    if cells[n].group(0) == closing), None)
        if end is None:
            continue
        body = cells[start + 1:end]
        allowed = {"[variable data]", "[/variable data]", "[plus text]", "[text]"}
        if not all(c.group(0).startswith("`") or NUMBER.fullmatch(c.group(0)) or
                   (tag == "[remodel variable option text]" and c.group(0) in allowed)
                   for c in body):
            continue
        for c in body:
            if c.group(0).startswith("`"):
                replacements.append((c.start(), c.end()))
    for start, end in reversed(replacements):
        text = text[:start] + "`<DISPLAY>`" + text[end:]
    return text


def numeric_shape(text):
    text = text.replace("\r\n", "\n").replace("\r", "\n")
    text = DISPLAY.sub("", text)
    text = remodel_display_cells(text)
    # PVF text exports also spell enum cells as an entire unquoted physical
    # line (for example "equipment physical defense"). Preserve that whole
    # literal value instead of splitting its words, so adding quotes alone
    # cannot masquerade as a topology change. A line containing any numeric
    # cell remains a cell sequence; digits embedded in a name/path remain
    # part of its literal value. Never process a line within a quoted string.
    lines = []
    quoted = False
    for line in text.splitlines(keepends=True):
        body = line.strip()
        if (not quoted and body and "`" not in body and
                "[" not in body and "]" not in body and
                not any(NUMBER.fullmatch(cell) for cell in body.split())):
            ending = "\n" if line.endswith("\n") else ""
            lines.append("`" + body + "`" + ending)
        else:
            lines.append(line)
        if line.count("`") % 2:
            quoted = not quoted
    text = "".join(lines)
    tokens = []
    for match in CELL.finditer(text):
        cell = match.group(0)
        if cell.startswith("`") and cell.endswith("`"):
            cell = cell[1:-1]
        # Bare enum and the same quoted enum share one shape. Nothing inside a
        # nonnumeric cell is scrubbed; Item/foo1.img differs from Item/foo2.img.
        tokens.append("<NUM>" if NUMBER.fullmatch(cell) else cell)
    return tuple(tokens)


class ScopeGate:
    def __init__(self, path, coherence_path=None, migration_path=None):
        self.path = path
        self.coherence_path = Path(coherence_path) if coherence_path else Path(__file__).with_name('set-coherence-20261102.json')
        self.migration_path = Path(migration_path) if migration_path else Path(__file__).with_name('attack-power-migration-20261102.json')
        self._migration_registry = None
        self.levels = {}
        self.violations = []
        self.reviews = []
        try:
            data = json.loads(path.read_text("utf-8-sig"))
            entries = data["entries"]
            if not isinstance(entries, list):
                raise ValueError("entries must be a list")
            for row in entries:
                ident = row["id"]
                if not isinstance(ident, int) or isinstance(ident, bool) or ident in self.levels:
                    raise ValueError("invalid or duplicate root id")
                level, band = row.get("original_level"), row.get("band")
                expected = ("unknown" if level is None else
                            "lt80" if isinstance(level, int) and not isinstance(level, bool) and level < 80 else
                            "ge80" if isinstance(level, int) and not isinstance(level, bool) else None)
                if expected is None or band != expected:
                    raise ValueError("inconsistent original level/band for %s" % ident)
                self.levels[ident] = dict(original_level=level, band=band)
        except (OSError, ValueError, KeyError, TypeError, AttributeError) as error:
            self.levels = {}
            self.add(None, "original-level-table-unavailable", str(error))

    def add(self, ident, issue, detail, index=None):
        item = dict(root_id=ident, issue=issue, detail=detail)
        if index is not None:
            item["change_index"] = index
        self.violations.append(item)

    def check_attack_power_migration(self, row):
        """The explicit full-equipment request registers actual operation shapes.

        This grants only the witnessed migration, including original >=80 roots;
        it does not relabel them as weak originals or consumer-preserving edits.
        The manifest owns new/unowned dependencies; MAIN still owns its roots.
        """
        ident = row['root_id']
        try:
            if self._migration_registry is None:
                self._migration_registry = json.loads(self.migration_path.read_text('utf-8-sig'))
            data = self._migration_registry
            if data.get('request_id') != 'equipment-attack-power-migration-20261102':
                raise ValueError('request_id mismatch')
            matches = [entry for entry in data['root_operations'] if entry['root_id'] == ident]
            if len(matches) != 1 or matches[0]['root_path'] != row['root_path']:
                raise ValueError('root registration missing or ambiguous')
            registered = matches[0]['operations']
            changes = row.get('changes') or []
            if len(registered) != len(changes):
                raise ValueError('operation count differs from the explicit migration')
            for index, (change, scope) in enumerate(zip(changes, registered)):
                target = change.get('target_path', row['root_path'])
                if (change.get('op') != 'replace' or target != scope['target_path'] or
                        not isinstance(change.get('before'), str) or not change['before'] or
                        not isinstance(change.get('after'), str)):
                    raise ValueError('operation %d differs from registered target/replace' % index)
                before, after = tuple(scope['before_shape']), tuple(scope['after_shape'])
                if (not before or not after or numeric_shape(change['before']) not in (before, after)
                        or numeric_shape(change['after']) != after):
                    raise ValueError('operation %d has unrelated non-display structure' % index)
        except (OSError, ValueError, KeyError, TypeError) as error:
            self.add(ident, 'attack-power-migration-registration-invalid', str(error))

    def check_root(self, row):
        if row.get("verdict") != "revise":
            return
        ident = row["root_id"]
        level = self.levels.get(ident)
        review = row.get("scope_review")
        self.reviews.append(dict(root_id=ident, original_level_evidence=level,
                                 scope_review=review))
        if level is None:
            self.add(ident, "original-level-root-missing", "No trusted table entry for this root")
        if not isinstance(review, dict):
            self.add(ident, "scope-review-missing", "revise requires scope_review")
            return
        mode = review.get("mode")
        if mode not in ("numeric", "refurbishment", "consumer-repair", "user-requested", "set-coherence"):
            self.add(ident, "scope-mode-invalid", "mode must be numeric/refurbishment/consumer-repair/user-requested/set-coherence")
            return
        if not isinstance(review.get("basis"), str) or not review["basis"].strip():
            self.add(ident, "scope-basis-missing", "scope_review.basis must be a nonempty description")
        if mode == "set-coherence":
            # This user's current correction addresses bad *refurbished-set*
            # relationships, without declaring the original item weak. Keep
            # this approval limited to the five witnessed original-75 roots
            # and their registered before/after structures.
            request = 'set-internal-coherence-20261102'
            allowed_roots = {100080137, 100130131, 100180123, 100230123, 100280109}
            if ident not in allowed_roots or review.get('request_id') != request:
                self.add(ident, 'set-coherence-request-not-recognized', 'Only the five explicit 2026-11-02 inverse-dragon roots are registered')
                return
            if not level or level['band'] != 'lt80':
                self.add(ident, 'set-coherence-level-forbidden', 'The explicit roots must retain independently evidenced original level below 80')
            try:
                registry = json.loads(self.coherence_path.read_text('utf-8-sig'))
                if registry.get('request_id') != request:
                    raise ValueError('request_id mismatch')
                matches = [x for x in registry['root_structure_scopes'] if x['root_id'] == ident]
                if len(matches) != 1 or matches[0]['root_path'] != row['root_path']:
                    raise ValueError('root registration missing or ambiguous')
                scope = matches[0]
                original = tuple(scope['before_shape'])
                revised = tuple(scope['after_shape'])
                if not original or not revised:
                    raise ValueError('empty registered shape')
            except (OSError, ValueError, KeyError, TypeError) as error:
                self.add(ident, 'set-coherence-registry-invalid', str(error))
                return
            changes = row.get('changes') or []
            if len(changes) != 1:
                self.add(ident, 'set-coherence-operation-count', 'Exactly one complete registered entry replacement is required')
            for index, change in enumerate(changes):
                if (not isinstance(change, dict) or change.get('op') != 'replace'
                        or not isinstance(change.get('before'), str)
                        or not isinstance(change.get('after'), str)):
                    self.add(ident, 'set-coherence-operation-invalid', 'Actual complete before/after replacement required', index)
                    continue
                if (numeric_shape(change['before']) not in (original, revised)
                        or numeric_shape(change['after']) != revised):
                    self.add(ident, 'set-coherence-unrelated-structure', 'Actual non-display structure differs from the explicitly registered set correction', index)
        elif mode == "refurbishment":
            if not level or level["band"] != "lt80":
                self.add(ident, "refurbishment-level-forbidden", "Only independently evidenced original level below 80 permits refurbishment")
            if review.get("original_performance_poor") is not True:
                self.add(ident, "poor-original-performance-missing", "Refurbishment also requires original_performance_poor=true and its basis")
        elif mode == "consumer-repair":
            evidence = review.get("original_feature_evidence")
            if not isinstance(evidence, list) or not evidence or not all(
                    (isinstance(e, str) and e.strip()) or (isinstance(e, dict) and e) for e in evidence):
                self.add(ident, "original-feature-evidence-missing", "consumer-repair requires nonempty original_feature_evidence")
            if review.get("preserves_original_mechanism") is not True:
                self.add(ident, "original-mechanism-preservation-missing", "consumer-repair requires preserves_original_mechanism=true")
        elif mode == "user-requested":
            if review.get('request_id') == 'equipment-rework-20261113':
                try:
                    registry = json.loads(Path(__file__).with_name('rework-20261113.json').read_text('utf-8-sig'))
                    entry = next(e for e in registry['root_operations'] if e['root_id'] == ident)
                    if entry['root_path'] != row['root_path']:
                        raise ValueError('root path differs from the approved registration')
                    changes = row.get('changes') or []
                    if len(entry['operations']) != len(changes):
                        raise ValueError('registered operation count differs')
                    for change, registered in zip(changes, entry['operations']):
                        if (change['op'] != registered['op'] or
                                change.get('target_path', row['root_path']) != registered['target_path'] or
                                numeric_shape(change.get('before', '')) != tuple(registered['before_shape']) or
                                numeric_shape(change.get('after', change.get('text', ''))) != tuple(registered['after_shape'])):
                            raise ValueError('operation differs from the approved item/shared-field scope')
                except (OSError, ValueError, KeyError, TypeError, StopIteration) as error:
                    self.add(ident, 'equipment-rework-registration-invalid', str(error))
                return
            if review.get('request_id') == 'death-shadow-field-20261112':
                allowed = {100160681, 100160813, 100160828}
                expected_path = ('equipment/character/common/shoulder/leather/%s.equ' % ident)
                if ident not in allowed or row.get('root_path') != expected_path:
                    self.add(ident, 'death-shadow-target-unrecognized', 'Only the three requested shoulder roots are registered')
                    return
                removed = 0
                for index, change in enumerate(row.get('changes') or []):
                    before, after = change.get('before'), change.get('after')
                    if change.get('op') != 'replace' or not isinstance(before, str) or not isinstance(after, str):
                        self.add(ident, 'death-shadow-operation-invalid', 'Explicit replacements required', index)
                        continue
                    if numeric_shape(before) == numeric_shape(after):
                        continue
                    if (not after and '[event use skill]' in before and
                            re.search(r'\[appendage\]\s*7634\b', before) and
                            before.strip().startswith('[if]') and before.strip().endswith('[/then]')):
                        removed += 1
                    else:
                        self.add(ident, 'death-shadow-unrelated-structure', 'Only the two skill-use field creation branches may be removed', index)
                if removed != 2:
                    self.add(ident, 'death-shadow-skill-branches', 'The two original skill-use creation branches must be removed')
                return
            if review.get('request_id') == 'equipment-attack-power-migration-20261102':
                self.check_attack_power_migration(row)
                return
            # Explicit user decisions for this item: one trigger, 15% and 1 s.
            def lava_block(probability, object_id, cooldown=5000):
                return ("[if]\n[attack success]\n\t1\n[cooltime]\n\t%d\n[/if]\n"
                        "[then]\n[target]\n\t`random enemy`\n\t300\n[probability]\n\t%d\n"
                        "[passive object]\n\t%d\n\t0\n\t0\n\t0\n\t0\n\t0\n\t` `\n"
                        "[/passive object]\n[/then]" % (cooldown, probability, object_id))
            old_block = lava_block(3, 9000150)
            expected_before = old_block + "\n" + old_block
            expected_after = lava_block(15, 109990104, 1000)
            if ident != 100270009 or review.get("request_id") != "lava-boot-single-trigger-20261030":
                self.add(ident, "user-request-not-recognized", "No explicit user decision for this root")
            matches = 0
            for index, change in enumerate(row.get("changes") or []):
                if not isinstance(change, dict):
                    continue
                if change.get("op") == "replace":
                    before, after = change.get("before"), change.get("after")
                    if not isinstance(before, str) or not before.strip() or not isinstance(after, str):
                        self.add(ident, "user-before-after-invalid", "Actual nonempty before and string after required", index)
                    elif before == expected_before and after == expected_after:
                        matches += 1
                    elif numeric_shape(before) != numeric_shape(after):
                        self.add(ident, "user-unrelated-topology-changed", "Change is outside the explicit single-trigger decision", index)
                elif change.get("op") == "append_block":
                    text = change.get("text")
                    if not isinstance(text, str) or not text.strip() or numeric_shape(text):
                        self.add(ident, "user-functional-append", "Functional append is outside the explicit decision", index)
            if matches != 1:
                self.add(ident, "user-single-trigger-missing", "Expected exactly one explicit lava-boot trigger change")
        else:
            for index, change in enumerate(row.get("changes") or []):
                if not isinstance(change, dict):
                    continue  # The existing configuration validator reports this.
                if change.get("op") == "replace":
                    before, after = change.get("before"), change.get("after")
                    if not isinstance(before, str) or not before.strip() or not isinstance(after, str):
                        self.add(ident, "numeric-before-after-invalid", "Actual nonempty before and string after required", index)
                    elif numeric_shape(before) != numeric_shape(after):
                        self.add(ident, "numeric-topology-changed", "Non-display tag/condition/property/path/text topology differs", index)
                elif change.get("op") == "append_block":
                    text = change.get("text")
                    if not isinstance(text, str) or not text.strip() or numeric_shape(text):
                        self.add(ident, "numeric-functional-append", "numeric append_block may contain only complete display explanation blocks", index)

    def report(self):
        return dict(original_levels_path=str(self.path), level_entries=len(self.levels),
                    violation_count=len(self.violations), violations=self.violations,
                    reviews=self.reviews,
                    consumer_repair_limit="Declarations and original-feature evidence are recorded for independent review; this gate does not prove semantic preservation")
