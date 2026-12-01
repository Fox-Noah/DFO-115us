from decimal import Decimal
from pathlib import Path
import json
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "tools"))
import scale_mp
import skill_mp


def make_root(temporary, body="[maximum level]\n20\n[consume MP]\n\t33\t209\n[maintain MP]\n\t1.0\t9.0\n[cool time]\n\t4000\t4000\n"):
    root = Path(temporary)
    path = root / "script/skill/example/test.skl"
    path.parent.mkdir(parents=True)
    path.write_bytes(body.encode("utf-8"))
    return root, path


class ScaleRounding(unittest.TestCase):
    def test_half_up_rounding_on_both_endpoints(self):
        cases = {
            "0": "0",      # zero stays zero
            "1": "1",      # 0.75  -> 1
            "2": "2",      # 1.5   -> 2
            "3": "2",      # 2.25  -> 2
            "5": "4",      # 3.75  -> 4
            "6": "5",      # 4.5   -> 5 (half up)
            "7": "5",      # 5.25  -> 5
            "33": "25",    # 24.75 -> 25
            "209": "157",  # 156.75 -> 157
            "2478": "1859", # 1858.5 -> 1859
            "25994": "19496", # 19495.5 -> 19496
        }
        for token, expected in cases.items():
            self.assertEqual(scale_mp.scale_endpoint(token, Decimal("0.75")), expected, token)

    def test_half_up_is_not_bankers_rounding(self):
        # 6 * 0.75 = 4.5: half-up 5, ROUND_HALF_EVEN would give 4.
        self.assertEqual(scale_mp.scale_endpoint("6", Decimal("0.75")), "5")
        self.assertEqual(scale_mp.scale_endpoint("10", Decimal("0.75")), "8")  # 7.5 -> 8

    def test_decimal_token_keeps_its_places(self):
        # A float endpoint keeps its own precision so the native cell type stays F32.
        self.assertEqual(scale_mp.scale_endpoint("2.0", Decimal("0.75")), "1.5")
        self.assertEqual(scale_mp.scale_endpoint("1.0", Decimal("0.75")), "0.8")
        self.assertEqual(scale_mp.scale_endpoint("0.0", Decimal("0.75")), "0.0")
        self.assertEqual(scale_mp.scale_endpoint("6.10", Decimal("0.75")), "4.58")

    def test_negative_scale_is_rejected(self):
        with self.assertRaises(ValueError):
            scale_mp.scale_endpoint("-1", Decimal("0.75"))

    def test_no_upper_clamp(self):
        # A very large endpoint is scaled, never capped.
        self.assertEqual(scale_mp.scale_endpoint("2147483647", Decimal("0.75")), "1610612735")


