# Fish: common tasks. Run `make` to list them.
# CI runs these same targets, so a green `make check` and `make ios-build`
# locally means a green pipeline.

.DEFAULT_GOAL := help

BIN         := bin/fish
IOS_DERIVED := ios/build
IOS_APP     := $(IOS_DERIVED)/Build/Products/Debug-iphonesimulator/Fish.app

# Where the iOS app looks for the server. Override for a phone or a deploy:
#   make ios-build FISH_BASE_URL=https://fish.example.com
FISH_BASE_URL ?= http://localhost:8080

.PHONY: help run dev build test check fmt ios-gen ios-build ios-open clean

help: ## List the available tasks
	@awk 'BEGIN {FS = ":.*## "} /^[a-z-]+:.*## / {printf "  %-10s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

run: ## Run the server on http://localhost:8080
	go run ./cmd/fish

dev: ## Run the server, re-reading templates and CSS from disk on every request
	go run ./cmd/fish -dev

build: ## Build the server binary into bin/
	go build -trimpath -o $(BIN) ./cmd/fish

test: ## Run the Go tests
	go test -race ./...

check: ## Check formatting, vet and test (what CI runs for the server)
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then echo "Run 'make fmt'. Unformatted files:"; echo "$$unformatted"; exit 1; fi
	go vet ./...
	go test -race ./...

fmt: ## Format the Go code
	gofmt -w .

ios-gen: ## Generate ios/Fish.xcodeproj from ios/project.yml (needs XcodeGen)
	cd ios && xcodegen generate

ios-build: ios-gen ## Build the iOS app for the simulator (needs Xcode)
	xcodebuild build \
		-project ios/Fish.xcodeproj \
		-scheme Fish \
		-configuration Debug \
		-destination 'generic/platform=iOS Simulator' \
		-derivedDataPath $(IOS_DERIVED) \
		-quiet \
		CODE_SIGNING_ALLOWED=NO \
		FISH_BASE_URL=$(FISH_BASE_URL)
	@test -f $(IOS_APP)/ios_v1.json || { echo "ios_v1.json is missing from $(IOS_APP)"; exit 1; }
	@echo "Built $(IOS_APP)"

ios-open: ios-gen ## Generate the iOS project and open it in Xcode
	open ios/Fish.xcodeproj

clean: ## Remove build output and the generated Xcode project
	rm -rf bin $(IOS_DERIVED) ios/Fish.xcodeproj ios/Fish/Info.plist
