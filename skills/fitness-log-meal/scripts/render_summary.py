#!/usr/bin/env python3
"""Render confirmed meal/day data with Matplotlib; never writes to the MCP.

Usage: python render_summary.py summary.json summary.png
Input: {"meal": <meal object or null after deletion>, "totals": <diet totals>,
        "garmin": {"date": "YYYY-MM-DD", "calories_kcal": <number or null>,
                   "consulted_at": "...", "last_sync_at": <string or null>}}
Optional goals: diet_get_goals response; weight: {weight_kg, date, source: "garmin"}.
Use only the Garmin total for the same local day. No credentials or network needed.
"""

from datetime import date as calendar_date
import argparse
import json
import math
from pathlib import Path


FIELDS = [("protein_g", "Proteínas"), ("carbohydrates_g", "Carboidratos"),
          ("saturated_fat_g", "Lipídios saturados"),
          ("unsaturated_fat_g", "Lipídios insaturados"), ("fiber_g", "Fibras")]


MACRO_COLORS = {
    "protein_g": "#fc426a",
    "fat_g": "#fcc442",
    "carbohydrates_g": "#428cfc",
    "saturated_fat_g": "#fcc442",
    "unsaturated_fat_g": "#f5da83",
    "fiber_g": "#42fc64",
}


DISPLAY_GROUPS = [
    ("Proteínas", ("protein_g",)), ("Carboidratos", ("carbohydrates_g",)),
    ("Lipídios", ("saturated_fat_g", "unsaturated_fat_g")), ("Fibras", ("fiber_g",)),
]


def grouped_bars(bars):
    by_field = {bar["field"]: bar for bar in bars}
    rows = []
    for label, fields in DISPLAY_GROUPS:
        components = [by_field[field] for field in fields]
        known = [c["total"] for c in components if c["total"] is not None]
        rows.append({"label": label, "total": sum(known) if known else None,
                     "partial": any(c["partial"] for c in components),
                     "split": any(c["split"] for c in components), "components": components})
    return rows


def nutrient_groups(data):
    return grouped_bars([{"field": field, "total": data.get(field), "split": False,
                          "partial": data.get(field) is None or field in data.get("partial_nutrients", [])}
                         for field, _ in FIELDS])


def lipid_legend():
    from matplotlib.patches import Patch
    return [Patch(facecolor=MACRO_COLORS[field], label=label)
            for field, label in FIELDS if field in ("saturated_fat_g", "unsaturated_fat_g")]


def number(value):
    return isinstance(value, (int, float)) and not isinstance(value, bool) and math.isfinite(value) and value >= 0


def fmt(value, decimals=1):
    return f"{value:,.{decimals}f}".replace(",", "_").replace(".", ",").replace("_", ".")


GOAL_FIELDS = {
    "calories_kcal": ("Calorias", "kcal"),
    "fat_g": ("Lipídios", "g"),
    **{field: (label, "g") for field, label in FIELDS},
    "saturated_fat_g": ("Lipídios saturados", "g"),
    "unsaturated_fat_g": ("Lipídios insaturados", "g"),
    "calcium_mg": ("Cálcio", "mg"), "vitamin_b12_ug": ("Vitamina B12", "µg"),
    "vitamin_c_mg": ("Vitamina C", "mg"), "potassium_mg": ("Potássio", "mg"),
    "iron_mg": ("Ferro", "mg"),
}


