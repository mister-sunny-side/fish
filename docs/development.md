# Development

How to run, change and test Fish day to day. For how the pieces fit together, see [architecture.md](architecture.md).

## Prerequisites

| For | You need |
| --- | --- |
| The server | Go 1.24 or newer |
| The iOS app | A Mac with Xcode 15 or newer, and XcodeGen (`brew install xcodegen`) |

Run `make` on its own to list every task.

## The server

```sh
make dev
```

This starts the server on <http://localhost:8080> in dev mode: templates and CSS are read from disk on every request, so edits to anything under `internal/views/` show on reload. Changes to Go code need a restart.

`make run` does the same using the templates embedded in the binary, as production would.

### Settings

| Flag | Environment | Default | Purpose |
| --- | --- | --- | --- |
| `-addr` | `FISH_ADDR`, or `PORT` for the port alone | `:8080` | Address to listen on |
| `-dev` | `FISH_DEV` (any value) | off | Read templates and CSS from disk on every request |
| `-seed` | | `true` | Start with demo stories. `-seed=false` starts empty |

Dev mode looks for `internal/views` relative to the working directory, so start the server from the repository root.

### Tests

```sh
make test    # the tests, with the race detector
make check   # gofmt, go vet and the tests: what CI runs
```

| Package | What its tests cover |
| --- | --- |
| `internal/store` | Ranking, the in-memory store, validation rules, and that the demo data is valid |
| `internal/server` | Every route through the real templates: pages, redirects, validation errors, Turbo Stream responses and their plain-form fallbacks, the native variant of a page |
| `internal/views` | Template helpers, and that templates parse in dev mode |
| `pathconfig` | That the navigation rules are valid JSON and that `/submit`, and only `/submit`, is a modal |

The server tests make requests with and without Turbo's `Accept` header, and with and without the app's User-Agent. They check the HTML the server sends, not what Turbo does with it in a browser; browser tests are on the roadmap.

### Trying the Turbo and native responses by hand

```sh
# What Turbo receives when you upvote:
curl -i -X POST -H 'Accept: text/vnd.turbo-stream.html' http://localhost:8080/stories/1/upvote

# What a browser without JavaScript receives:
curl -i -X POST http://localhost:8080/stories/1/upvote

# A page as the iOS app sees it:
curl -A 'Hotwire Native iOS; Turbo Native iOS;' http://localhost:8080/
```

## The iOS app

### In the simulator

```sh
make run        # terminal 1: the server
make ios-open   # terminal 2: generate the Xcode project and open it
```

Choose a simulator and press Run. The simulator uses the Mac's network, so `localhost:8080` reaches the server.

The Xcode project is generated from `ios/project.yml` and is not checked in. After changing the spec, or adding or removing Swift files, run `make ios-gen` again. Make project changes in `project.yml`, not in Xcode: edits made in Xcode's project settings are overwritten by the next generation.

In a Debug build, Hotwire Native logs its navigation activity to the Xcode console.

### On a phone

A phone can't reach the Mac's `localhost`, and device builds must be signed. Both are settings in `ios/project.yml`:

1. **Point the app at an address the phone can reach.** Set `FISH_BASE_URL` to the Mac's address on the local network, such as `http://192.168.1.20:8080`, with the server running on the Mac. A deployed server over HTTPS works too. Plain HTTP is allowed for local-network addresses only.

2. **Sign the build.** Change `PRODUCT_BUNDLE_IDENTIFIER` from the placeholder to an identifier you own, and add your `DEVELOPMENT_TEAM` beside it. A free Apple ID is enough to run on your own phone; TestFlight needs the paid developer program.

Then run `make ios-open`, choose the phone as the destination and press Run.

### From the command line

```sh
make ios-build
```

This generates the project and builds for the simulator without code signing, exactly as CI does. The app lands in `ios/build/Build/Products/Debug-iphonesimulator/Fish.app`. To run it in a booted simulator:

```sh
xcrun simctl install booted ios/build/Build/Products/Debug-iphonesimulator/Fish.app
xcrun simctl launch booted tech.sunnyside.fish
```

## Common changes

### Add a page

1. Add `internal/views/templates/<name>.tmpl` defining a `content` block, and add `<name>` to `pageNames` in `internal/views/views.go`.
2. If the page needs data, add a view model struct next to the others in `views.go`.
3. Add a handler in `internal/server/handlers.go` that calls `s.page(...)`, and register its route in `Handler()` in `server.go`.
4. Add a test in `internal/server/server_test.go`.

The page works in the iOS app as soon as the server is restarted. Nothing in `ios/` needs to change.

### Change how a URL is presented in the app

Edit `pathconfig/ios_v1.json`, and update `pathconfig/pathconfig_test.go` to match. The running app picks the change up from the server on its next launch. The supported properties are listed in the [Hotwire Native path configuration reference](https://native.hotwired.dev/reference/path-configuration).

### Update part of a page in place

1. Give the element a stable `id` and move its markup into a partial in `templates/partials.tmpl`, so the page and the stream render it the same way.
2. Add a stream template to `templates/streams.tmpl` that targets that `id`.
3. In the handler, answer with `s.stream(...)` when `acceptsTurboStream(r)` is true and with a redirect otherwise.
4. Test both paths.

### Add a tab to the app

Add a `HotwireTab` in `ios/Fish/Tabs.swift` and include it in `all`. The server already leaves the web header out of pages it renders for the app, so the tab is usually the only change.

## The build pipeline

`.github/workflows/macos.yml` runs `make check`, `make build` and `make ios-build` on a macOS runner for every push to `main` and every pull request. It can also be started by hand from the repository's Actions tab.

Each run keeps two artifacts for 14 days:

- `fish-server-macos`: the server binary.
- `fish-ios-simulator`: the app, zipped. Unzip it and install it with the `xcrun simctl` commands above. It is a simulator build and can't be installed on a phone.

## Troubleshooting

**The app shows an error page or a blank screen.** The server isn't reachable. Check `make run` is running and that `FISH_BASE_URL` matches where it listens.

**The submit form opens as a normal screen instead of a sheet.** The navigation rules didn't load. Check the Xcode console for path configuration messages, and that <http://localhost:8080/configurations/ios_v1.json> returns the rules.

**`make ios-build` says `ios_v1.json` is missing.** The app bundle was built without the navigation rules. Check the `sources` list in `ios/project.yml` still includes `../pathconfig/ios_v1.json`.

**Template edits don't show up.** Use `make dev`, not `make run`, and start it from the repository root.
