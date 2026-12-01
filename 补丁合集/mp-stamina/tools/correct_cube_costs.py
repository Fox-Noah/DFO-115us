"""Inspect rank/gear MP and author separate, per-skill excessive-cost corrections."""
from collections import defaultdict, Counter
from decimal import Decimal, ROUND_HALF_UP
from pathlib import Path
import argparse
import json
import re
import statistics
import sys

import scale_cube_mp as cube
import skill_mp as source

ROOT = cube.ROOT
CONTENT = ROOT / "Server/server/content/talent-skills"
RECIPE = source.PACKAGE_ROOT / "data/cube_mp_exceptions_20261112.json"
WORK = ROOT / "任务区/无色技能蓝耗八成_20261112/异常纠正"
# Observed capacity is a concrete counterexample used to select excessive base
# costs, not a claim that every build has this maximum and not a runtime cap.
OBSERVED_MP = 16183


def load(path):
    return json.loads(path.read_text("utf8"))


def effective(fields, name):
    candidates = [f for f in fields if f.name == name and f.mode in {"global", "dungeon"}
                  and not any(n == "reference skill" for n, _ in f.context_path)]
    return next((f for f in candidates if f.mode == "dungeon"), candidates[0] if candidates else None)


def fee(pair, rank, maximum):
    if maximum <= 1:
        return float(pair[0])
    return float(pair[0]) + (float(pair[1]) - float(pair[0])) * (max(1, min(rank, maximum)) - 1) / (maximum - 1)


def growth(curve, rank):
    return curve[min(max(1, rank), len(curve)) - 1] if curve else None


def level_pair(fields, column):
    table = effective(fields, "level info")
    width = int(table.values[0])
    values = table.values[1:]
    return float(values[column]), float(values[-width + column])


def rounded(value, token):
    precision = len(token.split(".", 1)[1]) if "." in token else 0
    value = Decimal(str(value)).quantize(Decimal(1).scaleb(-precision), rounding=ROUND_HALF_UP)
    return format(value, f".{precision}f")