def resolve_goals(payload, date):
    """Resolve declared rules using an explicitly identified Garmin measurement only."""
    plan = payload.get("goals")
    if plan is None:
        return []
    if plan.get("date") != date:
        raise ValueError("Metas devem representar a mesma data local")
    weight = payload.get("weight") or {}
    resolved = []
    for field, rule in plan["goals"].items():
        if field not in GOAL_FIELDS or rule.get("basis") not in ("daily", "per_kg"):
            raise ValueError("Nutriente ou base de meta inválido")
        value, upper = rule.get("value"), rule.get("max_value")
        criterion = rule.get("criterion")
        if not number(value) or criterion not in ("target", "minimum", "maximum", "range"):
            raise ValueError("Valor ou critério de meta inválido")
        if criterion == "range":
            if not number(upper) or upper < value:
                raise ValueError("Intervalo de meta inválido")
        elif upper is not None:
            raise ValueError("max_value só pode ser usado em range")
        unit = GOAL_FIELDS[field][1]
        formula = fmt(value) + (f"–{fmt(upper)}" if upper is not None else "") + f" {unit}"
        formula += "/kg/dia" if rule["basis"] == "per_kg" else "/dia"
        factor, note = 1, ""
        if rule["basis"] == "per_kg":
            kg, measured = weight.get("weight_kg"), weight.get("date")
            if kg is None:
                factor = None
                note = " · peso Garmin indisponível"
            else:
                if (not number(kg) or kg <= 0 or weight.get("source") != "garmin"
                        or not isinstance(measured, str)
                        or calendar_date.fromisoformat(measured).isoformat() != measured
                        or measured > date):
                    raise ValueError("Peso Garmin inválido ou posterior ao dia avaliado")
                factor = kg
                note = f" · {formula} · Garmin {fmt(kg)} kg ({measured})"
        resolved.append({"field": field, "criterion": criterion,
                         "value": None if factor is None else value * factor,
                         "upper": None if factor is None or upper is None else upper * factor,
                         "formula": formula,
                         "note": note})
    return resolved


def goal_nutrients(data):
    """Total lipids follow the existing display sum; missing classes remain partial."""
    out = dict(data)
    parts = [data.get(f) for f in ("saturated_fat_g", "unsaturated_fat_g")]
    if any(v is not None and not number(v) for v in parts):
        raise ValueError("Lipídios inválidos")
    known = [v for v in parts if v is not None]
    out["fat_g"] = sum(known) if known else None
    partial = list(data.get("partial_nutrients", []))
    if any(v is None for v in parts) or any(f in partial for f in ("saturated_fat_g", "unsaturated_fat_g")):
        if "fat_g" not in partial:
            partial.append("fat_g")
    out["partial_nutrients"] = partial
    return out


def goal_progress(goal, data):
    """Normalize against the rule reference, preserving unavailable and partial data."""
    field = goal["field"]
    value = data.get(field)
    if value is not None and not number(value):
        raise ValueError(f"Nutriente inválido: {field}")
    reference = goal["upper"] if goal["criterion"] == "range" else goal["value"]
    percent = None if value is None or reference in (None, 0) else value / reference * 100
    return {"value": value, "reference": reference, "percent": percent,
            "partial": field in data.get("partial_nutrients", [])}


