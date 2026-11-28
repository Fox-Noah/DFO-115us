"""Generate the native-shop wardrobe package filter from current script data.

build_catalog calls write_header(package_rows, script_root, header_path), using
each authored row's common_jobs. Standalone generation reads the currently sold
owned packages and their STK [suitable job] instead. Group numbers always follow
the current CeraShopOption.cos [job order], rather than native job enum values.
"""

import argparse
import collections
import json
import re
from pathlib import Path


OWNED_PREFIX = "stackable/cash/wardrobe_sets/"


def _read(path):
    data = Path(path).read_bytes()
    # Native COS source is UTF-16LE without a BOM; generated STK/R sources are
    # UTF-8. Preserve both source formats without modifying either file.
    encoding = "utf-16le" if b"\0" in data[:128] else "utf-8-sig"
    return data.decode(encoding).lstrip("\ufeff")


def _section(text, tag):
    match = re.search(
        r"^\[" + re.escape(tag) + r"\][ \t]*\r?\n(.*?)^\[/"
        + re.escape(tag) + r"\]",
        text,
        re.MULTILINE | re.DOTALL,
    )
    if match is None:
        raise ValueError(f"missing [{tag}] section")
    return match.group(1)


def job_groups(script_root):
    """Return COS-ordered job token groups, including their native shared jobs."""
    body = _section(_read(Path(script_root) / "etc/cerashopoption.cos"), "job order")
    groups = []
    tokens_seen = set()
    for line in body.splitlines():
        line = line.split("//", 1)[0].strip()
        if not line:
            continue
        match = re.fullmatch(r"\[job\]\s+(?:`[^`]*`|\S+)\s+(.+)", line)
        if match is None:
            raise ValueError(f"invalid COS job-order row: {line}")
        jobs = re.findall(r"`([^`]+)`", match.group(1))
        if not jobs or re.sub(r"`[^`]+`", "", match.group(1)).strip():
            raise ValueError(f"invalid COS job tokens: {line}")
        if len(set(jobs)) != len(jobs) or tokens_seen.intersection(jobs):
            raise ValueError(f"duplicate COS job tokens: {jobs}")
        tokens_seen.update(jobs)
        groups.append(tuple(jobs))
    if not groups:
        raise ValueError("COS job order is empty")
    return groups


def _index(script_root):
    return {
        int(identifier): path.strip().strip("`").replace("\\", "/")
        for identifier, path in re.findall(
            r"^\s*(\d+)\s*\n\s*([^\r\n]+)",
            _read(Path(script_root) / "list/stackable.lst"),
            re.MULTILINE,
        )
    }


def _cells(text):
    # A tab-only source line is an empty S06 cell. It must remain a cell when
    # reading the thirteen-cell package price records.
    values = []
    for line in text.splitlines():
        if not line or line.lstrip().startswith("//"):
            continue
        fields = [part for part in line.split("\t") if part] if line.startswith("\t") else [line]
        if not fields:
            values.append("")
        for field in fields:
            if field.startswith("`") and field.endswith("`"):
                values.append(field[1:-1])
            elif re.fullmatch(r"-?\d+", field):
                values.append(int(field))
            else:
                values.append(field)
    return values


def sold_packages(script_root):
    """Read current R-table bindings and registered owned STK job restrictions."""
    root = Path(script_root)
    paths = _index(root)
    cells = _cells(_section(_read(root / "etc/(r)cerashop.etc"), "package"))
    if len(cells) % 13:
        raise ValueError("incomplete thirteen-cell [package] price row")
    result = []
    for at in range(0, len(cells), 13):
        sku, identifier = cells[at:at + 2]
        path = paths.get(identifier, "")
        if not path.startswith(OWNED_PREFIX):
            continue
        jobs = re.findall(r"\[([^\]]+)\]", _section(_read(root / path), "suitable job"))
        result.append({"sku": sku, "id": identifier, "path": path, "common_jobs": jobs})
    return result


