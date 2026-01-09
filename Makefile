.PHONY: help build clean install-deps install

# Variables
BINARY_NAME=nzbup
GO=go

help: ## Show this help message
	@echo 'Usage: make [target]'
	@echo ''
	@echo 'Available targets:'
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z_-]+:.*?## / {printf "  %-20s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

install-deps: ## Install Go dependencies
	$(GO) mod download
	$(GO) mod tidy

build: ## Build the application
	$(GO) build -o $(BINARY_NAME) .

clean: ## Clean build artifacts
	@rm -f $(BINARY_NAME)
	@echo "Cleaned build artifacts"

install: build ## Build and install the binary
	@mkdir -p $(HOME)/.local/bin
	@cp $(BINARY_NAME) $(HOME)/.local/bin/
	@echo "Installed $(BINARY_NAME) to $(HOME)/.local/bin/"
	@echo "Make sure $(HOME)/.local/bin is in your PATH"
