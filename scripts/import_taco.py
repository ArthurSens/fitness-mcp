#!/usr/bin/env python3
"""Import the official NEPA workbook; only the catalog is generated, never a workbook.

Requires openpyxl. Usage: python scripts/import_taco.py /path/to/taco.xlsx
"""
import hashlib
import json
import math
from pathlib import Path
import sys

import openpyxl

EXPECTED_SHA256 = 'a66b8ec528daeabc63bc2b015fc9bd8c6d76b941c2fc0ed93a4311d449302d14'
source = Path(sys.argv[1])
if hashlib.sha256(source.read_bytes()).hexdigest() != EXPECTED_SHA256:
    raise SystemExit('Workbook changed: review layout and provenance before updating the hash.')
workbook = openpyxl.load_workbook(source, read_only=True, data_only=True)
sheet = workbook['CMVCol taco3']
columns = {
    'calories_kcal': 3, 'protein_g': 5, 'carbohydrates_g': 8, 'fiber_g': 9,
    'calcium_mg': 11,
    # The pinned TACO workbook has no vitamin B12 column. Never infer zero.
    'vitamin_b12_ug': None,
    'vitamin_c_mg': 28, 'potassium_mg': 18, 'iron_mg': 16,
}
integer_nutrients = {'calories_kcal', 'calcium_mg', 'potassium_mg'}


def read_nutrient(value, key, code):
    if isinstance(value, (int, float)) and math.isfinite(value) and (
            value >= 0 or (key == 'carbohydrates_g' and value > -0.05)):
        # Published precision: integer kcal/calcium/potassium; one decimal
        # for grams, vitamin C and iron. Four negative carbohydrate residues
        # round to zero; this exception does not apply to other nutrients.
        rounded = round(value, 0 if key in integer_nutrients else 1)
        return (0 if rounded == 0 else rounded), None
    if isinstance(value, str) and value.strip().lower() == 'tr':
        return 0, 'trace_nutrients'
    if isinstance(value, str) and value.strip().lower() == 'na':
        return 0, 'not_applicable_nutrients'
    if value is None or (isinstance(value, str) and value.strip().lower() in ('*', '-', '')):
        return None, None
    raise ValueError(f'Unexpected nutrient value: {code}, {key}, {value!r}')


def set_nutrient(food, key, value, marker):
    food['per_100g'][key] = value
    if marker:
        food.setdefault(marker, []).append(key)


foods = []
group = ''
for row in sheet.iter_rows(values_only=True):
    if isinstance(row[0], str) and row[1] is None and row[0].strip():
        group = row[0].strip()
    if not isinstance(row[0], (int, float)) or not isinstance(row[1], str):
        continue
    food = {'id': f'taco:{int(row[0])}', 'name': row[1].strip(), 'group': group, 'per_100g': {}}
    for key, col in columns.items():
        value = row[col] if col is not None else None
        set_nutrient(food, key, *read_nutrient(value, key, row[0]))
    food['per_100g'].update(saturated_fat_g=None, unsaturated_fat_g=None)
    foods.append(food)
assert len(foods) == 597, len(foods)
assert len({f['id'] for f in foods}) == len(foods)

# The fatty-acid sheet is a subset, not a parallel row array. Match source IDs
# AND names (ignoring case/whitespace only); never join by row position.
by_id = {f['id']: f for f in foods}
fatty_ids = set()
for row in workbook['AGtaco3'].iter_rows(values_only=True):
    if not isinstance(row[0], (int, float)) or not isinstance(row[1], str):
        continue
    food_id = f'taco:{int(row[0])}'
    if food_id in fatty_ids or food_id not in by_id:
        raise ValueError(f'Duplicate or unknown fatty-acid ID: {food_id}')
    fatty_ids.add(food_id)
    food = by_id[food_id]
    if ''.join(food['name'].casefold().split()) != ''.join(row[1].casefold().split()):
        # The pinned file names 540 "L" in CMVCol, but "Feijoada" in AG.
        # Preserve the existing catalog identity; do not attach mismatched data.
        if food_id == 'taco:540' and food['name'] == 'L' and row[1] == 'Feijoada':
            continue
        raise ValueError(f'Fatty-acid food mismatch: {food_id}, {food["name"]!r}, {row[1]!r}')
    set_nutrient(food, 'saturated_fat_g', *read_nutrient(row[2], 'saturated_fat_g', row[0]))
    mono, mono_marker = read_nutrient(row[3], 'monounsaturated_fat_g', row[0])
    poly, poly_marker = read_nutrient(row[4], 'polyunsaturated_fat_g', row[0])
    unsaturated = None if mono is None or poly is None else round(mono + poly, 1)
    marker = None
    if unsaturated == 0:
        if 'trace_nutrients' in (mono_marker, poly_marker):
            marker = 'trace_nutrients'
        elif mono_marker == poly_marker == 'not_applicable_nutrients':
            marker = 'not_applicable_nutrients'
    set_nutrient(food, 'unsaturated_fat_g', unsaturated, marker)
assert len(fatty_ids) == 423, len(fatty_ids)
target = Path(__file__).resolve().parents[1] / 'internal/diet/catalog/foods.json'
target.write_text(json.dumps(foods, ensure_ascii=False, indent=2) + '\n')
print(f'Imported {len(foods)} foods.')
