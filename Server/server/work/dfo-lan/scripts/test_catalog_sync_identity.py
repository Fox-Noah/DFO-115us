"""Bounded, client-free checks of local-PVF catalog synchronization."""

import io
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import auto_import
import catalog_snapshot


class CatalogSyncIdentityTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory()
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        self.client = self.root / "client"
        self.client.mkdir()
        self.project = self.root / "project"
        self.project.mkdir()
        self.bundle = self.project / "runtime/catalog-sync"
        self.profile = self.root / "profile.json"
        files = {}
        for key, name in (("pvfPath", "Script.pvf"), ("pvfSkdatPath", "sk.dat"),
                          ("pvfClientKeyExe", "DFO.exe"), ("pvfKeyMaterial", "key.json")):
            path = self.client / name
            path.write_bytes(b"synthetic source fixture")
            files[key] = str(path)
        self.profile.write_text(json.dumps(files), encoding="utf-8")
        self.cli = self.root / "fixture-cli.dll"
        self.builder = self.root / "fixture-builder.exe"
        self.cli.write_bytes(b"fixture")
        self.builder.write_bytes(b"fixture")
        self.current_digest = "a" * 64
        self.catalog = {"source": {"checksum": "historical dungeon label"},
                        "dungeons": {"9": {"ID": 9, "Mazes": [{"Rooms": [{"Map": 3}]}]}},
                        "maps": {"3": {"cells": []}}}

    def seed_old_bundle(self):
        folder = self.bundle / "versions" / ("b" * 64)
        folder.mkdir(parents=True)
        (folder / "manifest.json").write_text("{}", encoding="utf-8")
        (folder / "worldmap-consumers.json").write_text(
            '{"unindexed_world_dungeon_ids":[]}', encoding="utf-8")
        self.old_pointer = {"version": folder.name, "source": {"pvf_sha256": "c" * 64}}
        (self.bundle / "active.json").write_text(json.dumps(self.old_pointer), encoding="utf-8")

    def records(self, _cli, _env, _stage, label, paths, consume):
        index_values = {"list/dungeon.lst": (9, "dungeon/example.dgn"),
                        "list/map.lst": (3, "map/example.map"),
                        "list/worldmap.lst": (1, "worldmap/example.wdm")}
        for path in paths:
            if path in index_values:
                number, name = index_values[path]
                cells = [{"type": 0, "value": number}, {"type": 6, "text": name}]
            elif label == "worldmaps":
                cells = [{"type": 3, "text": "[dungeon]"}, {"type": 0, "value": 9}]
            elif label == "dungeons":
                cells = [{"type": 3, "text": "[quest list]"},
                         {"type": 3, "text": "[difficulty level]"},
                         *[{"type": 0, "value": value} for value in [1, 1, 1, 0, 0]]]
            else:
                cells = []
            row = {"path": path, "data_type": 1, "body_sha256": "d" * 64, "cells": cells}
            consume(json.dumps(row).encode() + b"\n", row)
        return len(paths), []

    def build(self, _binary, arguments, writer):
        writer(io.BytesIO())
        args = dict(zip(arguments[::2], arguments[1::2]))
        if args["-phase"] == "dungeons":
            self.catalog["source"]["checksum"] = args["-compat-checksum"]
            Path(args["-needs"]).write_text("[3]", encoding="utf-8")
        else:
            report = {"dungeons": 1, "dungeon_ids": [9], "referenced_maps": 1,
                      "missing_maps": [], "pending_mazes": 0, "unindexed_maps": [],
                      "skipped": [], "required_select_failures": [], "unsafe_missing_maps": []}
            Path(args["-report"]).write_text(json.dumps(report), encoding="utf-8")
        Path(args["-output"]).write_text(json.dumps(self.catalog), encoding="utf-8")

    def sync(self):
        return auto_import.sync(self.project, self.profile, self.client, self.cli,
                                self.builder, self.bundle)

    def test_changed_local_source_rebuilds_without_old_world_catalog(self):
        self.seed_old_bundle()
        with patch.object(auto_import, "cli_source_sha256", return_value=self.current_digest), \
                patch.object(auto_import, "cli_records", side_effect=self.records) as reads, \
                patch.object(auto_import, "_builder", side_effect=self.build):
            output = self.sync()
            self.assertEqual([call.args[3] for call in reads.call_args_list],
                             ["indices", "worldmaps", "dungeons", "maps"])
            result = json.loads(output.read_text(encoding="utf-8"))
            self.assertEqual(result["source"]["checksum"], self.current_digest)
            self.assertEqual(result["dungeons"]["9"]["Mazes"][0]["Rooms"][0]["Map"], 3)
            reads.reset_mock()
            self.assertEqual(self.sync(), output)
            reads.assert_not_called()

    def test_changed_source_read_failure_does_not_return_old_catalog(self):
        self.seed_old_bundle()
        with patch.object(auto_import, "cli_source_sha256", return_value=self.current_digest), \
                patch.object(auto_import, "cli_records", side_effect=catalog_snapshot.CatalogRejected("read failed")):
            with self.assertRaisesRegex(catalog_snapshot.CatalogRejected, "read failed"):
                self.sync()
        self.assertEqual(json.loads((self.bundle / "active.json").read_text()), self.old_pointer)
        self.assertEqual(json.loads((self.bundle / "status.json").read_text())["state"], "import_failed")

    def test_publication_accepts_independent_domain_labels_but_requires_map_closure(self):
        stage = self.root / "stage"
        stage.mkdir()
        dungeon_path = stage / "dungeons.json"
        dungeon_path.write_text(json.dumps(self.catalog), encoding="utf-8")
        world_path = stage / "world.json"
        world_path.write_text('{"source":{"checksum":"independent world label"}}', encoding="utf-8")
        source = {"pvf_sha256": self.current_digest}
        manifest = {"schema": catalog_snapshot.SCHEMA, "source": source,
                    "catalogs": {"dungeons": {"file": "dungeons.json", "sha256": catalog_snapshot.file_sha256(dungeon_path)},
                                 "world": {"file": "world.json", "sha256": catalog_snapshot.file_sha256(world_path)}},
                    "coverage": {"dungeons": 1, "missing_maps": 0, "pending_mazes": 0}}
        (stage / "manifest.json").write_text(json.dumps(manifest), encoding="utf-8")
        self.assertEqual(catalog_snapshot.validate_candidate(stage, source)["maps"], 1)
        self.catalog["maps"] = {}
        dungeon_path.write_text(json.dumps(self.catalog), encoding="utf-8")
        manifest["catalogs"]["dungeons"]["sha256"] = catalog_snapshot.file_sha256(dungeon_path)
        (stage / "manifest.json").write_text(json.dumps(manifest), encoding="utf-8")
        with self.assertRaisesRegex(catalog_snapshot.CatalogRejected, "referenced maps absent"):
            catalog_snapshot.validate_candidate(stage, source)


if __name__ == "__main__":
    unittest.main()
