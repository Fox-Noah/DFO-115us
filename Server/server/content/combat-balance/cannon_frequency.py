"""Apply dated Heaven Cannon cooldown and warlike values without stacking changes."""
import argparse
import json
import re
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
DESIGN = HERE / "cannon-frequency.json"


def apply_recipe(work: Path, apply=False):
    recipe = json.loads(DESIGN.read_text(encoding="utf-8-sig"))
    changes = []
    originals = {}
    for row in recipe["targets"]:
        path = ROOT / "script" / row["path"]
        original = path.read_bytes()
        text = original.decode("utf-8-sig")
        matches = list(re.finditer(r"(?m)^\[cooltime\]\r?\n([\s\S]*?)^\[/cooltime\]", text))
        if len(matches) != row["blocks"]:
            raise ValueError(f"Unexpected cooldown blocks: {row['path']}")
        updated = text
        for match in reversed(matches):
            values = [int(value) for value in match[1].split()]
            if values == row["after"]:
                continue
            if values != row["before"]:
                raise ValueError(f"Cooldown no longer matches recipe: {row['path']} {values}")
            newline = "\r\n" if "\r\n" in match[1] else "\n"
            body = "\t" + "\t".join(str(v) for v in row["after"]) + newline
            updated = updated[:match.start(1)] + body + updated[match.end(1):]
        desire = row.get("warlike")
        if desire is not None:
            warlike = re.search(r"(?m)^\[warlike\]\r?\n[ \t]*(-?\d+)", updated)
            if warlike is None or int(warlike[1]) not in (desire["before"], desire["after"]):
                raise ValueError(f"Warlike no longer matches recipe: {row['path']}")
            updated = updated[:warlike.start(1)] + str(desire["after"]) + updated[warlike.end(1):]
        if updated == text:
            continue
        originals[row["path"]] = text
        changes.append((path, original, updated, row["path"]))
    work.mkdir(parents=True, exist_ok=True)
    (work / "cannon-frequency-before.json").write_text(json.dumps(originals, ensure_ascii=False, indent=2)+"\n", encoding="utf-8")
    (work / "cannon-frequency-paths.txt").write_text("".join(c[3]+"\n" for c in changes), encoding="utf-8")
    if apply:
        for path, original, updated, _ in changes:
            if path.read_bytes() != original:
                raise RuntimeError(f"Source changed while applying: {path}")
            bom = b"\xef\xbb\xbf" if original.startswith(b"\xef\xbb\xbf") else b""
            path.write_bytes(bom + updated.encode("utf-8"))
    print(json.dumps({"apply": apply, "targets": len(recipe["targets"]), "changed": len(changes)}, ensure_ascii=False))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--work", type=Path, required=True)
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()
    apply_recipe(args.work, args.apply)
