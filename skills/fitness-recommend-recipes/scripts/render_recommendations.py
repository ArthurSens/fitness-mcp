#!/usr/bin/env python3
"""Render recipe recommendations locally; no MCP writes, credentials or network.

Usage: python render_recommendations.py recommendations.json output-directory
Input: {"date": "YYYY-MM-DD", "totals": <diet totals or null>,
        "garmin": {"date": "YYYY-MM-DD", "calories_kcal": <number or null>,
                   "projected_calories_kcal": <number or null>,
                   "projection_basis": "...", "consulted_at": "...",
                   "last_sync_at": <string or null>},
        "recipes": [{"name": "...", "calculation": <diet_calculate_nutrients result>}]}
Optional goals and weight follow fitness-log-meal/references/goals.md.
Output: day.png and recipe-1.png, recipe-2.png, ... plus charts.md containing
inline image Markdown. The CLI prints that Markdown, ready for the final response.
Each recipe is an independent addition to the SAME recorded day, never cumulative.
Use actual MCP returns in real responses. Missing totals must be null, never fabricated zeros.
Requires Matplotlib on the client only. Reuses the meal renderer's fields, formatting
and numeric validation; both skills must remain in the plugin package.
"""

import argparse
from datetime import date as calendar_date
import importlib.util
import json
from pathlib import Path
import textwrap
from urllib.parse import quote


_path = Path(__file__).resolve().parents[2] / "fitness-log-meal/scripts/render_summary.py"
_spec = importlib.util.spec_from_file_location("fitness_meal_summary", _path)
_shared = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(_shared)
FIELDS, number, fmt = _shared.FIELDS, _shared.number, _shared.fmt
MACRO_COLORS = _shared.MACRO_COLORS
ALL_FIELDS = [("calories_kcal", "Calorias")] + FIELDS
SUPPORTED_PARTIAL_FIELDS = set(dict(FIELDS)) | {
    "calcium_mg", "vitamin_b12_ug", "vitamin_c_mg", "potassium_mg", "iron_mg",
}
BASE, RECIPE, REFERENCE = "#B8C7D3", "#137C83", "#7B8795"
PIE_COLORS = [MACRO_COLORS[field] for field, _ in FIELDS[:4]]


def nutrients(raw, extra=()):
    if raw is None:
        return {field: None for field, _ in ALL_FIELDS + list(extra)}
    if "fat_g" in dict(extra):
        raw = _shared.goal_nutrients(raw)
    out = {}
    for field, _ in ALL_FIELDS + list(extra):
        value = raw.get(field)
        if value is not None and not number(value):
            raise ValueError(f"Nutriente inválido: {field}")
        out[field] = value
    partial = raw.get("partial_nutrients", [])
    if not isinstance(partial, list) or any(
            not isinstance(field, str) or field not in SUPPORTED_PARTIAL_FIELDS | {"fat_g"} for field in partial):
        raise ValueError("partial_nutrients inválido")
    # The server also reports micronutrients. Validate their markers but retain
    # only displayed fields, including nutrients with active goals.
    out["partial_nutrients"] = [field for field in partial if field in dict(FIELDS + list(extra))]
    return out


def combine(day, recipe):
    """Sum known contributions, explicitly preserving incomplete or unknown totals."""
    out = {}
    partial = []
    for field in day.keys() - {"partial_nutrients"}:
        a, b = day.get(field), recipe.get(field)
        out[field] = None if a is None and b is None else sum(v for v in (a, b) if v is not None)
        if a is None or b is None or field in day.get("partial_nutrients", []) or field in recipe.get("partial_nutrients", []):
            partial.append(field)
    out["partial_nutrients"] = partial
    return out


