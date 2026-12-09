#!/usr/bin/env python3
"""Check recommendation chart data without Matplotlib, network or personal data."""

import copy
import importlib.util
from pathlib import Path
import unittest
import tempfile


ROOT = Path(__file__).resolve().parents[1]
SPEC = importlib.util.spec_from_file_location(
    "recipe_charts", ROOT / "skills/fitness-recommend-recipes/scripts/render_recommendations.py")
charts = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(charts)


def fixture():
    def nutrients(kcal, protein, carbs, fat, fiber):
        return dict(zip((field for field, _ in charts.ALL_FIELDS),
                        (kcal, protein, carbs, fat, fiber)))
    return {
        "date": "2026-12-09",
        "totals": {"start_date": "2026-12-09", "end_date": "2026-12-09",
                   "nutrients": nutrients(1200, 70, 140, 40, 18)},
        "garmin": {"date": "2026-12-09", "calories_kcal": 1700,
                   "projected_calories_kcal": 2400, "projection_basis": "Histórico sintético"},
        "recipes": [
            {"name": "Opção A", "calculation": {"nutrients": nutrients(450, 30, 45, 17, 6)}},
            {"name": "Opção B", "calculation": {"nutrients": nutrients(650, 45, 65, 23, 9)}},
        ],
    }


class ChartDataTests(unittest.TestCase):
    def test_display_manifest_embeds_every_existing_chart(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            paths = [root / name for name in ("day.png", "recipe-1.png", "recipe-2.png", "recipe-3.png")]
            for path in paths:
                path.touch()
            manifest = charts.write_display_manifest(paths, ["A", "B", "C"])
            content = manifest.read_text()
            for path in paths:
                self.assertIn(f"]({path.resolve().as_posix()})", content)
            self.assertEqual(content.count("!["), 4)
            paths[-1].unlink()
            with self.assertRaises(ValueError):
                charts.write_display_manifest(paths, ["A", "B", "C"])

    def test_alternatives_share_the_same_day_without_mutating_inputs(self):
        payload = fixture()
        original = copy.deepcopy(payload)
        _, day, _, recipes = charts.prepare(payload)
        self.assertEqual(recipes[0]["after"]["calories_kcal"], 1650)
        self.assertEqual(recipes[1]["after"]["calories_kcal"], 1850)
        self.assertEqual(recipes[1]["after"]["fiber_g"], 27)
        self.assertEqual(day["calories_kcal"], 1200)
        self.assertEqual(payload, original)

    def test_missing_day_does_not_become_zero_or_complete_total(self):
        payload = fixture()
        payload["totals"] = None
        _, day, _, recipes = charts.prepare(payload)
        self.assertIsNone(day["calories_kcal"])
        self.assertEqual(charts.value_label(day, "protein_g"), "Não informado")
        self.assertEqual(recipes[0]["after"]["calories_kcal"], 450)
        self.assertIn("calories_kcal", recipes[0]["after"]["partial_nutrients"])
        self.assertIn("parcial", charts.value_label(recipes[0]["after"], "calories_kcal"))

    def test_unknowns_partial_totals_and_explicit_zero_remain_distinct(self):
        payload = fixture()
        day = payload["totals"]["nutrients"]
        day["fiber_g"] = None
        day["partial_nutrients"] = ["protein_g"]
        recipe = payload["recipes"][0]["calculation"]["nutrients"]
        recipe["fiber_g"] = None
        recipe["fat_g"] = 0
        _, _, _, recipes = charts.prepare(payload)
        after = recipes[0]["after"]
        self.assertIsNone(after["fiber_g"])
        self.assertEqual(after["fat_g"], 40)
        self.assertNotIn("fat_g", after["partial_nutrients"])
        self.assertIn("protein_g", after["partial_nutrients"])
        self.assertEqual(charts.value_label(recipe, "fat_g"), "0,0 g")

    def test_dates_invalid_values_and_unexplained_projection_are_rejected(self):
        for change in (
            lambda p: p.update(date="2026-12-08"),
            lambda p: p["garmin"].update(date="2026-12-08"),
            lambda p: p["garmin"].update(projected_calories_kcal=1000),
            lambda p: p["garmin"].pop("projection_basis"),
            lambda p: p["totals"]["nutrients"].update(protein_g=float("nan")),
            lambda p: p["recipes"][0]["calculation"]["nutrients"].update(calories_kcal=None),
            lambda p: p["totals"]["nutrients"].update(fiber_g=True),
        ):
            payload = fixture()
            change(payload)
            with self.subTest(payload=payload), self.assertRaises(ValueError):
                charts.prepare(payload)

    def test_unavailable_garmin_does_not_block_recipe_simulations(self):
        payload = fixture()
        payload["garmin"] = None
        _, _, garmin, recipes = charts.prepare(payload)
        self.assertEqual(garmin, {})
        self.assertEqual(recipes[0]["after"]["calories_kcal"], 1650)


if __name__ == "__main__":
    unittest.main()