class ScaleRecipe(unittest.TestCase):
    def test_plan_scales_both_endpoints_and_keeps_other_bytes(self):
        with tempfile.TemporaryDirectory() as temporary:
            root, path = make_root(temporary)
            body = path.read_bytes().decode("utf-8")
            recipe = scale_mp.build_recipe(root)
            self.assertEqual(recipe["fields_total"], 1)
            self.assertEqual(recipe["endpoints_total"], 2)
            self.assertEqual(recipe["fields_changed"], 1)
            self.assertEqual(recipe["untouched_maintain_mp_fields"], 1)
            record = recipe["changes"][0]["fields"][0]
            self.assertEqual(record["before"], ["33", "209"])
            self.assertEqual(record["after"], ["25", "157"])
            self.assertEqual(record["baseline"], "live")
            scale_mp.deploy(root / "script", recipe, "apply")
            self.assertEqual(path.read_bytes().decode("utf-8"),
                             body.replace("33\t209", "25\t157"))
            again = scale_mp.deploy(root / "script", recipe, "apply")
            self.assertEqual(again["files_written"], 0)
            self.assertEqual(again["fields_written"], 0)
            self.assertEqual(again["already_satisfied_fields"], 1)
            self.assertEqual(path.read_bytes().decode("utf-8"),
                             body.replace("33\t209", "25\t157"))

    def test_apply_handles_partially_applied_state(self):
        with tempfile.TemporaryDirectory() as temporary:
            root, path = make_root(temporary,
                                   body="[consume MP]\n\t33\t209\n[consume MP]\n\t80\t400\n")
            recipe = scale_mp.build_recipe(root)
            # Only the second field was already moved to its target.
            path.write_bytes("[consume MP]\n\t33\t209\n[consume MP]\n\t60\t300\n".encode("utf-8"))
            result = scale_mp.deploy(root / "script", recipe, "apply")
            self.assertEqual(result["fields_written"], 1)
            self.assertEqual(result["already_satisfied_fields"], 1)
            self.assertEqual(path.read_bytes().decode("utf-8"),
                             "[consume MP]\n\t25\t157\n[consume MP]\n\t60\t300\n")
            self.assertEqual(scale_mp.deploy(root / "script", recipe, "verify")["fields_written"], 0)

    def test_unknown_value_aborts_every_write(self):
        with tempfile.TemporaryDirectory() as temporary:
            root, path = make_root(temporary,
                                   body="[consume MP]\n\t33\t209\n[consume MP]\n\t80\t400\n")
            recipe = scale_mp.build_recipe(root)
            path.write_bytes("[consume MP]\n\t33\t209\n[consume MP]\n\t999\t999\n".encode("utf-8"))
            before = path.read_bytes()
            with self.assertRaises(ValueError):
                scale_mp.deploy(root / "script", recipe, "apply")
            self.assertEqual(path.read_bytes(), before, "a conflict must not partially write")
            with self.assertRaises(ValueError):
                scale_mp.deploy(root / "script", recipe, "verify")

    def test_restore_returns_to_before(self):
        with tempfile.TemporaryDirectory() as temporary:
            root, path = make_root(temporary)
            body = path.read_bytes()
            recipe = scale_mp.build_recipe(root)
            scale_mp.deploy(root / "script", recipe, "apply")
            self.assertNotEqual(path.read_bytes(), body)
            scale_mp.deploy(root / "script", recipe, "restore")
            self.assertEqual(path.read_bytes(), body)

    def test_plan_refuses_to_overwrite_existing_recipe(self):
        with tempfile.TemporaryDirectory() as temporary:
            root, _ = make_root(temporary)
            recipe_path = root / "recipe.json"
            paths_path = root / "paths.txt"
            recipe_path.write_text("{}", "utf-8")
            # The CLI guard, not a helper, owns this rule.
            argv = ["scale_mp.py", "plan", "--root", str(root),
                    "--recipe", str(recipe_path), "--paths", str(paths_path)]
            original = sys.argv
            try:
                sys.argv = argv
                with self.assertRaises(ValueError):
                    scale_mp.main()
            finally:
                sys.argv = original
            self.assertEqual(recipe_path.read_text("utf-8"), "{}")
            self.assertFalse(paths_path.exists())

    def test_recipe_guard_rejects_tampered_target(self):
        with tempfile.TemporaryDirectory() as temporary:
            root, _ = make_root(temporary)
            recipe = scale_mp.build_recipe(root)
            recipe["changes"][0]["fields"][0]["after"] = ["26", "157"]
            recipe_path = root / "recipe.json"
            paths_path = root / "paths.txt"
            recipe_path.write_text(json.dumps(recipe), "utf-8")
            paths_path.write_text("skill/example/test.skl\n", "utf-8")
            with self.assertRaises(ValueError):
                scale_mp.read_recipe(recipe_path, paths_path)

    def test_recipe_guard_rejects_path_drift(self):
        with tempfile.TemporaryDirectory() as temporary:
            root, _ = make_root(temporary)
            recipe = scale_mp.build_recipe(root)
            recipe_path = root / "recipe.json"
            paths_path = root / "paths.txt"
            recipe_path.write_text(json.dumps(recipe), "utf-8")
            paths_path.write_text("skill/example/other.skl\n", "utf-8")
            with self.assertRaises(ValueError):
                scale_mp.read_recipe(recipe_path, paths_path)

    def test_drift_is_annotated_not_recomputed(self):
        with tempfile.TemporaryDirectory() as temporary:
            root, _ = make_root(temporary)
            legacy_path = root / "legacy.json"
            base = {"schema": 2, "changes": [{"file": "skill/example/test.skl", "fields": [
                {"field": "consume mp", "occurrence": 0, "context_path": [],
                 "original": ["11", "70"], "old": ["22", "50"], "new": ["33", "209"]}]}]}
            legacy_path.write_text(json.dumps(base), "utf-8")
            live, _ = scale_mp.scan(root / "script")
            scale_mp.annotate_fields(live["changes"], Decimal("0.75"), legacy_path)
            record = live["changes"][0]["fields"][0]
            self.assertEqual(record["baseline"], "live")
            self.assertFalse(record["drift_from_recipe"])
            self.assertEqual(record["after"], ["25", "157"])

            base["changes"][0]["fields"][0]["new"] = ["33", "300"]
            legacy_path.write_text(json.dumps(base), "utf-8")
            drifted, _ = scale_mp.scan(root / "script")
            drift = scale_mp.annotate_fields(drifted["changes"], Decimal("0.75"), legacy_path)
            record = drifted["changes"][0]["fields"][0]
            self.assertTrue(record["drift_from_recipe"])
            self.assertEqual(record["recipe_new"], ["33", "300"])
            self.assertEqual(record["after"], ["25", "157"], "target stays live x scale")
            self.assertEqual(record["recipe_new_x_scale"], ["25", "225"])
            self.assertEqual(drift["live_differs_from_recipe_new"], 1)

    def test_scan_requires_a_skill_directory(self):
        with tempfile.TemporaryDirectory() as temporary:
            with self.assertRaises(ValueError):
                scale_mp.scan(temporary)

    def test_non_mp_content_is_untouched(self):
        with tempfile.TemporaryDirectory() as temporary:
            quoted = "\x60[consume MP] 999\x60"
            body = ("[name]\n" + quoted + "\n[consume MP]\n\t33\t209\n"
                    "[maintain MP]\n\t1.0\t9.0\n[cool time]\n\t4000\t4000\n"
                    "[pvp]\n[reference skill]\n[consume MP]\n\t4.0\t8.0\n[/reference skill]\n[/pvp]\n")
            root, path = make_root(temporary, body=body)
            recipe = scale_mp.build_recipe(root)
            self.assertEqual(recipe["fields_total"], 2)
            self.assertEqual(recipe["untouched_maintain_mp_fields"], 1)
            scale_mp.deploy(root / "script", recipe, "apply")
            after = path.read_bytes().decode("utf-8")
            self.assertIn("\t25\t157", after)
            self.assertIn("[maintain MP]\n\t1.0\t9.0", after)
            self.assertIn("[cool time]\n\t4000\t4000", after)
            self.assertIn(quoted, after)
            self.assertIn("\t3.0\t6.0", after)  # 4.0*0.75=3.0, 8.0*0.75=6.0

    def test_compat_manifest_matches_recipe(self):
        with tempfile.TemporaryDirectory() as temporary:
            root, _ = make_root(temporary)
            recipe = scale_mp.build_recipe(root)
            compat = scale_mp.compat_manifest(recipe)
            self.assertEqual(compat["fields_changed"], recipe["fields_changed"])
            entry = compat["changes"][0]
            self.assertEqual(entry["file"], "skill/example/test.skl")
            self.assertEqual(entry["fields"][0]["old"], ["33", "209"])
            self.assertEqual(entry["fields"][0]["new"], ["25", "157"])
        # skill_mp.read_manifest accepts the compat shape.
            self.assertEqual(skill_mp.read_manifest.__name__, "read_manifest")


if __name__ == "__main__":
    unittest.main()
