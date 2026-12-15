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
    def nutrients(kcal, protein, carbs, saturated, unsaturated, fiber):
        return dict(zip((field for field, _ in charts.ALL_FIELDS),
                        (kcal, protein, carbs, saturated, unsaturated, fiber)))
    return {
        "date": "2026-12-09",
        "totals": {"start_date": "2026-12-09", "end_date": "2026-12-09",
                   "nutrients": nutrients(1200, 70, 140, 12, 28, 18)},
        "garmin": {"date": "2026-12-09", "calories_kcal": 1700,
                   "projected_calories_kcal": 2400, "projection_basis": "Histórico sintético"},
        "recipes": [
            {"name": "Opção A", "calculation": {"nutrients": nutrients(450, 30, 45, 5, 12, 6)}},
            {"name": "Opção B", "calculation": {"nutrients": nutrients(650, 45, 65, 7, 16, 9)}},
        ],
    }


class ChartDataTests(unittest.TestCase):
    def test_extra_nutrients_do_not_change_existing_chart_data(self):
        payload = fixture()
        before = charts.prepare(payload)
        summary = {"totals": payload["totals"], "garmin": payload["garmin"],
                   "meal": payload["recipes"][0]["calculation"]}
        summary_before = charts._shared.prepare(summary)
        micros = {"calcium_mg": 200, "vitamin_b12_ug": None, "vitamin_c_mg": 0,
                  "potassium_mg": 300, "iron_mg": None}
        for raw in [payload["totals"]["nutrients"]] + [r["calculation"]["nutrients"] for r in payload["recipes"]]:
            raw.update(micros)
            raw["partial_nutrients"] = list(micros)
        self.assertEqual(charts.prepare(payload), before)
        self.assertEqual(charts._shared.prepare(summary), summary_before)

    def test_lipid_classes_keep_independent_values_and_coverage(self):
        payload = fixture()
        payload["recipes"][0]["calculation"]["nutrients"]["unsaturated_fat_g"] = None
        _, day, _, recipes = charts.prepare(payload)
        after = recipes[0]["after"]
        self.assertEqual(after["saturated_fat_g"], 17)
        self.assertEqual(after["unsaturated_fat_g"], 28)
        self.assertNotIn("saturated_fat_g", after["partial_nutrients"])
        self.assertIn("unsaturated_fat_g", after["partial_nutrients"])
        summary = {"totals": payload["totals"], "garmin": payload["garmin"],
                   "meal": payload["recipes"][0]["calculation"]}
        bars = charts._shared.prepare(summary)[-1]
        self.assertEqual([b["total"] for b in bars], [70, 140, 40, 18])
        self.assertEqual(bars[2]["label"], "Lipídios")
        self.assertTrue(bars[2]["components"][0]["split"])
        self.assertFalse(bars[2]["components"][1]["split"])
        lipid_projection = charts._shared.nutrient_groups(after)[2]
        self.assertEqual(lipid_projection["total"], 45)
        self.assertTrue(lipid_projection["partial"])

    def test_grouped_lipids_preserve_unknown_zero_and_partial_sums(self):
        for saturated, unsaturated, expected, partial in (
            (40, 60, 100, False), (0, 0, 0, False),
            (None, 28, 28, True), (0, None, 0, True), (None, None, None, True),
        ):
            values = {"saturated_fat_g": saturated, "unsaturated_fat_g": unsaturated}
            group = charts._shared.nutrient_groups(values)[2]
            self.assertEqual(group["total"], expected)
            self.assertEqual(group["partial"], partial)
            self.assertEqual([c["total"] for c in group["components"]], [saturated, unsaturated])
        values = {"saturated_fat_g": 12, "unsaturated_fat_g": 28,
                  "partial_nutrients": ["unsaturated_fat_g"]}
        self.assertTrue(charts._shared.nutrient_groups(values)[2]["partial"])
    def test_goals_weight_and_conditional_micronutrients(self):
        payload = fixture()
        payload["goals"] = {"date": payload["date"], "goals": {
            "protein_g": {"basis": "per_kg", "value": 2, "criterion": "target"},
            "vitamin_b12_ug": {"basis": "daily", "value": 3, "criterion": "minimum"},
        }}
        payload["weight"] = {"date": "2026-12-01", "weight_kg": 70, "source": "garmin"}
        payload["totals"]["nutrients"].update(vitamin_b12_ug=1, iron_mg=4)
        payload["recipes"][0]["calculation"]["nutrients"].update(vitamin_b12_ug=None)
        goals = charts._shared.resolve_goals(payload, payload["date"])
        self.assertEqual(goals[0]["value"], 140)
        _, day, _, recipes = charts.prepare(payload)
        self.assertEqual(day["vitamin_b12_ug"], 1)
        self.assertNotIn("iron_mg", day)
        self.assertEqual(recipes[0]["after"]["vitamin_b12_ug"], 1)
        self.assertIn("vitamin_b12_ug", recipes[0]["after"]["partial_nutrients"])
        payload["weight"] = None
        self.assertIsNone(charts._shared.resolve_goals(payload, payload["date"])[0]["value"])
        for weight in (
            {"date": "2026-12-10", "weight_kg": 70, "source": "garmin"},
            {"date": "2026-12-01", "weight_kg": 70, "source": "manual"},
            {"date": "2026-12-01", "weight_kg": 0, "source": "garmin"},
        ):
            payload["weight"] = weight
            with self.assertRaises(ValueError):
                charts.prepare(payload)
        payload["weight"] = None
        payload["goals"]["date"] = "2026-12-08"
        with self.assertRaises(ValueError):
            charts.prepare(payload)

    def test_total_lipid_goal_uses_classes_and_preserves_partial_coverage(self):
        payload = fixture()
        payload["goals"] = {"date": payload["date"], "goals": {
            "fat_g": {"basis": "per_kg", "value": 1, "criterion": "target"}}}
        _, day, _, recipes = charts.prepare(payload)
        self.assertEqual(day["fat_g"], 40)
        self.assertEqual(recipes[0]["after"]["fat_g"], 57)
        self.assertNotIn("fat_g", recipes[0]["after"]["partial_nutrients"])
        payload["recipes"][0]["calculation"]["nutrients"]["unsaturated_fat_g"] = None
        _, _, _, recipes = charts.prepare(payload)
        self.assertEqual(recipes[0]["after"]["fat_g"], 45)
        self.assertIn("fat_g", recipes[0]["after"]["partial_nutrients"])

    def test_goal_percentages_preserve_rule_references_and_unknowns(self):
        goal = {"field": "calcium_mg", "value": 800, "upper": 1000, "criterion": "range"}
        data = {"calcium_mg": 600, "partial_nutrients": ["calcium_mg"]}
        progress = charts._shared.goal_progress(goal, data)
        self.assertEqual(progress["percent"], 60)
        self.assertTrue(progress["partial"])
        for criterion in ("target", "minimum", "maximum"):
            rule = {**goal, "criterion": criterion, "upper": None}
            self.assertEqual(charts._shared.goal_progress(rule, data)["percent"], 75)
        rule = {**goal, "criterion": "maximum", "value": 100}
        self.assertEqual(charts._shared.goal_progress(rule, data)["percent"], 600)
        for value in (0, None):
            rule = {**goal, "criterion": "target", "value": value}
            self.assertIsNone(charts._shared.goal_progress(rule, data)["percent"])
        self.assertIsNone(charts._shared.goal_progress(goal, {})["percent"])

    @unittest.skipUnless(importlib.util.find_spec("matplotlib"), "Matplotlib opcional no cliente")
    def test_render_has_one_goal_panel_for_all_nutrients(self):
        from unittest.mock import patch
        import matplotlib.pyplot as plt
        from matplotlib.figure import Figure
        payload = fixture()
        payload["goals"] = {"date": payload["date"], "goals": {
            "protein_g": {"basis": "daily", "value": 140, "criterion": "target"},
            "calcium_mg": {"basis": "daily", "value": 800, "max_value": 1000, "criterion": "range"},
            "vitamin_b12_ug": {"basis": "per_kg", "value": 0.03, "criterion": "minimum"},
        }}
        captured = []
        close = plt.close
        def capture(fig=None):
            if isinstance(fig, Figure):
                captured.append(fig)
            close(fig)
        with tempfile.TemporaryDirectory() as directory, patch.object(plt, "close", side_effect=capture):
            charts.render(payload, directory)
            charts._shared.render({**payload, "meal": payload["recipes"][0]["calculation"]},
                                  Path(directory) / "summary.png")
        self.assertEqual(len(captured), 4)
        for fig in captured:
            self.assertEqual(len(fig.axes), 3)
            panel = fig.axes[-1]
            self.assertEqual([tick.get_text() for tick in panel.get_yticklabels()],
                             ["Proteínas", "Cálcio", "Vitamina B12"])
            self.assertIn("%", panel.get_xlabel())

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
        recipe["saturated_fat_g"] = 0
        _, _, _, recipes = charts.prepare(payload)
        after = recipes[0]["after"]
        self.assertIsNone(after["fiber_g"])
        self.assertEqual(after["saturated_fat_g"], 12)
        self.assertNotIn("saturated_fat_g", after["partial_nutrients"])
        self.assertIn("protein_g", after["partial_nutrients"])
        self.assertEqual(charts.value_label(recipe, "saturated_fat_g"), "0,0 g")

    def test_dates_invalid_values_and_unexplained_projection_are_rejected(self):
        for change in (
            lambda p: p.update(date="2026-12-08"),
            lambda p: p["garmin"].update(date="2026-12-08"),
            lambda p: p["garmin"].update(projected_calories_kcal=1000),
            lambda p: p["garmin"].pop("projection_basis"),
            lambda p: p["totals"]["nutrients"].update(protein_g=float("nan")),
            lambda p: p["recipes"][0]["calculation"]["nutrients"].update(calories_kcal=None),
            lambda p: p["totals"]["nutrients"].update(fiber_g=True),
            lambda p: p["totals"]["nutrients"].update(partial_nutrients=["invented_nutrient"]),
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
