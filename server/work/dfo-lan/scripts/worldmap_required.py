"""Discover ordinary dungeon consumers from the current PVF's worldmap scripts."""

from __future__ import annotations

SPECIAL_PATHS = ("/ancient/", "/quest/", "/scenario/", "/changeclass/", "/adventurequest/")


def selected_world_paths(index: dict[str, str]) -> list[str]:
    paths = sorted({path for path in index.values() if path.endswith(".wdm")})
    if not paths:
        raise ValueError("current worldmap index has no .wdm scripts")
    return paths


def first_dungeon_section(cells: list[dict]) -> list[int]:
    for at, cell in enumerate(cells):
        if cell.get("type") != 3 or cell.get("text") != "[dungeon]":
            continue
        values: list[int] = []
        for next_cell in cells[at + 1:]:
            if next_cell.get("type") == 3:
                break
            if next_cell.get("type") != 0 or type(next_cell.get("value")) is not int:
                raise ValueError("worldmap [dungeon] has a non-integer cell")
            if next_cell["value"] > 0:
                values.append(next_cell["value"])
        return values
    return []


def ordinary_selection(path: str, cells: list[dict]) -> tuple[bool, str]:
    if any(marker in "/" + path for marker in SPECIAL_PATHS):
        return False, "special dungeon path"
    tags = [cell.get("text") for cell in cells if cell.get("type") == 3]
    if "[quest list]" not in tags:
        return False, "no quest list"
    if "[designate dungeon difficulty]" in tags:
        return False, "designated difficulty"
    if "[tournament dungeon]" in tags:
        return False, "tournament dungeon"
    vectors: list[list[int]] = []
    for at, cell in enumerate(cells):
        if cell.get("type") != 3 or cell.get("text") != "[difficulty level]":
            continue
        vector: list[int] = []
        for next_cell in cells[at + 1:]:
            if next_cell.get("type") == 3:
                break
            if next_cell.get("type") != 0 or type(next_cell.get("value")) is not int:
                return False, "unresolved difficulty vector"
            vector.append(next_cell["value"])
        vectors.append(vector)
    if not vectors:
        return False, "no difficulty vector"
    if not all(len(row) == 5 and row[:3] == [1, 1, 1] for row in vectors):
        return False, "not ordinary first-three difficulty set"
    return True, "ordinary first-three difficulty set"
