from decimal import Decimal
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "tools"))
import skill_mp as mp
import script_cells


class MPTokenBoundaries(unittest.TestCase):
    def test_original_endpoints_scale_independently_without_cap(self):
        for original, expected in (([0, 0], [0, 0]), ([0, 4], [0, 40]),
                                   ([4, 0], [8, 0]), ([100, 100], [200, 1000]),
                                   ([20000, 50000], [40000, 500000])):
            self.assertEqual(mp.scaled_pair(list(map(Decimal, original))),
                             list(map(Decimal, expected)))

    def test_replan_preserves_original_and_non_mp_content(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            path = root / "skill/example/test.skl"
            path.parent.mkdir(parents=True)
            before = "[maximum level]\n20\n[consume MP]\n33 209\n[maintain MP]\n1.0 9.0\n[cool time]\n4000 4000\n[pvp]\n[reference skill]\n[consume MP]\n2.0 4.0\n[/reference skill]\n[/pvp]\n"
            path.write_bytes(before.encode("utf-8"))
            baseline = {"schema": 1, "changes": [{"file": "skill/example/test.skl", "fields": [
                {"field": "consume mp", "occurrence": 0, "mode": "global", "context_path": [],
                 "old": ["22", "132"], "new": ["33", "209"]}]}]}
            report, _ = mp.build_plan(root, baseline)
            records = report["changes"][0]["fields"]
            self.assertEqual(records[0]["new"], ["44", "1320"])
            self.assertEqual(records[1]["new"], ["4.0", "40.0"])
            self.assertEqual(records[1]["context_path"], [["pvp", 1], ["reference skill", 2]])
            mp.deploy_manifest(root, report, "apply")
            self.assertEqual(path.read_text("utf-8"), before.replace("33 209", "44 1320").replace("2.0 4.0", "4.0 40.0"))
            repeated, generated = mp.build_plan(root, report)
            self.assertEqual(repeated["files_changed"], 0)
            self.assertFalse(generated)
            self.assertEqual(repeated["changes"][0]["fields"][0]["original"], ["22", "132"])
            adjusted, _ = mp.build_plan(root, report, Decimal(6), Decimal(12))
            self.assertEqual(adjusted["changes"][0]["fields"][0]["new"], ["132", "1584"])
            mp.deploy_manifest(root, report, "restore")
            self.assertEqual(path.read_bytes(), before.encode("utf-8"))

    def test_plan_rejects_missing_or_edited_baseline(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            path = root / "skill/example/test.skl"
            path.parent.mkdir(parents=True)
            baseline = {"changes": [{"file": "skill/example/test.skl", "fields": [
                {"field": "consume mp", "occurrence": 0, "mode": "global", "context_path": [],
                 "old": ["1", "10"], "new": ["2", "20"]}]}]}
            for body in ("[consume MP]\n3 30\n", "[maximum level]\n20\n"):
                path.write_text(body, "utf-8")
                with self.assertRaises(ValueError):
                    mp.build_plan(root, baseline)

    def test_comment_and_string_numbers_are_not_values(self):
        doc = "// [consume MP] 999 999\n[name]\n`[consume MP] 700 900`\n[consume MP]\n1 // level 1 cost 800\n2 /* cap 900 */\n[cool time]\n6000 6000\n"
        fields = mp.parse_fields(doc)
        targets = mp.mp_fields(fields, mp.masked(doc), "fixture")
        self.assertEqual(len(targets), 1)
        self.assertEqual(targets[0].values, [Decimal(1), Decimal(2)])

    def test_duplicate_modes_and_maintain_are_preserved(self):
        doc = "[maximum level]\n20\n[consume MP]\n9 99\n[maintain MP]\n1.0 9.0\n[cool time]\n6000 6000\n[pvp]\n[consume MP]\n10 20\n[cool time]\n12000 12000\n[/pvp]\n[dnfaos]\n[consume MP]\n4000 4000\n[cool time]\n240000 240000\n[/dnfaos]\n"
        fields = mp.parse_fields(doc)
        targets = mp.mp_fields(fields, mp.masked(doc), "fixture")
        self.assertEqual([(f.mode, f.occurrence) for f in targets],
                         [("global", 0), ("pvp", 1), ("dnfaos", 2)])
        self.assertEqual([mp.cooltime_for(f, fields) for f in targets],
                         [Decimal(6000), Decimal(12000), Decimal(240000)])
        replacements = [(t.start(), t.end(), t.group(), "12345")
                        for field in targets for t in field.tokens]
        new = mp.replace_tokens(doc, replacements)
        self.assertIn("[maintain MP]\n1.0 9.0", new)
        self.assertEqual(new.count("12345"), 6)

    def test_modern_post_awake_cap_does_not_make_awakening(self):
        doc = "[maximum level]\n50\n[growtype maximum level]\n0 0 0\n[awakening maximum level]\n0 40 0\n[/awakening maximum level]\n[purchase cost]\n80\n[/purchase cost]\n[tool AwakeningSkill]\n"
        self.assertEqual(mp.classify("mage/blacklunatic.skl", mp.parse_fields(doc)),
                         ("normal", 40))

    def test_positive_awakening_marker_overrides_fixed_level(self):
        doc = "[maximum level]\n1\n[awakening]\n2\n"
        self.assertEqual(mp.classify("priest/penalty.skl", mp.parse_fields(doc)),
                         ("awakening", 1))

    def test_reference_skill_cd_is_independent(self):
        doc = "[dungeon]\n[consume MP]\n9 99\n[cool time]\n40000 40000\n[reference skill]\n[index]\n16\n[consume MP]\n2 10\n[cool time]\n5000 5000\n[/reference skill]\n[/dungeon]\n"
        fields = mp.parse_fields(doc)
        targets = mp.mp_fields(fields, mp.masked(doc), "fixture")
        self.assertEqual([mp.cooltime_for(f, fields) for f in targets],
                         [Decimal(40000), Decimal(5000)])

    def test_cd_level_column_uses_row_stride(self):
        doc = "[consume MP]\n2 50\n[cooltime level info]\n1\n[dungeon]\n[level info]\n4 9000 3000 99 8 999999 3000 50 6\n[/level info]\n[/dungeon]\n[pvp]\n[level info]\n4 888888 10000 60 4\n[/level info]\n[/pvp]\n"
        fields = mp.parse_fields(doc)
        target = mp.mp_fields(fields, mp.masked(doc), "fixture")[0]
        self.assertEqual(mp.cooltime_for(target, fields), Decimal(3000))

    def test_bad_endpoint_shape_is_rejected(self):
        for value in ("1", "1 2 3", "-1 2", "MP=1 2"):
            doc = "[consume MP]\n" + value + "\n"
            with self.assertRaises(ValueError):
                mp.mp_fields(mp.parse_fields(doc), mp.masked(doc), "fixture")

    def test_reverse_token_replacement_checks_original_bytes(self):
        doc = "A9\n100\n"
        self.assertEqual(mp.replace_tokens(doc, [(1, 2, "9", "99999"),
                                                (3, 6, "100", "1")]),
                         "A99999\n1\n")
        with self.assertRaises(ValueError):
            mp.replace_tokens(doc, [(1, 2, "0", "9")])

    def test_fixed_manifest_apply_is_idempotent_and_restores(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            path = root / "skill/example/test.skl"
            path.parent.mkdir(parents=True)
            before = "[consume MP]\n9 99\n[maintain MP]\n1.0 9.0\n[pvp]\n[consume MP]\n2 20\n[/pvp]\n"
            path.write_text(before, encoding="utf-8")
            fields = mp.mp_fields(mp.parse_fields(before), mp.masked(before), "fixture")
            records = [{"field": f.name, "occurrence": f.occurrence, "mode": f.mode,
                        "context_path": [[n, i] for n, i in f.context_path],
                        "old": [t.group() for t in f.tokens],
                        "new": [str(int(t.group()) * 2) for t in f.tokens]} for f in fields]
            report = {"changes": [{"file": "skill/example/test.skl", "fields": records}]}
            applied = mp.deploy_manifest(root, report, "apply")
            self.assertEqual(applied["fields_written"], 2)
            after = path.read_bytes()
            repeated = mp.deploy_manifest(root, report, "apply")
            self.assertEqual(repeated["files_written"], 0)
            self.assertEqual(after, path.read_bytes())
            mp.deploy_manifest(root, report, "verify")
            mp.deploy_manifest(root, report, "restore")
            self.assertEqual(before, path.read_text("utf-8"))
            self.assertEqual(mp.deploy_manifest(root, report, "restore")["files_written"], 0)

    def test_all_file_preflight_rejects_conflict_before_writing(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            changes = []
            for filename, content in (("a.skl", "1 10"), ("b.skl", "7 70")):
                path = root / "skill/example" / filename
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text("[consume MP]\n" + content + "\n", "utf-8")
                changes.append({"file": "skill/example/" + filename,
                                "fields": [{"field": "consume mp", "occurrence": 0,
                                            "mode": "global", "context_path": [],
                                            "old": ["1", "10"], "new": ["2", "20"]}]})
            with self.assertRaises(ValueError):
                mp.deploy_manifest(root, {"changes": changes}, "apply")
            self.assertEqual((root / "skill/example/a.skl").read_text("utf-8"), "[consume MP]\n1 10\n")

    def test_mixed_old_new_manifest_state_can_restore(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            path = root / "skill/example/test.skl"
            path.parent.mkdir(parents=True)
            path.write_text("[consume MP]\n2 20\n[pvp]\n[consume MP]\n3 30\n[/pvp]\n", "utf-8")
            report = {"changes": [{"file": "skill/example/test.skl", "fields": [
                {"field": "consume mp", "occurrence": 0, "mode": "global", "context_path": [],
                 "old": ["1", "10"], "new": ["2", "20"]},
                {"field": "consume mp", "occurrence": 1, "mode": "pvp", "context_path": [["pvp", 1]],
                 "old": ["3", "30"], "new": ["6", "60"]}]}]}
            self.assertEqual(mp.deploy_manifest(root, report, "restore")["fields_written"], 1)
            self.assertIn("[consume MP]\n1 10", path.read_text("utf-8"))

    def test_typed_cells_preserve_enum_strings_raw_and_float_bits(self):
        text = "#PVF_File\n[type]\n\t[active]\n\t1.0\nRAW\t050B000000\n\t{S08}<12::key>\n"
        self.assertEqual(list(script_cells.canonical_cells(text)),
                         [(3, "[type]"), (6, "[active]"), (2, 1065353216), (5, 11), (8, "<12::key>")])

    def test_plan_cannot_overwrite_production_manifest(self):
        result = subprocess.run([sys.executable, str(Path(mp.__file__)), "plan", "--output", str(mp.DEFAULT_MANIFEST)],
                                stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(b"production manifest is immutable", result.stderr)


if __name__ == "__main__":
    unittest.main()
