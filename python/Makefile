# Common development tasks for the OpenSMTP Python SDK.
# Run `make` or `make help` to list targets.

PYTHON ?= python

.PHONY: help install build test typecheck lint format check clean download

help: ## List the available targets
	@echo "OpenSMTP Python SDK - make targets:"
	@echo "  install    Editable install with dev extras"
	@echo "  build      Build the wheel and sdist (python -m build)"
	@echo "  test       Run the test suite (pytest)"
	@echo "  typecheck  Strict type checking (mypy --strict)"
	@echo "  lint       Lint the code (ruff check)"
	@echo "  format     Auto-format the code (ruff format)"
	@echo "  check      Run test, typecheck, and lint together"
	@echo "  clean      Remove build artifacts and caches"
	@echo "  download   Pre-fetch the engine binary into the cache"

install: ## Editable install with dev extras
	$(PYTHON) -m pip install -e ".[dev]"

build: ## Build the wheel and sdist
	$(PYTHON) -m build

test: ## Run the test suite
	$(PYTHON) -m pytest

typecheck: ## Strict type checking
	$(PYTHON) -m mypy

lint: ## Lint the code
	$(PYTHON) -m ruff check .

format: ## Auto-format the code
	$(PYTHON) -m ruff format .

check: test typecheck lint ## Run test, typecheck, and lint together

clean: ## Remove build artifacts and caches
	rm -rf build dist *.egg-info .pytest_cache .mypy_cache .ruff_cache
	find . -type d -name __pycache__ -prune -exec rm -rf {} +

download: ## Pre-fetch the engine binary into the cache
	$(PYTHON) -m opensmtp download
