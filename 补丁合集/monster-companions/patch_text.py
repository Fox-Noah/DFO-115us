"""Apply the native creature experience tooltip format correction."""

import re
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "skill-variation-access"))
from dstr_codec import unwrap, wrap


def main():
    target = HERE.parents[1] / "dstr.dat"
    original = target.read_bytes()
    text, size = unwrap(original)
    match, = re.finditer(r"(?m)^2260>[^\r\n]*", text)
    before = "2260>宠物经验值%d%%%%"
    after = "2260>宠物经验值%d%%"
    prefix, separator, suffix = match[0].partition(r"\n")
    if not separator or prefix not in (before, after):
        raise ValueError("Unexpected creature experience DSTR format")
    if prefix == after:
        print(match[0])
        return
    updated = text[:match.start()] + after + separator + suffix + text[match.end():]
    replacement = wrap(updated, size)
    if unwrap(replacement)[0] != updated:
        raise ValueError("DSTR readback failed")
    staged = target.with_name("dstr.monster-companions.tmp")
    with staged.open("xb") as stream:
        stream.write(replacement)
    try:
        if target.read_bytes() != original:
            raise ValueError("DSTR changed before deployment")
        staged.replace(target)
    finally:
        staged.unlink(missing_ok=True)
    print(after + separator + suffix)


if __name__ == "__main__":
    main()
