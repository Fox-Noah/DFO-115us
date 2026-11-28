"""Generate scope-level evidence from snapshots, exact 90CN paths and curated native lineage.
Reads text/catalog only; never writes script, PVF or sk.dat. Unknown/conflict never permits renovation.
"""
import argparse
import collections
import json
import re
from pathlib import Path


def scalar(text, tag):
    m = re.search(r"(?m)^\[" + re.escape(tag) + r"\]\s*\n\s*(-?\d+)", text)
    return int(m.group(1)) if m else None


def equipment_type(text):
    m = re.search(r"(?m)^\[equipment type\]\s*\n\s*`\[([^]]+)\]`", text)
    return m.group(1) if m else None


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--root", type=Path, default=Path("."))
    ap.add_argument("--reference", type=Path, default=Path("D:/Game/DNF/90server/script"))
    ap.add_argument("--work", type=Path)
    ap.add_argument("--overrides", type=Path)
    a = ap.parse_args()
    work = a.work or a.root / "任务区/史诗本体特色复核_20261026"
    catalog_path = work / "catalog.json"
    if a.work is None and not catalog_path.exists():
        catalog_path = a.root / "知识区/归档/任务区必要原证/史诗本体特色复核_20261026/catalog.json"
    catalog = json.loads(catalog_path.read_text("utf8"))
    work.mkdir(parents=True, exist_ok=True)
    snapshot_path = a.root / "Server/gm-tool/configs/equipment.current37.json"
    snapshot = json.loads(snapshot_path.read_text("utf8"))
    # Snapshot identity/time does not prove every family was still unmodified.
    if not snapshot.get("source", {}).get("loaded_at", "").startswith("2026-09-11"):
        raise ValueError("Original snapshot provenance changed")
    by_id = {int(r["ID"]): r for r in snapshot["rows"]}
    overrides_path = a.overrides or a.root / "Server/server/content/equipment-balance/epic-original-level-overrides.json"
    override_data = json.loads(overrides_path.read_text("utf8"))
    overrides = {r["id"]: r for r in override_data["entries"]}
    if len(overrides) != len(override_data["entries"]):
        raise ValueError("Duplicate original-level override ID")
    records = []
    for root in catalog["entries"]:
        evidence = []
        issues = []
        # Root path is authoritative; aliases must not donate unrelated low levels.
        path = root["path"].replace("\\", "/")
        row = by_id.get(root["id"])
        if row:
            fields = row.get("Fields", {})
            types = fields.get("[equipment type]", [])
            typ = next((v.get("text", "").strip("[]") for v in types if v.get("text")), None)
            refs = fields.get("[name]", [])
            name_reference = next((v.get("reference") for v in refs if v.get("reference")), None)
            lv = fields.get("[minimum level]", [])
            level = lv[0].get("value") if lv else None
            identity = row.get("Path", "").replace("\\", "/") == path and typ == root["kind"] and name_reference == "<3::name_%s>" % root["id"]
            if identity and isinstance(level, int):
                evidence.append(dict(source_path=str(snapshot_path), entry="rows.ID=%s" % root["id"], field="Fields.[minimum level][0].value", level=level, identity="exact registered ID, exact path, equipment type and native name_ID reference", name_reference=name_reference))
            else:
                issues.append(dict(source="pre-normalization snapshot", reason="identity or minimum-level evidence incomplete", snapshot_path=row.get("Path"), snapshot_type=typ, name_reference=name_reference))
        else:
            issues.append(dict(source="pre-normalization snapshot", reason="ID absent"))
        ref = a.reference / path
        if ref.is_file():
            text = ref.read_text("utf8", errors="replace")
            typ = equipment_type(text)
            level = scalar(text, "minimum level")
            rarity = scalar(text, "rarity")
            if typ == root["kind"] and rarity == root["rarity"] and level is not None:
                evidence.append(dict(source_path=str(ref), entry=path, field="[minimum level]", level=level, identity="exact path, equipment type and rarity; localized name is not used as identity"))
            else:
                issues.append(dict(source="90CN exact path", reason="type, rarity or minimum-level mismatch", type=typ, rarity=rarity, level=level))
        else:
            issues.append(dict(source="90CN exact path", reason="path absent"))
        primary = next((e for e in evidence if "rows.ID=" in e["entry"]), None)
        override = overrides.get(root["id"])
        if override is not None:
            native = override["canonical_native"]
            native_row = by_id.get(native["id"], {})
            native_fields = native_row.get("Fields", {})
            native_levels = native_fields.get("[minimum level]", [])
            native_level = native_levels[0].get("value") if native_levels else None
            if (override["path"] != path or override["kind"] != root["kind"]
                    or override["rarity"] != root["rarity"] or primary is None
                    or primary["level"] != override["snapshot_local_minimum_level"]
                    or native_row.get("Path", "").replace("\\", "/") != native["path"]
                    or native_level != native["minimum_level"]
                    or native_level != override["scope_original_level"]):
                raise ValueError("Original-level lineage evidence mismatch for %s" % root["id"])
            # Keep the local snapshot's true level1; a separate exact lineage chooses scope90.
            evidence.append(dict(source_path=str(overrides_path), entry="entries.id=%s" % root["id"],
                                 field="scope_original_level", level=override["scope_original_level"],
                                 identity="curated exact local ID/path to canonical native ID/path lineage",
                                 canonical_native=native, identity_witness=override["identity_witness"],
                                 cross_evidence=override["evidence"]))
        levels = sorted({e["level"] for e in evidence})
        conflict = len(levels) > 1
        # Curated lineage resolves known older local adaptations; other roots keep existing precedence.
        level = override["scope_original_level"] if override else primary["level"] if primary else levels[0] if len(levels) == 1 else None
        band = "unknown" if level is None else "lt80" if level < 80 else "ge80"
        record = dict(id=root["id"], canonical_id=root.get("canonical_id"), path=path, name=root["name"], kind=root["kind"], alias_ids=[x["id"] for x in root.get("aliases", [])], original_level=level, band=band, conflict=conflict, secondary_conflict=conflict and primary is not None and override is None, evidence=evidence, issues=issues, renovation_level_gate=band == "lt80", original_performance_poor="not_assessed", scope_rule="lt80 still needs independent poor-original-performance decision; ge80 numeric edits only, native mechanism-consumer repair separate; unknown forbids renovation")
        if override:
            record.update(snapshot_local_minimum_level=primary["level"], native_family_original_level=level,
                          scope_override_source=str(overrides_path), canonical_native_id=override["canonical_native"]["id"],
                          conflict_resolution="curated native lineage; local snapshot level retained as older adaptation")
        records.append(record)
    counts = collections.Counter(r["band"] for r in records)
    summary = dict(roots=len(records), ids=sum(len(r["alias_ids"]) for r in records), bands=dict(counts), conflict_roots=sum(r["conflict"] for r in records), snapshot_evidence=sum(any("rows.ID=" in e["entry"] for e in r["evidence"]) for r in records), reference_90_evidence=sum(any(e["field"] == "[minimum level]" for e in r["evidence"]) for r in records))
    summary["scope_override_roots"] = sum("scope_override_source" in r for r in records)
    output = dict(schema=1, purpose="Original family scope-level evidence only; never design approval", snapshot_source=snapshot["source"], scope_override_source=str(overrides_path), summary=summary, entries=records)
    (work / "original-levels.json").write_text(json.dumps(output, ensure_ascii=False, indent=2) + "\n", "utf8")
    report = "# 原始等级范围\n\n" + json.dumps(summary, ensure_ascii=False, indent=2) + "\n\n"
    report += "快照目录源：`Server/gm-tool/configs/equipment.current37.json`，source.loaded_at=2026-09-11T06:29:50.4580548Z，source.format=dfo_20260901_inner。原字段是 Fields.[minimum level]；不以 grade 代等级。时间早于后来全体归一不证明个别家族此前未改：37根自制复制件在同快照已minimum1，正式原型仍90。逐项核对ID、完整路径、equipment type与name_ID引用。精确派生谱系由正式epic-original-level-overrides.json维护，保留snapshot_local_minimum_level1，范围取原生家族90/ge80，不按目录名泛推。\n\n"
    report += "普通90CN补证只读取精确同路径并核类型/稀有度；跨ID谱系仅限正式覆写表逐根已证项，含正式制作原型、同快照90与90CN本体90的交叉证据。已知本地旧改写由覆写表解决scope冲突，原快照1不改写为90；其他项保原首证优先，缺证/未解决冲突不默认低值。本地化名字不单独认同物，normalization-before.zip非归1前证据。\n\n"
    report += "本轮unknown 92根：74根ID不在快照，18根虽同路径同类型但原生name引用并非本ID，均无90CN同路径补证；这些项保留unknown，不能因现代外观或名字推定等级。原始来源时点的记录定位：`任务区/全装备翻新_20261017/work/renovation/batches.md`第5、12行与`任务区/全装备翻新_20261017/work/review/review_0.md`第303行。\n\n执行守卫：lt80仅通过等级门，还必须另行确认原本性能较差；ge80只调原字段数值，原机制消费者修复另列；unknown禁止翻新。所有alias跟随该根消费机制，但不把alias低等级捐给根。逐根来源、冲突和缺项见original-levels.json。\n\n"
    report += "剩余来源：unknown先处理快照身份不完整项，回equipment.lst与name引用核对；已证旧本地改写只按精确谱系覆写，不把时间戳或现役等级当每件原始等级保证。其他冲突/缺证保留逐项证据，不以现代家族名称猜级。生成只读文本/目录，不读PVF、不修改script/sk.dat；生成成功不代表测试或游戏运行通过。\n"
    (work / "原始等级范围.md").write_text(report, "utf8")
    print(json.dumps(summary, ensure_ascii=False))


if __name__ == "__main__":
    main()
