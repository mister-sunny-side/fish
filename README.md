# Fish

A small Hacker News clone, built to try out one stack end to end:

- a **Go** server that renders HTML with the standard library's `html/template`
- **Turbo** in the page, for fast navigation and in-place updates
- a **Hotwire Native** iOS app that wraps the same pages in native tabs, navigation and modals

The server is the product. The iOS app is a thin shell around it, so most changes ship with a server deploy.

This is a scaffold: enough to run, read and build on. See [Status](#status) for what it doesn't do yet.

## Set up

The tools are pinned in [`mise.toml`](mise.toml). With [mise](https://mise.jdx.dev) installed:

```sh
mise install   # Go, plus XcodeGen on macOS
mise tasks     # list the tasks
```

Xcode isn't managed by mise; install it from the App Store. Without mise, install Go 1.24 or newer (and XcodeGen for the app) yourself and use the matching `make` targets: every mise task runs one.

## Run the server

```sh
mise run dev     # http://localhost:8080, re-reading templates and CSS on every request
mise run run     # same, using the templates embedded in the binary
mise run check   # gofmt, go vet and the tests
```

The server starts with a few demo stories. Data lives in memory and is gone when the process stops.

## Run the iOS app

Needs a Mac with Xcode 15 or newer, plus `mise install` for [XcodeGen](https://github.com/yonaskolb/XcodeGen).

```sh
mise run dev        # in one terminal: the app needs the server
mise run ios:open   # in another: generates the Xcode project and opens it
```

Pick a simulator in Xcode and press Run. The simulator shares the Mac's network, so the app finds the server at `localhost:8080`.

To build from the command line, or to point the app at a different server:

```sh
mise run ios:build
FISH_BASE_URL=https://fish.example.com mise run ios:build
```

To run on your iPhone, add your Apple ID in Xcode once, then plug it in and `mise run ios:device` sets up signing and the server address, and builds, installs and launches the app. [docs/development.md](docs/development.md#on-a-phone) has the details.

## What's in the repo

| Path | What it is |
| --- | --- |
| `cmd/fish/` | The server's entry point: flags, HTTP server, shutdown |
| `internal/server/` | Routes, handlers and middleware |
| `internal/views/` | Templates, CSS and the code that renders them |
| `internal/store/` | Stories and comments: types, validation, the `Store` interface and an in-memory implementation |
| `pathconfig/` | The navigation rules shared by the server and the iOS app |
| `ios/` | The Hotwire Native shell: four Swift files and an XcodeGen spec |
| `docs/` | [Architecture](docs/architecture.md) and [development](docs/development.md) notes |
| `mise.toml` | Pinned tool versions and tasks |
| `Makefile` | The commands the tasks run |
| `.github/workflows/macos.yml` | Builds the server and the iOS app on a macOS runner |

## How it works

Every screen is an ordinary HTML page from the Go server.

In a browser, Turbo Drive intercepts links and form posts and swaps in the new page without a full reload. Upvotes and new comments go a step further: the server answers those form posts with a Turbo Stream that changes only the affected part of the page.

In the iOS app, Hotwire Native shows the same pages in a web view inside native navigation. Tapping a link pushes a native screen, and the submit form opens as a modal sheet because a rule in `pathconfig/ios_v1.json` says so. The server spots the app by its User-Agent and leaves out the web header, since the app has its own tab bar and title bar.

Everything also works without JavaScript: the forms fall back to plain posts and redirects.

[docs/architecture.md](docs/architecture.md) has the details and the reasoning behind each choice.

## Build pipeline

[`.github/workflows/macos.yml`](.github/workflows/macos.yml) runs on every push to `main` and on pull requests, on a GitHub-hosted macOS runner:

- **Go server**: formatting, `go vet`, tests with the race detector, then a build. Uploads the binary.
- **iOS app**: generates the Xcode project, builds for the simulator without code signing, and checks the navigation rules are in the app bundle. Uploads the `.app` as a zip.

Both jobs install the tools from `mise.toml` and run the same tasks, so `mise run check` and `mise run ios:build` reproduce them locally.

## Status

Working: top and new story lists, story pages, submitting, upvoting, commenting, and the iOS shell with two tabs and a modal submit form.

Not yet:

- **Persistence.** The store is in memory. The `Store` interface is the seam for a database.
- **Accounts.** Names are free text, anyone can upvote any number of times, and forms have no CSRF protection. These belong together with sign-in.
- **Threaded comments and pagination.**
- **Vendored Turbo.** Pages load a pinned Turbo build from a CDN.
- **Device builds.** The pipeline builds for the simulator only; signing and TestFlight are not set up.
- **Android.**
- **A license.** None has been chosen yet.
