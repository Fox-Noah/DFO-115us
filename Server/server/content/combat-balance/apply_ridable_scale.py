"""Apply the explicit current-baseline x10 policy for vehicles/disguises."""
import argparse
import json
import re
from decimal import Decimal
from pathlib import Path
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
DESIGN = HERE / "ridable-scale.json"
FLAT_INPUT = re.compile(r"(?m)^(\[(damage|absolute damage|damage increase rate)\][ \t]*\n[ \t]*)([-+]?\d+(?:\.\d+)?)(?=[ \t]*$)")


def apply(work, write=False):
    data = json.loads(DESIGN.read_text(encoding="utf-8-sig"))
    pending = []
    for row in data["entries"]:
        path = ROOT / "script" / row["path"]
        before = path.read_bytes()
        text = before.decode("utf-8-sig")
        newline = "\r\n" if b"\r\n" in before else "\n"
        if "numeric_inputs" in row:
            normalized = text.replace("\r\n", "\n")
            current = [[m[2], m[3]] for m in FLAT_INPUT.finditer(normalized)]
            owned = row["numeric_inputs"]
            if current == owned["after"]:
                continue
            if current != owned["before"]:
                raise RuntimeError("Current flat inputs differ: " + row["path"])
            def scale(match):
                value = Decimal(match[3]) * data["multiplier"]
                number = str(int(value)) if value == int(value) else format(value.normalize(), "f")
                return match[1] + number
            text = FLAT_INPUT.sub(scale, normalized).replace("\n", newline)
        for edit in row["edits"]:
            old = edit["before"].replace("\r\n", "\n").replace("\n", newline)
            new = edit["after"].replace("\r\n", "\n").replace("\n", newline)
            def owned_pattern(value):
                # A fixed HP value is a complete token: 20000 must not match
                # the prefix of an independently retuned 200000.
                tail = r"(?=\r?\n|\Z)" if value[-1:].isdigit() else ""
                return re.compile(re.escape(value) + tail)
            if owned_pattern(new).search(text):
                continue
            pattern = owned_pattern(old)
            if len(pattern.findall(text)) != 1:
                raise RuntimeError("Current source differs from the owned baseline: " + row["path"])
            text = pattern.sub(lambda match: new, text, count=1)
        after = (b"\xef\xbb\xbf" if before.startswith(b"\xef\xbb\xbf") else b"") + text.encode("utf-8")
        if after != before:
            pending.append((row["path"], path, before, after))
    work.mkdir(parents=True, exist_ok=True)
    (work / "paths.txt").write_bytes("".join(row[0] + "\n" for row in pending).encode("utf-8"))
    if write:
        with zipfile.ZipFile(work / "before.zip", "x", zipfile.ZIP_DEFLATED) as archive:
            for relative, path, before, after in pending:
                if path.read_bytes() != before:
                    raise RuntimeError("Source changed during application: " + relative)
                archive.writestr(relative, before)
                path.write_bytes(after)
    print(json.dumps({"apply": write, "defined": len(data["entries"]), "changed": len(pending)},
                     ensure_ascii=False))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--work", type=Path, required=True)
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()
    apply(args.work, args.apply)
