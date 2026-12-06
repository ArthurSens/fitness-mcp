#!/usr/bin/env python3
"""Validate local marketplace, skill metadata and referenced MCP tool names."""
import json
from pathlib import Path
import re
import sys

import yaml

ROOT = Path(__file__).resolve().parents[1]
APP_ID = "asdk_app_6b15cad117cc8191a0daf9b045bfac39"
APP_KEY = "dev-6b15cad117cc8191a0daf9b045bfac39"
PLUGIN_ID = "Plugin_f06bfe71bd748191b770b125640847e9"
PACKAGE_NAME = "fitness-mcp"


def require(condition, message):
    if not condition:
        raise ValueError(message)


def check():
    manifest = json.loads((ROOT / "plugin.json").read_text())
    require(manifest.get("$schema") ==
            "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json", "plugin schema")
    require(manifest["name"] == PACKAGE_NAME, "existing Meu Fitness identity changed")
    require(re.fullmatch(r"\d+\.\d+\.\d+", manifest["version"]), "plugin version")
    interface = manifest["extensions"]["com.openai"]["interface"]
    require(0 < len(interface["shortDescription"]) <= 30, "plugin subtitle length")
    marketplace = json.loads((ROOT / ".agents/plugins/marketplace.json").read_text())
    entries = marketplace["plugins"]
    require(bool(entries), "empty marketplace")
    names = set()
    for entry in entries:
        require(entry["name"] not in names, "duplicate marketplace entry")
        names.add(entry["name"])
        source = entry["source"]
        require(source["source"] == "local", "expected local source in initial marketplace")
        require(source["path"].startswith("./"), "source path must start with ./")
        path = (ROOT / source["path"]).resolve()
        require(path.is_relative_to(ROOT), "source outside marketplace")
        package = json.loads((path / "plugin.json").read_text())
        require(package["name"] == entry["name"], "marketplace/plugin identity mismatch")
        require(entry["pluginId"] == PLUGIN_ID, "marketplace must target existing Git-managed package")
        require(entry["policy"]["installation"] == "AVAILABLE", "install policy")
        require(entry["policy"]["authentication"] == "ON_INSTALL", "auth policy")
        require(entry["category"] == interface["category"], "category mismatch")

    openai = manifest["extensions"]["com.openai"]
    require(openai["apps"] == "./.app.json", "missing existing app reference")
    apps = json.loads((ROOT / ".app.json").read_text())["apps"]
    require(apps == {APP_KEY: {"id": APP_ID}}, "existing tunnel app binding changed")
    require(not any((ROOT / name).exists() for name in ("mcp.json", ".mcp.json")),
            "marketplace package must reuse existing app, not start another MCP server")
    require("mcpServers" not in openai, "unexpected inline MCP connection")
    tools = {"connection_status"}
    tools.update("garmin_" + item["name"] for item in
                 json.loads((ROOT / "internal/garmin/assets/tools.json").read_text()))
    tools.update(re.findall(r'(?:read|write)\("(diet_[a-z_]+)"',
                            (ROOT / "internal/diet/tools.go").read_text()))
    skills = sorted((ROOT / "skills").glob("*/SKILL.md"))
    require(bool(skills), "no skills packaged")
    skill_names = set()
    for path in skills:
        content = path.read_text()
        match = re.match(r"\A---\n(.*?)\n---\n(.+)", content, re.S)
        require(match is not None, f"invalid skill frontmatter: {path}")
        header = yaml.safe_load(match[1])
        require(isinstance(header, dict), f"skill metadata must be a map: {path}")
        name = header.get("name")
        require(isinstance(name, str) and name == path.parent.name and
                re.fullmatch(r"[a-z0-9]+(?:-[a-z0-9]+)*", name) and len(name) <= 64,
                f"invalid skill name: {path}")
        require(name not in skill_names, f"duplicate skill: {name}")
        skill_names.add(name)
        description = header.get("description")
        require(isinstance(description, str) and 0 < len(description.strip()) <= 1024,
                f"invalid description: {name}")
        referenced = set(re.findall(r"`((?:garmin_|diet_)[a-z_]+|connection_status)`", match[2]))
        require(referenced <= tools, f"unknown MCP tools in {name}: {sorted(referenced - tools)}")
    print(f"OK: marketplace, plugin {manifest['version']}, {len(skills)} skills and MCP tool references")


if __name__ == "__main__":
    try:
        check()
    except (ValueError, KeyError, TypeError, OSError, yaml.YAMLError) as error:
        sys.exit(f"Plugin validation failed: {error}")
