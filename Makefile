GOLANGCI_LINT_VERSION := $(shell cat .golangci-lint-version)
GOLANGCI_LINT := bin/golangci-lint-$(GOLANGCI_LINT_VERSION)/golangci-lint

.PHONY: build test lint install-lint check check-plugin check-charts
build:
	go build -trimpath -o bin/fitness-mcp ./cmd/fitness-mcp
test:
	go test -race ./...
install-lint: $(GOLANGCI_LINT)
$(GOLANGCI_LINT):
	mkdir -p bin
	curl -fsSL https://golangci-lint.run/install.sh -o bin/install-golangci-lint.sh
	sh bin/install-golangci-lint.sh -b $(dir $(GOLANGCI_LINT)) $(GOLANGCI_LINT_VERSION)
	rm bin/install-golangci-lint.sh
lint: install-lint
	$(GOLANGCI_LINT) config verify
	$(GOLANGCI_LINT) run ./...
check-plugin:
	python3 scripts/check_plugin.py
check-charts:
	python3 scripts/test_recipe_charts.py
check: test check-plugin check-charts
	go vet ./...
	go build ./...
