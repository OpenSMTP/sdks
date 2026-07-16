# OpenSMTP - SDK monorepo
# Fans the common targets out across the Python, Node, and Go SDKs.

.PHONY: help install build test check lint clean \
        python-% node-% go-%

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'
	@echo ""
	@echo "  Per-SDK: make python-<target> | node-<target> | go-<target>"

install: ## Install deps for every SDK
	$(MAKE) -C python install
	$(MAKE) -C node install

build: ## Build every SDK
	$(MAKE) -C python build
	$(MAKE) -C node build
	$(MAKE) -C go build

test: ## Test every SDK
	$(MAKE) -C python test
	$(MAKE) -C node test
	$(MAKE) -C go test

check: ## Run each SDK's full check suite
	$(MAKE) -C python check
	$(MAKE) -C node check
	$(MAKE) -C go check

clean: ## Clean every SDK
	$(MAKE) -C python clean
	$(MAKE) -C node clean
	$(MAKE) -C go clean

# Delegators: `make python-test`, `make node-build`, `make go-check`, ...
python-%: ## Run a target in the Python SDK
	$(MAKE) -C python $*

node-%: ## Run a target in the Node SDK
	$(MAKE) -C node $*

go-%: ## Run a target in the Go SDK
	$(MAKE) -C go $*