def draw_goals(axes, goals, day, after=None, maxima=None):
    """A single panel for all goals; percentages permit unlike units on one axis."""
    if not goals:
        return
    from matplotlib.patches import Patch
    from matplotlib.ticker import PercentFormatter
    axis = axes[0]
    day = goal_nutrients(day)
    after = None if after is None else goal_nutrients(after)
    rows = [("Registrado", day)] + ([] if after is None else [("Com esta receita", after)])
    maximum = 100
    for goal in goals:
        for _, data in rows:
            progress = goal_progress(goal, data)
            maximum = max(maximum, progress["percent"] or 0)
        ref = goal["upper"] if goal["criterion"] == "range" else goal["value"]
        if ref:
            maximum = max(maximum, (maxima or {}).get(goal["field"], 0) / ref * 100)
    ticks, labels = [], []
    for i, goal in enumerate(goals):
        field = goal["field"]
        label, unit = GOAL_FIELDS[field]
        center = i * 1.55
        ticks.append(center)
        labels.append(label)
        criterion = {"target": "Alvo", "minimum": "Mínimo", "maximum": "Máximo", "range": "Faixa"}[goal["criterion"]]
        target = goal["value"]
        if target is None:
            target_text = goal["formula"]
        else:
            target_text = fmt(target) + (f"–{fmt(goal['upper'])}" if goal["upper"] is not None else "") + f" {unit}/dia"
        if goal["criterion"] == "range" and goal["upper"]:
            lower = target / goal["upper"] * 100
            axis.barh(center, 100-lower, left=lower, height=.85, color="#777777", alpha=.12, zorder=0)
            axis.vlines(lower, center-.43, center+.43, color="#777777", linestyle=":")
        for j, (_, data) in enumerate(rows):
            progress = goal_progress(goal, data)
            value, percent = progress["value"], progress["percent"]
            y = center + ((j-.5)*.37 if after is not None else 0)
            if value is None:
                text = "Não informado"
            else:
                text = f"{fmt(value)} {unit}"
                if percent is not None:
                    text += f" · {fmt(percent, 0)}%"
                elif progress["reference"] == 0:
                    text += " · referência zero; % indisponível"
                if progress["partial"]:
                    text += " · parcial"
            if percent is not None:
                axis.barh(y, percent, height=.29, color=MACRO_COLORS.get(field, "#417CB5"),
                          alpha=.4 if j == 0 else 1, hatch="//" if progress["partial"] else None)
            axis.text((percent or 0)+maximum*.02, y, text, va="center", fontsize=9)
        axis.text(0, center+.56, f"{criterion}: {target_text}{goal['note']}", va="center", fontsize=8, color="#55616D")
    axis.axvline(100, color="#555555", linestyle="--", linewidth=1, zorder=0)
    axis.set_yticks(ticks, labels, fontsize=10)
    axis.set_xlim(0, maximum*1.7)
    axis.set_ylim(ticks[-1]+.95, -.7)
    axis.set_title("Metas do dia · consumo registrado", loc="left", fontsize=12, pad=24)
    axis.set_xlabel("% da referência · na faixa, 100% é o limite superior", fontsize=9)
    axis.xaxis.set_major_formatter(PercentFormatter())
    if after is not None:
        axis.legend(handles=[Patch(facecolor="#808080", alpha=.4, label="Registrado"),
                             Patch(facecolor="#808080", label="Com esta receita")],
                    loc="upper right", bbox_to_anchor=(1, 1.15), frameon=False, fontsize=8, ncol=2)
    for side in ("top", "right", "left"):
        axis.spines[side].set_visible(False)


def prepare(payload):
    totals = payload["totals"]
    date = totals["start_date"]
    if date != totals["end_date"]:
        raise ValueError("O resumo deve representar um único dia")
    day = totals["nutrients"]
    if not number(day.get("calories_kcal")):
        raise ValueError("Calorias diárias ausentes ou inválidas")
    garmin = payload.get("garmin") or {}
    spent = garmin.get("calories_kcal")
    if spent is not None and (not number(spent) or garmin.get("date") != date):
        raise ValueError("Gasto Garmin inválido ou de outra data")
    meal = (payload.get("meal") or {}).get("nutrients")
    day_partial = day.get("partial_nutrients", [])
    meal_partial = (meal or {}).get("partial_nutrients", [])
    bars = []
    for field, label in FIELDS:
        total = day.get(field)
        current = (meal or {}).get(field)
        if total is not None and not number(total):
            raise ValueError(f"Total inválido: {field}")
        if current is not None and not number(current):
            raise ValueError(f"Refeição inválida: {field}")
        partial = field in day_partial or total is None
        split = meal is not None and not partial and field not in meal_partial and current is not None
        if split and current > total + 1e-8:
            raise ValueError(f"Refeição supera o total do dia: {field}")
        bars.append({"field": field, "label": label, "total": total, "current": current,
                     "partial": partial, "split": split})
    return date, day["calories_kcal"], spent, garmin, grouped_bars(bars)