def prepare(payload):
    date = payload["date"]
    if calendar_date.fromisoformat(date).isoformat() != date:
        raise ValueError("date deve ser YYYY-MM-DD")
    goals = _shared.resolve_goals(payload, date)
    extra = [(g["field"], _shared.GOAL_FIELDS[g["field"]][0]) for g in goals if g["field"] not in dict(ALL_FIELDS)]
    totals = payload.get("totals")
    if totals is not None:
        if totals["start_date"] != date or totals["end_date"] != date:
            raise ValueError("Totais devem representar a mesma data local")
        day = nutrients(totals["nutrients"], extra)
    else:
        day = nutrients(None, extra)
    garmin = payload.get("garmin") or {}
    for field in ("calories_kcal", "projected_calories_kcal"):
        value = garmin.get(field)
        if value is not None and (not number(value) or garmin.get("date") != date):
            raise ValueError("Gasto/projeção Garmin inválido ou de outra data")
    projected = garmin.get("projected_calories_kcal")
    spent = garmin.get("calories_kcal")
    if projected is not None:
        if not str(garmin.get("projection_basis") or "").strip():
            raise ValueError("Informe a base da projeção estimada")
        if spent is not None and projected < spent:
            raise ValueError("Projeção de gasto não pode ser menor que o já acumulado")
    recipes = []
    for entry in payload.get("recipes", []):
        if not isinstance(entry["name"], str) or not entry["name"].strip():
            raise ValueError("Nome da receita obrigatório")
        recipe = nutrients(entry["calculation"]["nutrients"], extra)
        if recipe["calories_kcal"] is None:
            raise ValueError("Receita calculada deve informar calorias")
        recipes.append({"name": entry["name"], "nutrients": recipe,
                        "after": combine(day, recipe)})
    return date, day, garmin, recipes


def value_label(data, field):
    value = data.get(field)
    if value is None:
        return "Não informado"
    unit, decimals = ("kcal", 0) if field == "calories_kcal" else ("g", 1)
    suffix = " · parcial" if field in data.get("partial_nutrients", []) else ""
    return f"{fmt(value, decimals)} {unit}{suffix}"


def axis_style(axis, unit, maximum):
    from matplotlib.ticker import FuncFormatter, MaxNLocator
    axis.set_xlim(0, max(maximum, 1) * 1.36)
    axis.set_xlabel(unit, color="#55616D")
    axis.invert_yaxis()
    axis.set_axisbelow(True)
    axis.grid(axis="x", color="#E9EDF1", linewidth=.7)
    for side in ("top", "right", "left"):
        axis.spines[side].set_visible(False)
    axis.spines["bottom"].set_color("#CBD2DA")
    axis.tick_params(axis="y", length=0, pad=10)
    axis.xaxis.set_major_locator(MaxNLocator(nbins=4, min_n_ticks=2))
    axis.xaxis.set_major_formatter(FuncFormatter(lambda x, _: fmt(x, 0)))


def draw_energy(axis, day, garmin, maximum, recipe=None):
    field = "calories_kcal"
    rows = [("Ingestão registrada", day.get(field), BASE, False)]
    if recipe is not None:
        after = recipe["after"]
        rows.append(("Com esta receita", after[field], RECIPE,
                     field in after["partial_nutrients"]))
    rows += [("Gasto Garmin até agora", garmin.get(field), REFERENCE, False),
             ("Gasto estimado ao fim do dia", garmin.get("projected_calories_kcal"), REFERENCE, True)]
    for i, (_, value, color, hatched) in enumerate(rows):
        if value is None:
            axis.text(max(maximum, 1) * .02, i, "Não informado", va="center", color="#65717E")
            continue
        if recipe is not None and i == 1 and day.get(field) is not None:
            axis.barh(i, day[field], color=BASE, height=.48)
            axis.barh(i, recipe["nutrients"][field], left=day[field], color=RECIPE, height=.48)
        else:
            axis.barh(i, value, color=color, height=.48, hatch="//" if hatched else None,
                      alpha=.65 if i == len(rows)-1 else 1)
        suffix = " · parcial" if recipe is not None and i == 1 and hatched else ""
        axis.text(value + max(maximum, 1) * .02, i, f"{fmt(value, 0)} kcal{suffix}", va="center", fontsize=10)
    axis.set_yticks(range(len(rows)), [row[0] for row in rows])
    axis.set_title("Calorias do dia", loc="left", weight="bold", pad=14)
    axis.set_ylim(-.6, len(rows)-.4)
    axis_style(axis, "kcal", maximum)