def inspect():
    sys.path.insert(0, str(CONTENT))
    from damage_budget import damage_blocks
    design = {r["path"]: r for r in load(CONTENT / "design.json")["skills"]}
    budgets = {r["path"]: r for r in load(CONTENT / "damage-budget.json")["skills"]}
    header = (ROOT / "补丁合集/tooltip90/talent_curve_data.h").read_text("utf8")
    curves = {int(k): [float(t.rstrip("f")) for t in values.split(",")]
              for k, _, values in re.findall(r"\{(\d+),(\d+),\{([^}]+)\}\}", header)}
    observations = []
    for rel in cube.registered_paths():
        text = (cube.SCRIPT / rel).read_bytes().decode("utf-8-sig")
        fields = source.parse_fields(text)
        mp = effective(fields, "consume mp")
        maximum = effective(fields, "maximum level")
        if mp is None or maximum is None or int(maximum.values[0]) <= 0:
            continue
        maximum = int(maximum.values[0])
        row = design.get(rel, {})
        curve = curves.get((row.get("job", -1) << 16) | row.get("id", 0), [])
        caps = [int(v) for f in fields if f.name in source.LEVEL_FIELDS and not f.context_path for v in f.values]
        limit = max(caps, default=0)
        required = effective(fields, "required level")
        interval = effective(fields, "required level range")
        minimum = int(required.values[0]) if required and required.tokens else 1
        step = max(1, int(interval.values[0])) if interval and interval.tokens else 1
        reachable = min(limit, max(0, 1 + (100 - minimum) // step))
        name = re.search(r"\[name\]\s*`([^`]+)`", text)
        blocks = damage_blocks(text)
        block = next((b for b in blocks if b["mode"] == "dungeon"),
                     next((b for b in blocks if b["mode"] == "global"), None))
        budget = budgets.get(rel, {})
        pair = [t.group() for t in mp.tokens]
        if len(pair) != 2:
            raise ValueError("Unexpected MP endpoints: " + rel)
        observations.append({"file": rel, "name": name[1] if name else rel,
                             "job": row.get("job"), "id": row.get("id"),
                             "kind": row.get("kind"), "role": budget.get("role"),
                             "maximum": maximum, "learnable_at_100": reachable,
                             "plus6_rank": min(maximum, max(1, reachable) + 6),
                             "mp_before": pair, "curve": curve,
                             "damage_scalar": block["value"] if block else None,
                             "cast_weight": budget.get("cast_weight", 1),
                             "cooldown": budget.get("cooldown_seconds"),
                             "is_cube": cube.cube_cost(mp, fields),
                             "normal": fee(pair, max(1, reachable), maximum),
                             "plus6": fee(pair, max(1, reachable) + 6, maximum),
                             "hard": fee(pair, maximum, maximum),
                             "_fields": fields})
    return observations


def plan(work):
    if RECIPE.exists():
        raise FileExistsError("Fixed exception recipe exists; use apply/restore")
    rows = inspect()
    peers = defaultdict(list)
    summon_peers = defaultdict(list)
    for r in rows:
        if r["kind"] == "summon" and 0 < r["hard"] <= OBSERVED_MP:
            summon_peers[r["job"]].append({"file": r["file"], "mp": r["hard"]})
        rank = r["learnable_at_100"]
        if (r["role"] == "cast" and r["kind"] in {"rotation", "burst", "control"}
                and r["cooldown"] is not None and r["cooldown"] <= 15
                and 0 < r["normal"] <= 6000 and rank > 0
                and r["curve"] and r["damage_scalar"] and r["damage_scalar"] > 0):
            damage = r["damage_scalar"] * growth(r["curve"], rank) * r["cast_weight"]
            peers[r["job"]].append({"file": r["file"], "mp_per_damage": r["normal"] / damage})
    medians = {j: statistics.median(p["mp_per_damage"] for p in group) for j, group in peers.items()}
    summon_medians = {j: statistics.median(p["mp"] for p in group) for j, group in summon_peers.items()}
    changes = []
    unresolved = []
    for r in rows:
        if not r["is_cube"]:
            continue
        capacity_outlier = r["hard"] > OBSERVED_MP
        value_outlier = False
        rank = r["learnable_at_100"]
        if (r["role"] == "cast" and r["kind"] in {"burst", "rotation"}
                and r["normal"] > 4000 and r["damage_scalar"]
                and r["curve"] and rank > 0):
            output = r["damage_scalar"] * growth(r["curve"], rank) * r["cast_weight"]
            r["mp_price_relative_to_peers"] = r["normal"] / output / medians[r["job"]]
            value_outlier = r["mp_price_relative_to_peers"] > 2
        if not capacity_outlier and not value_outlier:
            continue
        if not r["curve"]:
            # Uncompacted native 50-rank skills must use their reachable ranks;
            # do not call the unreachable rank-50 endpoint a paid-rank fault.
            if max(r["normal"], r["plus6"]) > OBSERVED_MP:
                unresolved.append(r["file"])
            r["assessment"] = "native curve; observed full/+6 fees fit reference capacity; hard endpoint remains a separate theoretical case"
            continue
        a, b = map(float, r["mp_before"])
        ratio = growth(r["curve"], r["maximum"]) / r["curve"][0]
        fields = r["_fields"]
        rel = r["file"]
        if rel == "skill/fighter/poisonsnake.skl":
            # Reusable form plus a separate upkeep is not one finite attack.
            target = 13485
            basis = "persistent awakening; same first-cost band as waveeye/awakening transforms (3738/13485), retaining separate upkeep"
        elif rel in {"skill/atpriest/ariaofregeneration.skl", "skill/mage/firstaidoflove.skl"}:
            first, last = level_pair(fields, 0)
            target = a * last / first
            basis = "bound healing column 0 grows 1.9x; cast cost tracks the same healing benefit"
        elif rel == "skill/mage/summonheilrom.skl":
            first, last = level_pair(fields, 4)
            target = a * last / first
            basis = "fixed lifetime/count; largest explicitly bound aura-value growth 55->190 (level column 4)"
        elif rel == "skill/atgunner/quartermaster.skl":
            first_time, last_time = level_pair(fields, 0)
            first_rate, last_rate = level_pair(fields, 1)
            benefit = last_time / first_time * (1 - first_rate / 1000) / (1 - last_rate / 1000)
            target = a * benefit
            basis = "duration 4100->8533ms times grenade interval recovery benefit 10%->39.6%; no fictional direct attack scalar"
        elif r["kind"] == "summon":
            target = summon_medians[r["job"]]
            basis = "same-job existing summon-cost median; a summoned body's repeatable hits are not one finite cast"
        elif r["job"] == 10:
            target = a * ratio
            basis = "creator has separate energy costs; keep initial MP and align MP growth to the live authored damage curve"
        elif r["damage_scalar"] and r["role"] == "cast":
            target = r["damage_scalar"] * growth(r["curve"], r["maximum"]) * r["cast_weight"] * medians[r["job"]]
            basis = "same-job normal finite-cast MP/normalized-damage median; current PvE scalar and compiled growth curve"
        else:
            # Legacy finite casts without an authored whole-cast budget keep a
            # premium: MP growth may rise twice as fast as damage growth.
            target = a * (1 + 2 * (ratio - 1))
            basis = "legacy cast without comparable whole-cast scalar; preserve initial cost and allow twice the proportional damage-growth increment"
        target = max(a, min(b, target))
        if target > OBSERVED_MP:
            unresolved.append(rel)
            continue
        mp = effective(fields, "consume mp")
        after = [r["mp_before"][0], rounded(target, r["mp_before"][1])]
        r.update(mp_after=after, basis=basis, capacity_outlier=capacity_outlier,
                 value_outlier=value_outlier,
                 normal_after=fee(after, max(1, r["learnable_at_100"]), r["maximum"]),
                 plus6_after=fee(after, r["plus6_rank"], r["maximum"]),
                 hard_after=fee(after, r["maximum"], r["maximum"]))
        changes.append({"file": rel, "name": r["name"], "basis": basis,
                        "fields": [{"field": mp.name, "occurrence": mp.occurrence,
                                    "context_path": [list(x) for x in mp.context_path],
                                    "before": r["mp_before"], "after": after}]})
    if unresolved:
        raise ValueError("Needs individual pricing: " + ", ".join(unresolved))
    recipe = {"kind": "cube-mp-exceptions-20261112", "policy": "separate per-skill correction after the retained global 0.8 revision; initial costs preserved",
              "observed_capacity_reference": OBSERVED_MP,
              "capacity_scope": "observed 16183 MP is a concrete reference, not every build's maximum; no runtime cap added",
              "peer_medians": medians, "peer_inputs": dict(peers),
              "summon_medians": summon_medians, "summon_inputs": dict(summon_peers),
              "rows": [{k: v for k, v in r.items() if k != "_fields"} for r in rows if r["is_cube"]],
              "changes": changes}
    work.mkdir(parents=True, exist_ok=True)
    RECIPE.write_text(json.dumps(recipe, ensure_ascii=False, indent=1) + "\n", "utf8")
    report(work, recipe)
    print(json.dumps({"cube_skills": sum(r["is_cube"] for r in rows),
                      "corrections": len(changes), "full_exceeds_reference": sum(r["normal"] > OBSERVED_MP for r in rows if r["is_cube"]),
                      "capacity_corrections": sum(r.get("capacity_outlier", False) for r in rows if "mp_after" in r),
                      "additional_value_corrections": sum(not r.get("capacity_outlier", False) for r in rows if "mp_after" in r),
                      "kinds": dict(Counter(r["kind"] for r in rows if "mp_after" in r)),
                      "highest_corrected_base_mp": max(r["hard_after"] for r in rows if "mp_after" in r)}, ensure_ascii=False))


def report(work, recipe):
    lines = ["# 高阶技能蓝耗与收益核查", "", "全部数值为基础MP与归一化伤害预算；不是游戏内最终伤害实测。16183为用户截图给出的参考蓝池，不能代替不同配装的实际最大MP。", "",
             "有限施放按当前地下城伤害标尺、已生成的成长表及同职业短循环MP/伤害中位数定价。持续形态、治疗、召唤与能量技能分别处理，不相加互斥攻击或把多段整招再乘名义段数。", "",
             "| 技能 | 可学满级/硬上限 | 满级MP 前→后 | +6 MP 前→后 | 硬上限MP 前→后 | 满级归一化输出 | 依据 |", "|---|---|---|---|---|---|---|"]
    for r in recipe["rows"]:
        if "mp_after" not in r:
            continue
        rank = r["learnable_at_100"]
        output = (r["damage_scalar"] * growth(r["curve"], max(1, rank)) * r["cast_weight"]
                  if r["curve"] and r["damage_scalar"] and r["role"] == "cast" else None)
        lines.append(f"| {r['name']} | {rank}/{r['maximum']} | {r['normal']:.0f}→{r['normal_after']:.0f} | {r['plus6']:.0f}→{r['plus6_after']:.0f} | {r['hard']:.0f}→{r['hard_after']:.0f} | {output:.0f}".replace("| None", "| 分别核算") + f" | {r['basis']} |" if output is not None else
                     f"| {r['name']} | {rank}/{r['maximum']} | {r['normal']:.0f}→{r['normal_after']:.0f} | {r['plus6']:.0f}→{r['plus6_after']:.0f} | {r['hard']:.0f}→{r['hard_after']:.0f} | 分别核算 | {r['basis']} |")
    (work / "蓝耗与收益核查.md").write_text("\n".join(lines) + "\n", "utf8")


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf8")
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=("plan", "apply", "restore"))
    parser.add_argument("--work", type=Path, default=WORK)
    args = parser.parse_args()
    if args.action == "plan":
        plan(args.work)
    else:
        cube.apply(args.work, args.action == "restore", RECIPE)