def render(payload, destination):
    date, consumed, spent, garmin, bars = prepare(payload)
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.pyplot as plt
    from matplotlib.ticker import FuncFormatter, MaxNLocator

    goals = resolve_goals(payload, date)
    goal_height = max(1.6, len(goals) * .85)
    fig, axes = plt.subplots(2 + bool(goals), 1, figsize=(12, 6.4 + (2 + len(goals) * .8 if goals else 0)),
                             gridspec_kw={"height_ratios": [1, 1.65] + ([goal_height] if goals else [])})
    energy, macros = axes[:2]
    fig.subplots_adjust(left=.18, right=.81, top=.86, bottom=.21, hspace=1.05)
    primary = "#417CB5"
    fig.suptitle(f"Resumo de {date}", x=.18, ha="left", weight="medium")
    values = [consumed] + ([] if spent is None else [spent])
    labels = ["Ingestão registrada"] + ([] if spent is None else ["Gasto Garmin"])
    energy.barh(labels, values, color=primary, height=.45)
    energy.invert_yaxis()
    maximum = max(values + [1])
    energy.set_xlim(0, maximum * 1.12)
    for i, value in enumerate(values):
        energy.text(value + maximum * .02, i, f"{fmt(value, 0)} kcal", va="center", clip_on=False)
    balance = "Gasto e saldo indisponíveis" if spent is None else f"Saldo parcial: {'+' if consumed - spent > 0 else '−' if consumed - spent < 0 else ''}{fmt(abs(consumed - spent), 0)} kcal"
    energy.set_title(balance, loc="left", pad=12)
    energy.set_xlabel("kcal")

    maximum = max([b["total"] or 0 for b in bars] + [1])
    macros.set_xlim(0, maximum * 1.12)
    has_split = any(b["split"] for b in bars)
    for i, bar in enumerate(bars):
        total = bar["total"]
        if total is None:
            macros.text(0, i, "Não informado", va="center")
            continue
        left = 0
        for component in bar["components"]:
            value = component["total"]
            if value is None:
                continue
            color = MACRO_COLORS[component["field"]]
            if component["split"]:
                other = max(0, value - component["current"])
                macros.barh(i, other, left=left, height=.5, color=color, alpha=.3)
                macros.barh(i, component["current"], left=left+other, height=.5,
                            color=color, edgecolor="#333333", linewidth=.8)
            else:
                macros.barh(i, value, left=left, height=.5, color=color,
                            hatch="//" if component["partial"] else None)
            left += value
        suffix = " · parcial" if bar["partial"] else ""
        macros.text(total + maximum * .02, i, f"{fmt(total)} g{suffix}", va="center", clip_on=False)
    macros.set_yticks(range(len(bars)), [b["label"] for b in bars])
    macros.invert_yaxis()
    macros.set_xlabel("g")
    macros.set_title("Macros e fibras registrados no dia", loc="left", pad=12)
    handles = lipid_legend()
    if has_split:
        from matplotlib.patches import Patch
        handles += [Patch(facecolor="#808080", alpha=.3, label="Outras refeições do dia"),
                    Patch(facecolor="#808080", edgecolor="#333333", linewidth=.8, label="Nesta refeição")]
    macros.legend(handles=handles, loc="upper left", bbox_to_anchor=(0, -.2),
                  frameon=False, ncol=2, fontsize=8)
    for axis in (energy, macros):
        for side in ("top", "right", "left"):
            axis.spines[side].set_visible(False)
        axis.spines["bottom"].set_color("#B8B8B8")
        axis.tick_params(axis="y", length=0)
        axis.xaxis.set_major_locator(MaxNLocator(nbins=4, min_n_ticks=2))
        axis.xaxis.set_major_formatter(FuncFormatter(lambda x, _: fmt(x, 0)))
    draw_goals(axes[2:], goals, payload["totals"]["nutrients"])
    consult = garmin.get("consulted_at") or "não informada"
    sync = garmin.get("last_sync_at") or "não informada"
    fig.text(.18, .065, f"Consulta Garmin: {consult} · Última sincronização: {sync}", fontsize=9)
    fig.text(.18, .025, "Saldo parcial: depende dos registros e da sincronização com o Garmin Connect.", fontsize=9)
    fig.savefig(destination, dpi=160, bbox_inches="tight", facecolor="white")
    plt.close(fig)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("input", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    try:
        render(json.loads(args.input.read_text()), args.output)
    except (KeyError, ValueError, TypeError, ImportError) as exc:
        parser.exit(1, f"Não foi possível gerar os gráficos: {exc}\n")


if __name__ == "__main__":
    main()
