# OpenSMTP - Node/TypeScript SDK

.PHONY: help install build typecheck lint test test-watch check clean download

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-12s\033[0m %s\n", $$1, $$2}'

install: ## Install dependencies
	npm install

build: ## Build ESM + CJS + type declarations
	npm run build

typecheck: ## Type-check without emitting
	npm run typecheck

lint: ## Lint the source
	npm run lint

test: ## Run the test suite once
	npm run test

test-watch: ## Run tests in watch mode
	npm run test:watch

check: typecheck lint test ## Run all checks

clean: ## Remove build output and caches
	rm -rf dist node_modules/.cache node_modules/.vite

download: ## Pre-fetch the engine binary
	node ./bin/opensmtp.mjs download
