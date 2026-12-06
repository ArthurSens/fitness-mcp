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
sheet = openpyxl.load_workbook(source, read_only=True, data_only=True)['CMVCol taco3']
columns = {'calories_kcal': 3, 'protein_g': 5, 'carbohydrates_g': 8, 'fat_g': 6, 'fiber_g': 9}
foods = []
group = ''
for row in sheet.iter_rows(values_only=True):
    if isinstance(row[0], str) and row[1] is None and row[0].strip():
        group = row[0].strip()
    if not isinstance(row[0], (int, float)) or not isinstance(row[1], str):
        continue
    nutrients = {}
    traces = []
    not_applicable = []
    for key, col in columns.items():
        value = row[col]
        if isinstance(value, (int, float)) and math.isfinite(value) and value > -0.05:
            # Published TACO precision: integer kcal, one decimal for grams.
            # Four carbohydrate-by-difference residues round to zero at that precision.
            rounded = round(value, 0 if key == 'calories_kcal' else 1)
            nutrients[key] = 0 if rounded == 0 else rounded
        elif isinstance(value, str) and value.strip().lower() == 'tr':
            nutrients[key] = 0
            traces.append(key)
        elif isinstance(value, str) and value.strip().lower() == 'na':
            # NA means "não aplicável", e.g. fiber in meat or protein in pure oil.
            # Preserve the marker separately; this is not a measured zero.
            nutrients[key] = 0
            not_applicable.append(key)
        elif value is None or (isinstance(value, str) and value.strip().lower() in ('*', '-', '')):
            nutrients[key] = None
        else:
            raise ValueError(f'Unexpected nutrient value: {row[0]}, {key}, {value!r}')
    food = {'id': f'taco:{int(row[0])}', 'name': row[1].strip(), 'group': group, 'per_100g': nutrients}
    if traces:
        food['trace_nutrients'] = traces
    if not_applicable:
        food['not_applicable_nutrients'] = not_applicable
    foods.append(food)
assert len(foods) == 597, len(foods)
assert len({f['id'] for f in foods}) == len(foods)
target = Path(__file__).resolve().parents[1] / 'internal/diet/catalog/foods.json'
target.write_text(json.dumps(foods, ensure_ascii=False, indent=2) + '\n')
print(f'Imported {len(foods)} foods.')