def draw_pie(axis, day):
    fields = [field for field, _ in FIELDS[:4]]
    values = [day[field] for field in fields]
    complete = all(v is not None for v in values) and not any(f in day.get("partial_nutrients", []) for f in fields)
    axis.set_title("Nutrientes registrados · gramas", loc="left", weight="bold", pad=14)
    if complete and sum(values) > 0:
        # Hide actual zero slices, but keep their explicit zero in the accompanying values.
        positive = [(v, color) for v, color in zip(values, PIE_COLORS) if v > 0]
        axis.pie([v for v, _ in positive], colors=[c for _, c in positive], startangle=90,
                 radius=.92, center=(-.65, 0), wedgeprops={"linewidth": 2, "edgecolor": "white"},
                 autopct=lambda p: f"{fmt(p, 0)}%" if p >= 5 else "",
                 textprops={"fontsize": 10})
    else:
        message = "Dados incompletos\nProporções indisponíveis" if not complete else "Nenhum nutriente\nregistrado"
        axis.text(-.65, 0, message, ha="center", va="center", fontsize=11, color="#65717E")
    for i, group in enumerate(_shared.nutrient_groups(day)):
        y = .7 - i * .48
        color = MACRO_COLORS[group["components"][0]["field"]]
        axis.text(.55, y, group["label"], color=color, fontsize=10, weight="bold")
        value = group["total"]
        label = "Não informado" if value is None else f"{fmt(value)} g" + (" · parcial" if group["partial"] else "")
        axis.text(.55, y-.16, label, fontsize=11)
        if len(group["components"]) > 1:
            parts = ["Sat.: " + value_label(day, "saturated_fat_g"),
                     "Insat.: " + value_label(day, "unsaturated_fat_g")]
            axis.text(.55, y-.31, " / ".join(parts), fontsize=7, color="#65717E")
    axis.set_xlim(-1.8, 2.5)
    axis.set_ylim(-1.15, 1.2)
    axis.set_aspect("equal")
    axis.axis("off")


def draw_macros(axis, day, recipe, maximum):
    groups = _shared.nutrient_groups(recipe["after"])
    for i, group in enumerate(groups):
        left = 0
        missing_day, missing_recipe = False, False
        for component in group["components"]:
            field = component["field"]
            a, b = day.get(field), recipe["nutrients"].get(field)
            color = MACRO_COLORS[field]
            if a is not None:
                axis.barh(i, a, left=left, height=.5, color=color, alpha=.3,
                          hatch="//" if field in day.get("partial_nutrients", []) else None)
                left += a
            if b is not None:
                axis.barh(i, b, left=left, height=.5, color=color, edgecolor="#333333", linewidth=.8,
                          hatch="//" if field in recipe["nutrients"].get("partial_nutrients", []) else None)
                left += b
            missing_day |= a is None and b is not None
            missing_recipe |= a is not None and b is None
        total = group["total"]
        label = "Não informado" if total is None else f"{fmt(total)} g" + (" · parcial" if group["partial"] else "")
        axis.text((total or 0) + max(maximum, 1) * .02, i, label, va="center", fontsize=10)
        if missing_day or missing_recipe:
            message = "Dados incompletos: " + ", ".join(name for name, missing in
                        (("dia", missing_day), ("receita", missing_recipe)) if missing)
            axis.text(0, i+.32, message, va="top", fontsize=8, color="#65717E")
    axis.set_yticks(range(len(groups)), [group["label"] for group in groups])
    axis.set_title("Nutrientes do dia com esta receita", loc="left", weight="bold", pad=14)
    axis.set_ylim(-.6, len(groups)-.4)
    axis_style(axis, "g", maximum)


