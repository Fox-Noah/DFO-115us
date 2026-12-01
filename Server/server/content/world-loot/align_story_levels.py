"""Align ordinary dungeon bases to the current registered main-story stages.

Only basis levels and the same levels in the existing world policy/preview
are written. Enemy levels are assigned by the run's dungeon consumer.
"""
import argparse
import json
import re
import sys
import zipfile
from collections import defaultdict
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SCRIPT = ROOT / "script"
sys.path.insert(0, str(ROOT / "Server/server/content/custom-options"))
from skill_catalog import registry, read  # noqa: E402
from generate import native_data  # noqa: E402


def values(source, tag):
    match = re.search(r"\[" + re.escape(tag) + r"\]\s*([^\[]*)", source)
    return [int(v) for v in re.findall(r"-?\d+", match[1])] if match else []


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--apply", action="store_true")
    parser.add_argument("--work", type=Path, required=True)
    args = parser.parse_args()
    args.work.mkdir(parents=True, exist_ok=True)
    quests = dict(registry(SCRIPT / "list/quest.lst", "qst"))
    dungeons = dict(registry(SCRIPT / "list/dungeon.lst", "dgn"))
    pacing = json.loads((ROOT / "Server/server/work/dfo-lan/configs/normal-story-pacing.json").read_text("utf-8-sig"))
    stages = defaultdict(list)
    for entry in pacing["entries"]:
        # The live quest registration owns the source, not an old path digest.
        path = quests[entry["quest"]]
        source = read(SCRIPT / path)
        level = values(source, "level")
        for match in re.finditer(r"\[dungeon info\]\s*([^\[]*)", source):
            row = [int(v) for v in re.findall(r"-?\d+", match[1])]
            if row and level:
                stages[row[0]].append(dict(quest=entry["quest"], path=path, level=level[0]))
    policy_path = "etc/localworldequipment.cos"
    policy_source = read(SCRIPT / policy_path)
    begin, end = policy_source.index("`") + 1, policy_source.rindex("`")
    policy = json.loads(policy_source[begin:end])
    changes, edits, before = {}, [], {}
    for dungeon in policy["dungeons"]:
        ident = dungeon["id"]
        if ident not in stages:
            continue
        target = min(entry["level"] for entry in stages[ident])
        path = dungeons[ident]
        source = read(SCRIPT / path)
        old = values(source, "basis level")[0]
        if old != target:
            result, count = re.subn(r"(\[basis level\]\s*)-?\d+", lambda m: m[1] + str(target), source, count=1)
            assert count == 1
            changes[path] = result
            before[path] = (SCRIPT / path).read_bytes()
        if old != target or dungeon["base"] != target:
            edits.append(dict(id=ident, path=path, before=old, after=target,
                              policy_before=dungeon["base"], quests=stages[ident]))
            dungeon["base"] = target
    if edits:
        before[policy_path] = (SCRIPT / policy_path).read_bytes()
        changes[policy_path] = (policy_source[:begin] +
            json.dumps(policy, ensure_ascii=False, separators=(",", ":")) + policy_source[end:])
    if args.apply:
        archive = args.work / "before-story-levels.zip"
        if before and not archive.exists():
            with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as stream:
                for path, raw in before.items():
                    stream.writestr(path, raw)
        for path, result in changes.items():
            (SCRIPT / path).write_text(result, encoding="utf-8-sig")
        if edits:
            native_data(policy)
        manifest = args.work / "paths.txt"
        paths = set(manifest.read_text("utf-8").splitlines()) if manifest.exists() else set()
        manifest.write_text("\n".join(sorted(paths | changes.keys())) + "\n", encoding="utf-8")
    report = dict(apply=args.apply, ordinary_dungeons=len(policy["dungeons"]),
                  current_story_dungeons=len(set(stages) & {d["id"] for d in policy["dungeons"]}),
                  edits=edits, changed_paths=list(changes))
    (args.work / "story-levels.json").write_text(json.dumps(report, ensure_ascii=False, indent=2), encoding="utf-8")
    print(json.dumps(dict(apply=args.apply, edits=len(edits), paths=len(changes)), ensure_ascii=False))


if __name__ == "__main__":
    main()
