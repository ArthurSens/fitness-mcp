.PHONY: build test check check-plugin check-charts
build:
	go build -trimpath -o bin/fitness-mcp ./cmd/fitness-mcp
test:
	go test -race ./...
check-plugin:
	python3 scripts/check_plugin.py
check-charts:
	python3 scripts/test_recipe_charts.py
check: test check-plugin check-charts
	go vet ./...
	go build ./...
