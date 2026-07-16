# OpenSMTP - Go SDK

.PHONY: help build vet test test-race lint check tidy clean examples

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

build: ## Compile all packages
	go build ./...

vet: ## Run go vet
	go vet ./...

test: ## Run tests
	go test ./...

test-race: ## Run tests with the race detector
	go test -race ./...

lint: vet ## Alias for vet (add golangci-lint here if adopted)

check: vet test-race ## Run vet and race tests

tidy: ## Tidy go.mod / go.sum
	go mod tidy

examples: ## Build every example program
	@for d in examples/*/; do echo "building $$d"; go build -o /dev/null ./$$d || exit 1; done

clean: ## Remove build/test caches
	go clean -cache -testcache ./...