def render(payload, destination):
    date, day, garmin, recipes = prepare(payload)
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.pyplot as plt
    from matplotlib.patches import Patch

    goals = _shared.resolve_goals(payload, date)
    destination = Path(destination)
    destination.mkdir(parents=True, exist_ok=True)
    # Keep identical scales across alternatives, so separate images remain comparable.
    kcal_max = max([day.get("calories_kcal") or 0, garmin.get("calories_kcal") or 0,
                    garmin.get("projected_calories_kcal") or 0] +
                   [r["after"]["calories_kcal"] for r in recipes] + [1])
    grams_max = max([group["total"] or 0 for r in recipes
                     for group in _shared.nutrient_groups(r["after"])] + [1])
    goal_maxima = {g["field"]: max([day.get(g["field"]) or 0] + [r["after"].get(g["field"]) or 0 for r in recipes]) for g in goals}
    paths = []

    def figure(title):
        goal_height = max(1.6, len(goals) * .85)
        fig, axes = plt.subplots(2 + bool(goals), 1, figsize=(12, 8 + (2 + len(goals) * .8 if goals else 0)), gridspec_kw={"height_ratios": [1, 1.35] + ([goal_height] if goals else [])})
        fig.subplots_adjust(left=.29, right=.93, top=.86, bottom=.22, hspace=.72)
        fig.suptitle(title, x=.05, ha="left", fontsize=17, weight="bold")
        fig.text(.05, .9, f"{date} · somente consumo registrado", fontsize=10, color="#65717E")
        return fig, axes[:2], axes[2:]

    fig, (energy, pie), goal_axes = figure("Seu dia até agora")
    draw_energy(energy, day, garmin, kcal_max)
    draw_pie(pie, day)
    _shared.draw_goals(goal_axes, goals, day, maxima=goal_maxima)
    fig.text(.05, .16, "Pizza: proporção em gramas entre proteínas, carboidratos e lipídios saturados/insaturados; não é % das calorias.", fontsize=9)
    fig.text(.05, .13, "Fibras aparecem separadamente para não somá-las novamente aos carboidratos.", fontsize=9)
    basis = garmin.get("projection_basis") or "Projeção de gasto indisponível."
    fig.text(.05, .085, textwrap.fill(f"Projeção estimada: {basis}", 115), fontsize=9, color="#65717E")
    fig.text(.05, .025, f"Consulta Garmin: {garmin.get('consulted_at') or 'não informada'} · Última sincronização: {garmin.get('last_sync_at') or 'não informada'}", fontsize=8, color="#65717E")
    paths.append(destination / "day.png")
    fig.savefig(paths[-1], dpi=160, facecolor="white")
    plt.close(fig)

    for index, recipe in enumerate(recipes, 1):
        fig, (energy, macros), goal_axes = figure(textwrap.fill(f"Se escolher: {recipe['name']}", 65))
        draw_energy(energy, day, garmin, kcal_max, recipe)
        draw_macros(macros, day, recipe, grams_max)
        _shared.draw_goals(goal_axes, goals, day, recipe["after"], goal_maxima)
        fig.legend(handles=[Patch(facecolor="#808080", alpha=.3, label="Já registrado no dia"),
                            Patch(facecolor="#808080", edgecolor="#333333", linewidth=.8, label="Esta receita")] + _shared.lipid_legend(),
                   loc="lower left", bbox_to_anchor=(.28, .09), frameon=False, ncol=2)
        fig.text(.05, .065, "Simulação independente: consumo registrado + uma porção desta opção. Outras opções não são somadas.", fontsize=9)
        fig.text(.05, .03, "Nenhum consumo foi registrado. Valores parciais somam apenas contribuições conhecidas.", fontsize=9, color="#65717E")
        paths.append(destination / f"recipe-{index}.png")
        fig.savefig(paths[-1], dpi=160, facecolor="white")
        plt.close(fig)
    return paths


def write_display_manifest(paths, recipe_names):
    """Expose generated artifacts as images rather than plain download links."""
    if len(paths) != len(recipe_names) + 1:
        raise ValueError("Quantidade de imagens não corresponde às opções calculadas")
    labels = ["Calorias e nutrientes registrados no dia"] + [
        f"Consumo diário com a opção {index}: {name}"
        for index, name in enumerate(recipe_names, 1)]
    images = []
    for path, label in zip(paths, labels):
        path = Path(path).resolve()
        if not path.is_file():
            raise ValueError(f"Imagem não foi gerada: {path.name}")
        target = path.as_posix()
        if target.startswith("/mnt/data/"):
            target = "sandbox:" + target
        target = quote(target, safe="/:")
        label = label.replace("\\", "\\\\").replace("[", "\\[").replace("]", "\\]")
        label = " ".join(label.splitlines())
        images.append(f"![{label}]({target})")
    manifest = Path(paths[0]).parent / "charts.md"
    manifest.write_text("\n\n".join(images) + "\n")
    return manifest


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("input", type=Path)
    parser.add_argument("output_directory", type=Path)
    args = parser.parse_args()
    try:
        payload = json.loads(args.input.read_text())
        paths = render(payload, args.output_directory)
        manifest = write_display_manifest(paths, [entry["name"] for entry in payload.get("recipes", [])])
        print(manifest.read_text(), end="")
    except (KeyError, ValueError, TypeError, ImportError) as exc:
        parser.exit(1, f"Não foi possível gerar os gráficos: {exc}\n")


if __name__ == "__main__":
    main()
