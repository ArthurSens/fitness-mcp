.PHONY: build test check check-plugin
build:
	go build -trimpath -o bin/fitness-mcp ./cmd/fitness-mcp
test:
	go test -race ./...
check-plugin:
	python3 scripts/check_plugin.py
check: test check-plugin
	go vet ./...
	go build ./...
