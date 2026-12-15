#!/usr/bin/env python3
"""Exercise the built stdio MCP in an isolated temporary store; no credentials."""
import json
import os
from pathlib import Path
import queue
import subprocess
import sys
import tempfile
import threading


def main():
    binary = sys.argv[1] if len(sys.argv) > 1 else str(Path(__file__).resolve().parents[1] / "bin/fitness-mcp")
    with tempfile.TemporaryDirectory(prefix="fitness-smoke-") as root:
        env = dict(os.environ, FITNESS_DATA_DIR=root, DIET_DB_PATH=f"{root}/diet.sqlite",
                   GARMIN_TOKEN_FILE=f"{root}/no-session.json", FITNESS_TIMEZONE="America/Sao_Paulo")
        env.pop("DIET_FOODS_FILE", None)
        p = subprocess.Popen([binary], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                             stderr=subprocess.PIPE, text=True, env=env)
        messages = queue.Queue()

        def read():
            for line in p.stdout:
                messages.put(json.loads(line))
            messages.put(None)

        threading.Thread(target=read, daemon=True).start()
        seq = 0

        def call(method, params):
            nonlocal seq
            seq += 1
            p.stdin.write(json.dumps({"jsonrpc": "2.0", "id": seq, "method": method, "params": params}) + "\n")
            p.stdin.flush()
            while True:
                response = messages.get(timeout=30)
                if response is None:
                    raise RuntimeError("MCP exited before replying")
                if response.get("id") == seq:
                    assert "error" not in response, response
                    return response["result"]

        def tool(name, arguments):
            result = call("tools/call", {"name": name, "arguments": arguments})
            assert not result.get("isError"), result
            return json.loads(result["content"][0]["text"])

        try:
            call("initialize", {"protocolVersion": "2025-06-18", "capabilities": {},
                                "clientInfo": {"name": "fitness-smoke", "version": "1"}})
            p.stdin.write(json.dumps({"jsonrpc": "2.0", "method": "notifications/initialized"}) + "\n")
            p.stdin.flush()
            tools = call("tools/list", {})["tools"]
            assert len(tools) == 32, len(tools)
            status = tool("connection_status", {})
            assert status["diet"]["database_ready"]
            assert not status["garmin"]["session_present"]
            equipment_args = {"idempotency_key": "equipment-add", "action": "add",
                              "name": "Air fryer", "description": "5 litros"}
            tool("diet_update_kitchen_equipment", equipment_args)
            assert tool("diet_list_kitchen_equipment", {})["items"][0]["description"] == "5 litros"
            tool("diet_update_kitchen_equipment", {"idempotency_key": "equipment-remove", "action": "remove", "name": "Air fryer"})
            assert tool("diet_update_kitchen_equipment", equipment_args)["replayed"]
            assert tool("diet_list_kitchen_equipment", {})["items"] == []
            readded = tool("diet_update_kitchen_equipment", {"idempotency_key": "equipment-readd", "action": "add", "name": "Air fryer"})
            assert readded["item"]["description"] is None
            assert tool("garmin_search_exercises", {"query": "squat", "limit": 2})["data"]
            foods = tool("diet_search_foods", {"query": "banana prata"})
            food = next(f for f in foods["foods"] if f["id"] == "taco:182")
            # Known calories allow consumption even when lipid classes are unknown.
            assert food["per_100g"]["calories_kcal"] is not None
            assert not food["complete"]
            food_id = food["id"]
            tool("diet_update_inventory", {"idempotency_key": "stock-add", "action": "add", "name": "Banana prata"})
            calculated = tool("diet_calculate_nutrients", {"items": [{"food_id": food_id, "quantity": 100, "unit": "g"}]})
            assert calculated["nutrients"]["calories_kcal"] > 0
            for field in ("saturated_fat_g", "unsaturated_fat_g"):
                assert calculated["nutrients"][field] is None
                assert field in calculated["nutrients"]["partial_nutrients"]
            assert tool("diet_get_consumption_totals", {"start_date": "2026-12-01", "end_date": "2026-12-01"})["meal_count"] == 0
            meal = tool("diet_record_meal", {"idempotency_key": "smoke-meal", "occurred_at": "2026-12-01T12:00:00-03:00",
                                             "items": [{"food_id": food_id, "grams": 100}]})
            assert meal["meal"]["nutrients"]["calories_kcal"] > 0
            assert meal["meal"]["nutrients"] == calculated["nutrients"]
            assert len(tool("diet_list_inventory", {})["items"]) == 1
            tool("diet_update_inventory", {"idempotency_key": "stock-remove", "action": "remove", "name": "Banana prata"})
            tool("diet_update_inventory", {"idempotency_key": "stock-add", "action": "add", "name": "Banana prata"})
            assert tool("diet_list_inventory", {})["items"] == []
            print("OK: stdio MCP, 32 tools, food/equipment inventories, read-only calculation, diet write/read and exercise catalog; no Garmin account used")
        finally:
            p.stdin.close()
            try:
                p.wait(timeout=5)
            except subprocess.TimeoutExpired:
                p.kill()
                p.wait()


if __name__ == "__main__":
    main()