def write_header(package_rows, script_root, header_path):
    """Write template-to-COS-group metadata and return the generation summary.

    Consecutive templates with the same observed group share a range. Neither
    template IDs nor product names are used to infer a package's profession.
    """
    root = Path(script_root)
    groups = job_groups(root)
    group_by_job = {job: index for index, jobs in enumerate(groups) for job in jobs}
    templates = {}
    for row in package_rows:
        if not row["path"].replace("\\", "/").startswith(OWNED_PREFIX):
            continue
        identifier = int(row["id"])
        jobs = row.get("common_jobs")
        if jobs is None:
            jobs = re.findall(r"\[([^\]]+)\]", _section(_read(root / row["path"]), "suitable job"))
        if not jobs or any(job not in group_by_job for job in jobs):
            raise ValueError(f"package {identifier} has missing or unknown jobs: {jobs}")
        mapped = {group_by_job[job] for job in jobs}
        if len(mapped) != 1:
            raise ValueError(f"package {identifier} spans COS job groups: {jobs}")
        if identifier in templates:
            raise ValueError(f"duplicate package template: {identifier}")
        templates[identifier] = mapped.pop()
    if not templates:
        raise ValueError("no registered wardrobe package rows")

    ranges = []
    counts = collections.Counter(templates.values())
    for identifier, group in sorted(templates.items()):
        if ranges and ranges[-1][1] + 1 == identifier and ranges[-1][2] == group:
            ranges[-1][1] = identifier
        else:
            ranges.append([identifier, identifier, group])
    lines = [
        "// Generated by server/content/wardrobe/package_jobs.py. Do not edit.",
        "// Groups follow current etc/cerashopoption.cos [job order].",
        "// R-table bindings and authored common_jobs / STK [suitable job] own membership.",
        "#pragma once",
        "#include <cstddef>",
        "#include <cstdint>",
        "",
        "namespace cashshop {",
        "struct PackageJobRange {",
        "    std::uint32_t first;",
        "    std::uint32_t last;",
        "    int group;",
        "};",
        f"inline constexpr std::size_t PackageJobGroupCount = {len(groups)};",
        f"inline constexpr std::uint32_t PackageTemplateCount = {len(templates)};",
        "inline constexpr std::uint32_t PackageGroupCounts[PackageJobGroupCount] = {",
    ]
    for index, jobs in enumerate(groups):
        lines.append(f"    {counts[index]}, // {index}: {' / '.join(jobs)}")
    lines += ["};", "inline constexpr PackageJobRange PackageJobRanges[] = {"]
    lines += [f"    {{{first}u, {last}u, {group}}}," for first, last, group in ranges]
    lines += [
        "};",
        "inline constexpr int PackageGroup(std::uint32_t templateID) noexcept {",
        "    std::size_t first = 0;",
        "    std::size_t last = sizeof(PackageJobRanges) / sizeof(PackageJobRanges[0]);",
        "    while (first < last) {",
        "        const std::size_t middle = first + (last - first) / 2;",
        "        const auto& range = PackageJobRanges[middle];",
        "        if (templateID < range.first) last = middle;",
        "        else if (templateID > range.last) first = middle + 1;",
        "        else return range.group;",
        "    }",
        "    return -1;",
        "}",
        "} // namespace cashshop",
        "",
    ]
    data = "\n".join(lines).encode("utf-8")
    output = Path(header_path)
    changed = not output.is_file() or output.read_bytes() != data
    if changed:
        output.parent.mkdir(parents=True, exist_ok=True)
        output.write_bytes(data)
    return {
        "package_templates": len(templates),
        "ranges": len(ranges),
        "job_groups": [
            {"index": index, "jobs": jobs, "packages": counts[index]}
            for index, jobs in enumerate(groups)
        ],
        "header_changed": changed,
    }


def main():
    server_root = Path(__file__).resolve().parents[3]
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--script-root", type=Path, default=server_root.parent / "script")
    parser.add_argument("--header", type=Path, default=server_root.parent / "补丁合集/cashshop/package_job_groups.h")
    args = parser.parse_args()
    report = write_header(sold_packages(args.script_root), args.script_root, args.header)
    print(json.dumps(report, ensure_ascii=False))


if __name__ == "__main__":
    main()
