// Package pathconfig holds the Hotwire Native path configuration: the rules
// that tell the native shell how to present each URL (pushed screen, modal
// sheet, and so on).
//
// ios_v1.json is the single source of truth. The Go server embeds it and
// serves it at RemotePath, and the Xcode project bundles the very same file
// into the app. On launch the app applies its bundled copy first, then the
// server's copy, so navigation rules can change with a server deploy instead
// of an App Store release.
//
// The file name carries a version. Change the rules in place while they stay
// compatible with the app builds in the wild; add ios_v2.json when a new app
// version needs rules that older builds must not see.
package pathconfig

import _ "embed"

// RemotePath is the URL path the iOS app fetches its configuration from. It
// must match the path used in ios/Fish/AppDelegate.swift.
const RemotePath = "/configurations/ios_v1.json"

// IOSv1 is the path configuration for the iOS app.
//
//go:embed ios_v1.json
var IOSv1 []byte
