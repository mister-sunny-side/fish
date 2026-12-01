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

# Running on a phone plugged into this Mac (make ios-device). The phone
# reaches the server at the Mac's local-network address, and the build is
# signed with your Apple team. A free Apple ID's Personal Team works.
#   make ios-device DEVELOPMENT_TEAM=ABCDE12345
# Bundle identifiers are global, so the default adds your team ID to make
# it one nobody else has registered.
DEVELOPMENT_TEAM ?=
FISH_BUNDLE_ID   ?= tech.sunnyside.fish.$(DEVELOPMENT_TEAM)
FISH_LAN_IP       = $(shell ipconfig getifaddr en0 || ipconfig getifaddr en1)
FISH_DEVICE_URL  ?= http://$(FISH_LAN_IP):8080
IOS_DEVICE       ?= $(shell xcrun devicectl list devices --hide-default-columns --columns udid --hide-headers --filter "State == 'connected'" 2>/dev/null | head -1)
IOS_DEVICE_APP   := $(IOS_DERIVED)/Build/Products/Debug-iphoneos/Fish.app

.PHONY: help run dev build test check fmt ios-gen ios-build ios-device ios-open clean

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

ios-device: ios-gen ## Build, install and launch the app on a plugged-in iPhone (needs DEVELOPMENT_TEAM)
	@test -n "$(DEVELOPMENT_TEAM)" || { echo "Set DEVELOPMENT_TEAM to your Apple team ID: make ios-device DEVELOPMENT_TEAM=ABCDE12345"; exit 1; }
	@test -n "$(IOS_DEVICE)" || { echo "No connected iPhone found. Plug it in, unlock it and trust this Mac."; exit 1; }
	@echo "Building for $(IOS_DEVICE), talking to $(FISH_DEVICE_URL)"
	xcodebuild build \
		-project ios/Fish.xcodeproj \
		-scheme Fish \
		-configuration Debug \
		-destination 'id=$(IOS_DEVICE)' \
		-derivedDataPath $(IOS_DERIVED) \
		-allowProvisioningUpdates \
		-quiet \
		CODE_SIGN_STYLE=Automatic \
		DEVELOPMENT_TEAM=$(DEVELOPMENT_TEAM) \
		PRODUCT_BUNDLE_IDENTIFIER=$(FISH_BUNDLE_ID) \
		FISH_BASE_URL=$(FISH_DEVICE_URL)
	xcrun devicectl device install app --device $(IOS_DEVICE) $(IOS_DEVICE_APP)
	xcrun devicectl device process launch --device $(IOS_DEVICE) $(FISH_BUNDLE_ID)

ios-open: ios-gen ## Generate the iOS project and open it in Xcode
	open ios/Fish.xcodeproj

clean: ## Remove build output and the generated Xcode project
	rm -rf bin $(IOS_DERIVED) ios/Fish.xcodeproj ios/Fish/Info.plist
