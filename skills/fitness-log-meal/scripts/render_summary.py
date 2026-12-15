#!/usr/bin/env python3
"""Render confirmed meal/day data with Matplotlib; never writes to the MCP.

Usage: python render_summary.py summary.json summary.png
Input: {"meal": <meal object or null after deletion>, "totals": <diet totals>,
        "garmin": {"date": "YYYY-MM-DD", "calories_kcal": <number or null>,
                   "consulted_at": "...", "last_sync_at": <string or null>}}
Use only the Garmin total for the same local day. No credentials or network needed.
"""

import argparse
import json
import math
from pathlib import Path


FIELDS = [("protein_g", "Proteínas"), ("carbohydrates_g", "Carboidratos"),
          ("saturated_fat_g", "Lipídios saturados"),
          ("unsaturated_fat_g", "Lipídios insaturados"), ("fiber_g", "Fibras")]


MACRO_COLORS = {
    "protein_g": "#fc426a",
    "carbohydrates_g": "#428cfc",
    "saturated_fat_g": "#fcc442",
    "unsaturated_fat_g": "#b58af2",
    "fiber_g": "#42fc64",
}


def number(value):
    return isinstance(value, (int, float)) and not isinstance(value, bool) and math.isfinite(value) and value >= 0


def fmt(value, decimals=1):
    return f"{value:,.{decimals}f}".replace(",", "_").replace(".", ",").replace("_", ".")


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
        bars.append({"label": label, "total": total, "current": current,
                     "partial": partial, "split": split})
    return date, day["calories_kcal"], spent, garmin, bars


def render(payload, destination):
    date, consumed, spent, garmin, bars = prepare(payload)
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.pyplot as plt
    from matplotlib.ticker import FuncFormatter, MaxNLocator

    fig, (energy, macros) = plt.subplots(2, 1, figsize=(9, 6.4),
                                         gridspec_kw={"height_ratios": [1, 1.65]})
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
    for i, (bar, (field, _)) in enumerate(zip(bars, FIELDS)):
        color = MACRO_COLORS[field]
        total = bar["total"]
        if total is None:
            macros.text(0, i, "Não informado", va="center")
            continue
        if bar["split"]:
            other = max(0, total - bar["current"])
            macros.barh(i, other, height=.5, color=color, alpha=.3)
            macros.barh(i, bar["current"], left=other, height=.5, color=color, edgecolor="#333333", linewidth=.8)
        else:
            macros.barh(i, total, height=.5, color=color, hatch="//" if bar["partial"] else None)
        suffix = " · parcial" if bar["partial"] else ""
        macros.text(total + maximum * .02, i, f"{fmt(total)} g{suffix}", va="center", clip_on=False)
    macros.set_yticks(range(len(bars)), [b["label"] for b in bars])
    macros.invert_yaxis()
    macros.set_xlabel("g")
    macros.set_title("Macros e fibras registrados no dia", loc="left", pad=12)
    if has_split:
        from matplotlib.patches import Patch
        macros.legend(handles=[Patch(facecolor="#808080", alpha=.3, label="Outras refeições do dia"),
                               Patch(facecolor="#808080", edgecolor="#333333", linewidth=.8, label="Nesta refeição")],
                      loc="upper left", bbox_to_anchor=(0, -.3), frameon=False, ncol=2)
    for axis in (energy, macros):
        for side in ("top", "right", "left"):
            axis.spines[side].set_visible(False)
        axis.spines["bottom"].set_color("#B8B8B8")
        axis.tick_params(axis="y", length=0)
        axis.xaxis.set_major_locator(MaxNLocator(nbins=4, min_n_ticks=2))
        axis.xaxis.set_major_formatter(FuncFormatter(lambda x, _: fmt(x, 0)))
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
