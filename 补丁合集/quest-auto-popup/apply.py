"""Pause the native automatic new-quest prompt; do not control a game process."""
import argparse
import json
from pathlib import Path


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--client", type=Path, default=Path(__file__).resolve().parents[2] / "DFO.exe")
    parser.add_argument("--restore", action="store_true")
    args = parser.parse_args()
    patch = json.loads(Path(__file__).with_name("patch.json").read_text(encoding="utf-8-sig"))
    before = bytes.fromhex(patch["original_hex"])
    after = bytes.fromhex(patch["replacement_hex"])
    context = bytes.fromhex(patch["context_original_hex"])
    relative = int(patch["site_va"], 16) - int(patch["context_va"], 16)
    expected, replacement = (after, before) if args.restore else (before, after)
    expected_context = context[:relative] + expected + context[relative + len(expected):]
    replacement_context = context[:relative] + replacement + context[relative + len(replacement):]
    with args.client.open("r+b") as client:
        client.seek(patch["file_offset"] - relative)
        actual = client.read(len(context))
        if actual == replacement_context:
            print("Already restored" if args.restore else "Already applied")
            return
        if actual != expected_context:
            raise RuntimeError("automatic prompt instruction differs; nothing written")
        client.seek(patch["file_offset"])
        client.write(replacement)
        client.flush()
        client.seek(patch["file_offset"])
        if client.read(len(replacement)) != replacement:
            raise RuntimeError("instruction readback differs")
    print("Restored" if args.restore else "Applied; takes effect on the next client launch")


if __name__ == "__main__":
    main()
