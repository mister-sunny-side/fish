# Fish: common tasks. Run `make` to list them.
# CI runs these same targets, so a green `make check` and `make ios-build`
# locally means a green pipeline.

.DEFAULT_GOAL := help

BIN         := bin/fish
IOS_DERIVED := ios/build
IOS_APP     := $(IOS_DERIVED)/Build/Products/Debug-iphonesimulator/Fish.app

# Where the iOS app looks for the server. It defaults to ios/Config.xcconfig
# (localhost, for the simulator), or ios/Local.xcconfig if `make ios-device`
# wrote one. Override for a single build:
#   make ios-build FISH_BASE_URL=https://fish.example.com
FISH_BASE_URL ?=

.PHONY: help run dev build test check fmt ios-gen ios-build ios-open ios-device clean

help: ## List the available tasks
	@awk 'BEGIN {FS = ":.*## "} /^[a-z-]+:.*## / {printf "  %-12s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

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
		$(if $(FISH_BASE_URL),FISH_BASE_URL=$(FISH_BASE_URL))
	@test -f $(IOS_APP)/ios_v1.json || { echo "ios_v1.json is missing from $(IOS_APP)"; exit 1; }
	@url="$$(plutil -extract FishBaseURL raw $(IOS_APP)/Info.plist)"; \
	case "$$url" in http://?*|https://?*) ;; *) echo "FishBaseURL in the app is '$$url', not a URL"; exit 1;; esac; \
	echo "Built $(IOS_APP) (server: $$url)"

ios-open: ios-gen ## Generate the iOS project and open it in Xcode
	open ios/Fish.xcodeproj

# The phone to install on: the first connected one, unless IOS_DEVICE is set
# to a UDID. Only looked up when ios-device runs.
IOS_DEVICE     ?= $(shell xcrun devicectl list devices --hide-default-columns --columns udid --hide-headers --filter "State == 'connected'" 2>/dev/null | head -1)
IOS_DEVICE_APP := $(IOS_DERIVED)/Build/Products/Debug-iphoneos/Fish.app

# Builds for the phone itself rather than generic/platform=iOS, so Xcode can
# register it with the team, which a free Apple ID needs in order to sign.
ios-device: ## Set up signing and this Mac's address, then build, install and launch on a plugged-in iPhone
	scripts/ios-device-setup.sh
	@test -n "$(IOS_DEVICE)" || { echo "No connected iPhone found. Plug it in, unlock it and trust this Mac."; exit 1; }
	$(MAKE) ios-gen
	xcodebuild build \
		-project ios/Fish.xcodeproj \
		-scheme Fish \
		-configuration Debug \
		-destination 'id=$(IOS_DEVICE)' \
		-derivedDataPath $(IOS_DERIVED) \
		-allowProvisioningUpdates \
		-quiet
	xcrun devicectl device install app --device $(IOS_DEVICE) $(IOS_DEVICE_APP)
	@bundle_id="$$(plutil -extract CFBundleIdentifier raw $(IOS_DEVICE_APP)/Info.plist)"; \
	xcrun devicectl device process launch --device $(IOS_DEVICE) "$$bundle_id" || { \
		echo; \
		echo "Installed, but the launch was refused. Unlock the phone, and if it says the"; \
		echo "profile is untrusted, trust your Apple ID under Settings > General >"; \
		echo "VPN & Device Management. Then run this again, or tap Fish on the phone."; \
		exit 1; }

clean: ## Remove build output and the generated Xcode project
	rm -rf bin $(IOS_DERIVED) ios/Fish.xcodeproj ios/Fish/Info.plist
	@echo "Kept ios/Local.xcconfig if present; delete it to go back to simulator settings."
