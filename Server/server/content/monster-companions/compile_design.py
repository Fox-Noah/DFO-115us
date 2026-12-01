"""Project authored companion edges onto the registered 115US main story."""

import argparse
import json
import re
import sys
from collections import Counter, defaultdict
from pathlib import Path


HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT / "script"
sys.path.insert(0, str(HERE.parent / "custom-options"))
from skill_catalog import field, read, registry


def load(path):
    return json.loads(path.read_text(encoding="utf-8-sig"))


def validate_graph(catalog):
    forms = {form["item"]: form for form in catalog["forms"]}
    if len(forms) != len(catalog["forms"]) or catalog["hatchling"] in forms:
        raise ValueError("Duplicate companion identity")
    for item, form in forms.items():
        if form["stage"] not in range(1, 5) or form["source_rank"] not in range(4) or form["skill_grade"] not in range(3):
            raise ValueError(f"Invalid evolution profile for {item}")
    if catalog.get("stage_basis") != "actual_companion_combat_v1":
        raise ValueError("Missing actual-combat stage review")
    forms[catalog["hatchling"]] = {"stage": 0, "source_rank": 0, "skill_grade": 0}
    graph = {int(item): edges for item, edges in catalog["edges"].items()}
    if graph.keys() - forms.keys():
        raise ValueError("Unknown source in companion evolution graph")
    reachable = {catalog["hatchling"]}
    for stage in range(5):
        for item, form in forms.items():
            if form["stage"] != stage:
                continue
            if item not in reachable:
                raise ValueError(f"Unreachable companion form {item}")
            edges = graph.get(item, [])
            if (stage == 4 and edges) or (stage > 0 and len(edges) > catalog["max_routes"]):
                raise ValueError(f"Unexpected number of routes from {item}")
            if stage < 4 and not any(edge["min_points"] == 0 for edge in edges):
                raise ValueError(f"Missing fallback evolution from {item}")
            seen = set()
            for edge in edges:
                dest = edge["to"]
                target = forms.get(dest)
                if (dest in seen or target is None or target["stage"] != stage + 1
                        or not edge["tag"] or edge["weight"] < 1 or edge["min_points"] < 0):
                    raise ValueError(f"Invalid companion evolution edge {item} -> {dest}")
                seen.add(dest)
            reachable.update(seen)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", required=True, type=Path)
    args = parser.parse_args()
    design = load(ROOT / "Server/server/work/dfo-lan/internal/inventory/monster_companions.generated.json")
    themes = load(HERE / "dungeon-themes.json")
    validate_graph(design)

    quests = dict(registry(SCRIPT / "list/quest.lst", "qst"))
    dungeons = dict(registry(SCRIPT / "list/dungeon.lst", "dgn"))
    pacing = load(ROOT / "Server/server/work/dfo-lan/configs/normal-story-pacing.json")
    stages, typed = defaultdict(set), defaultdict(dict)
    for entry in pacing["entries"]:
        quest = entry["quest"]
        for match in re.finditer(r"\[dungeon info\]\s*(\d+)", read(SCRIPT / quests[quest])):
            stages[int(match[1])].add(quest)
    for tag, families in themes.items():
        for reason, ids in families.items():
            for dungeon in ids:
                if tag in typed[dungeon]:
                    raise ValueError(f"Repeated annotation {tag} for {dungeon}")
                typed[dungeon][tag] = reason

    rows = []
    for ident in sorted(stages.keys() | typed.keys()):
        path = re.sub(r"/+", "/", dungeons[ident].replace("\\", "/"))
        script = read(SCRIPT / path)
        rows.append({"id": ident, "name": field(script, "name"), "path": path,
                     "main_story_quests": sorted(stages.get(ident, [])),
                     "themes": {"adventure": "通用冒险", **typed.get(ident, {})},
                     "experience_disabled": bool(re.search(r"(?m)^\[disable exp\]\s*$", script))})

    summary = {"story_quests": len(pacing["entries"]), "story_dungeons": len(stages),
               "additional_dungeons": len(typed.keys() - stages.keys()),
               "theme_counts": dict(Counter(tag for row in rows for tag in row["themes"])),
               "forms": len(design["forms"]), "edges": sum(map(len, design["edges"].values()))}
    args.out.parent.mkdir(parents=True, exist_ok=True)
    evolution = {key: val for key, val in design.items() if key != "enemy_themes"}
    args.out.write_text(json.dumps({"summary": summary, "dungeons": rows, "evolution": evolution},
                                    ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(summary, ensure_ascii=False))


if __name__ == "__main__":
    main()
