# Architecture

Fish is a server-rendered web app with a thin native shell. This document explains how the pieces fit, where each responsibility lives, and why it was built this way.

- [The idea](#the-idea)
- [Overview](#overview)
- [The server](#the-server)
- [How Turbo is used](#how-turbo-is-used)
- [The iOS shell](#the-ios-shell)
- [Build pipeline](#build-pipeline)
- [Decisions](#decisions)
- [Roadmap](#roadmap)

## The idea

The Go server returns complete HTML pages. That is the whole application: routing, data, validation and UI all live there.

Two clients show those pages:

- **A browser.** Turbo, a small JavaScript library loaded by every page, intercepts link clicks and form posts, fetches the next page in the background and swaps it in. It feels like a single-page app, but there is no client-side state and no API.
- **The iOS app.** Hotwire Native puts the same pages in a web view inside real native navigation. A link tap becomes a native screen push with the system back gesture; some URLs open as modal sheets.

Because the app shows whatever the server sends, new screens and most changes ship by deploying the server. The app needs a new release only when its native side changes.

## Overview

```mermaid
flowchart LR
    subgraph clients["Clients"]
        browser["Browser<br/>Turbo in the page"]
        subgraph app["iOS app"]
            shell["Hotwire Native shell<br/>tabs, navigation, modals"]
            webview["Web view<br/>Turbo in the page"]
            shell --- webview
        end
    end

    subgraph srv["Go server (cmd/fish)"]
        handlers["internal/server<br/>routes and handlers"]
        views["internal/views<br/>templates and CSS"]
        store["internal/store<br/>Store interface, in-memory"]
        rules["pathconfig<br/>ios_v1.json"]
        handlers --> views
        handlers --> store
        handlers --> rules
    end

    browser -- "HTML pages, Turbo Streams" --> handlers
    webview -- "HTML pages, Turbo Streams" --> handlers
    shell -. "navigation rules (JSON)" .-> handlers
```

The same handlers and templates serve both clients. The only thing the app fetches that a browser doesn't is the navigation rules file.

## The server

### Packages

| Package | Responsibility | Depends on |
| --- | --- | --- |
| `cmd/fish` | Flags, wiring, HTTP server lifecycle | everything below |
| `internal/server` | Routes, handlers, middleware. Decides *what* to respond with | `views`, `store`, `pathconfig` |
| `internal/views` | Templates, static files, rendering. Decides *how* a response looks | `store` (types only) |
| `internal/store` | Domain types, validation, the `Store` interface, the in-memory store | nothing |
| `pathconfig` | The navigation rules file, embedded | nothing |

Dependencies point one way: handlers know about views and the store, and neither of those knows about HTTP handlers. The server uses only the Go standard library.

### Routes

| Method and path | What it does | Response |
| --- | --- | --- |
| `GET /` | Top stories, ranked | Page |
| `GET /newest` | Newest stories | Page |
| `GET /stories/{id}` | A story and its comments | Page |
| `GET /submit` | The submit form | Page |
| `POST /stories` | Create a story | `303` to the story, or `422` with the form and its errors |
| `POST /stories/{id}/upvote` | Add a point | Turbo Stream, or `303` to the story |
| `POST /stories/{id}/comments` | Add a comment | Turbo Stream, or `303` to the comment; `422` if invalid |
| `GET /configurations/ios_v1.json` | Navigation rules for the iOS app | JSON |
| `GET /static/...` | CSS | File |
| `GET /healthz` | Liveness check | `ok` |

Routing uses the standard library's `http.ServeMux` method-and-wildcard patterns. Anything unmatched gets an HTML 404 page.

### Rendering

`internal/views` is the only package that touches templates. It has two entry points:

- `Renderer.Page` renders a page template inside the shared layout.
- `Renderer.Stream` renders a Turbo Stream fragment.

Both render into a buffer first, so a template error produces a clean 500 instead of half a page.

Pages and streams share partials (`templates/partials.tmpl`). A story's score, for instance, is one partial used by the list page, the story page and the upvote stream, so the three can't drift apart. Anything a stream may replace has a stable DOM id derived from the record, such as `story_7_score`.

Templates and CSS are embedded in the binary, which makes the server a single file to deploy. With `-dev` they are read from disk on every request instead, so edits show on reload without a rebuild.

### Data

`store.Store` is the interface handlers depend on. `store.Memory` is the one implementation: maps behind a mutex, lost on exit. A database-backed store can replace it without touching handlers or templates.

A few details worth knowing:

- **Ranking.** The front page uses the classic Hacker News formula, `(points - 1) / (age in hours + 2)^1.8`, so stories sink as they age.
- **IDs.** Stories and comments share one ID sequence, like Hacker News items.
- **Validation.** Input types (`NewStory`, `NewComment`) have `Normalize` and `Validate` methods. `Validate` returns a map of field name to message, which the form templates show next to each field. Validation lives with the domain types so any future entry point gets the same rules.

## How Turbo is used

Turbo has three parts. Fish uses two of them.

### Turbo Drive: navigation

Drive needs no code. Loading Turbo in the layout is enough for links and form posts to become background fetches. It does expect two things of the server, and the handlers follow both:

- After a successful form post, **redirect with `303 See Other`**.
- When a posted form is invalid, re-render it with a **`4xx` status** (Fish uses `422`). Turbo does not render a `200` response to a form post, so the errors would never appear.

### Turbo Streams: in-place updates

A stream response is a list of small instructions: replace this element, append to that one. Fish uses them for the two actions where reloading the page would be clumsy.

Turbo adds `text/vnd.turbo-stream.html` to the `Accept` header of form posts it makes. The handlers check for it (`acceptsTurboStream`) and choose the response:

```mermaid
sequenceDiagram
    participant P as Page (Turbo)
    participant S as Go server

    P->>S: POST /stories/7/upvote<br/>Accept: text/vnd.turbo-stream.html, text/html
    S->>S: store.Upvote(7)
    S-->>P: 200 text/vnd.turbo-stream.html<br/>replace #story_7_score
    Note over P: Only the score changes.<br/>Scroll position and form input are untouched.
```

| Action | Stream actions |
| --- | --- |
| Upvote | Replace the story's score |
| Add a comment | Append the comment, update the comment count, swap in a fresh form, remove the "no comments yet" note |
| Add an invalid comment | Replace the form with one showing the error (status `422`) |

### Without JavaScript

The upvote arrow and the comment box are plain HTML forms. A client that doesn't ask for a stream gets a redirect instead, and the page reloads with the change. The tests cover both paths for each action.

### Turbo Frames

Not used yet. Frames scope navigation to one region of a page; inline reply forms for threaded comments are the likely first use.

## The iOS shell

The app in `ios/` is four Swift files. It contains no screens of its own.

### Who owns what

| The shell (Swift) | The server (HTML) |
| --- | --- |
| Tab bar: Top and New | Everything inside each screen |
| Navigation stack, back button, swipe back | Page titles, which the shell shows in its navigation bar |
| Presenting modals and dismissing them | Which URLs are modals (the navigation rules) |
| Opening links to other sites in an in-app Safari view | Forms, validation, redirects |

`SceneDelegate.swift` creates a `HotwireTabBarController` and gives it the tabs from `Tabs.swift`. Each tab has its own navigator: a native navigation stack whose screens are web views.

### Telling the app apart from a browser

Hotwire Native appends `Hotwire Native iOS; Turbo Native iOS;` to the web view's User-Agent. The server checks for that (`isNative`) and passes a `Native` flag to the layout, which changes four things:

- The web header (brand and navigation links) is left out. The app's tab bar and navigation bar replace it.
- `<title>` is the bare screen name ("Top" rather than "Top · Fish"), because the app shows it in the navigation bar.
- `<body>` gets a `native` class for CSS tweaks.
- The story lists gain a "Submit a story" button, since the header link that normally leads there is gone.

Responses carry `Vary: User-Agent` so a cache can't hand the wrong variant to the wrong client.

Pages rendered for the app still load Turbo. Hotwire Native drives the web view through Turbo's JavaScript, so it is required there, not optional.

### Navigation rules (path configuration)

How a URL is presented is data, not Swift code. `pathconfig/ios_v1.json` is a list of rules matching URL paths to presentation properties:

```json
{
  "patterns": ["/submit$"],
  "properties": { "context": "modal", "pull_to_refresh_enabled": false }
}
```

That one file is used twice:

- The Go server embeds it and serves it at `/configurations/ios_v1.json`.
- The Xcode project bundles the very same file into the app.

On launch the app applies its bundled copy straight away, so the first launch works offline. It then fetches the server's copy, applies it and caches it for next time. Presenting a new section as a modal is therefore a server deploy, not an app release.

The file name is versioned. Edit `ios_v1.json` in place while the rules stay compatible with the app builds people have installed; add `ios_v2.json` when a new app version needs rules that older builds must not see.

Here is the submit flow in the app, which shows the rules, a form post and a redirect working together:

```mermaid
sequenceDiagram
    actor U as Person
    participant A as iOS shell
    participant S as Go server

    U->>A: Taps "Submit a story"
    Note over A: /submit matches a rule<br/>with context "modal"
    A->>S: GET /submit
    S-->>A: Form page
    Note over A: Presented as a modal sheet
    U->>A: Fills in the form, taps Submit
    A->>S: POST /stories
    alt Input is invalid
        S-->>A: 422, the form with errors
        Note over A: Sheet stays open and shows the errors
    else Input is valid
        S-->>A: 303 to /stories/15
        Note over A: /stories/15 is not a modal path,<br/>so the sheet is dismissed and<br/>the story is pushed on the stack below
    end
```

No Swift code describes this flow. It falls out of one JSON rule and standard HTTP redirects.

### Configuration

The server's address is the `FISH_BASE_URL` build setting. `ios/Config.xcconfig` sets it to `http://localhost:8080` for the simulator, and an optional, uncommitted `ios/Local.xcconfig` written by `mise run ios:device` overrides it with the Mac's local address for phone builds, along with the signing team. It lands in Info.plist and `AppConfig.swift` reads it at launch. App Transport Security is relaxed for local-network hosts only, so development can use plain HTTP while anything else must be HTTPS.

### Project generation

`ios/project.yml` is an [XcodeGen](https://github.com/yonaskolb/XcodeGen) spec. The `.xcodeproj` and `Info.plist` are generated from it and are not checked in. See [Decisions](#decisions) for why.

## Build pipeline

`.github/workflows/macos.yml` has two jobs, both on GitHub-hosted macOS runners:

```mermaid
flowchart LR
    push["Push to main<br/>or pull request"] --> server
    push --> ios

    subgraph server["Job: Go server"]
        direction TB
        tools["mise install<br/>from mise.toml"] --> check["mise run check<br/>gofmt, vet, tests with -race"] --> build["mise run build"] --> bin["Artifact:<br/>fish-server-macos"]
    end

    subgraph ios["Job: iOS app"]
        direction TB
        itools["mise install<br/>from mise.toml"] --> gen["xcodegen generate"] --> xcb["xcodebuild<br/>simulator, unsigned"] --> verify["Check ios_v1.json<br/>is in the bundle"] --> appzip["Artifact:<br/>fish-ios-simulator"]
    end
```

Both jobs install their tools from `mise.toml` and run mise tasks, so the pipeline and a developer's machine use the same tool versions and run identical commands.

Two notes on runners:

- Standard GitHub-hosted runners, macOS included, are free for public repositories.
- A self-hosted runner should not be attached to a public repository. A pull request from a fork could run its code on that machine.

The pipeline stops at a simulator build. Signed device builds and TestFlight uploads need an Apple Developer account and signing secrets, and are on the roadmap.

## Decisions

Each choice below is recorded with what would change it.

**`html/template` rather than templ.** The standard library's templates need no code generation step and no dependency, and they escape output by context. [templ](https://templ.guide) offers type-checked components and is a reasonable next step once the views grow. All template code sits behind `internal/views`, so switching is contained to that package.

**In-memory store.** It keeps the scaffold free of setup and makes tests fast and deterministic. It is plainly not for production: data is lost on restart. SQLite is the natural first database, behind the existing `Store` interface.

**Turbo from a CDN, pinned to an exact version.** This avoids a JavaScript build step. The cost is a third-party request on first load, which matters more inside the app than in a browser. Vendoring the file under `internal/views/static/` removes it; `views.Options.TurboSrc` already lets the layout point elsewhere.

**No accounts, so no CSRF protection yet.** With no sessions there is nothing for a forged request to abuse beyond what anyone can already post. The two must arrive together: add CSRF protection in the same change that adds sign-in.

**XcodeGen rather than a checked-in Xcode project.** A `.xcodeproj` is a large generated file that produces noisy diffs and merge conflicts. The spec is short, readable and reviewable. The price is one more tool to install.

**One navigation rules file for both sides.** Bundling and serving the same file means the app and server cannot disagree about navigation, and CI fails the build if the file is missing from the app bundle.

**Detecting the app by User-Agent.** This is the convention across the Hotwire ecosystem and needs nothing extra from the app. It is a rendering hint only and must never be used for authorization, since any client can send any User-Agent.

**Two tabs, no bridge components.** The shell does the least that feels native. Bridge components, which let a page drive native controls such as a navigation bar button, are the next step when a screen needs one.

## Roadmap

Roughly in order:

1. Persistence with SQLite behind `Store`.
2. Accounts and sessions, with CSRF protection and one vote per person.
3. Threaded comments, with inline reply forms in Turbo Frames.
4. Pagination on the story lists.
5. Vendor Turbo, then add a Content Security Policy.
6. Live updates: push new comments to open pages with Turbo Streams over server-sent events.
7. A bridge component: a native "Submit" button in the navigation bar.
8. Signed device builds and TestFlight uploads from CI.
9. Browser tests (Playwright) for the Turbo behaviour, and simulator tests for the shell.
10. An Android shell.
