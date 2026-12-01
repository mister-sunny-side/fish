#!/usr/bin/env bash
# Writes ios/Local.xcconfig so the app can be built for and installed on an
# iPhone: it points the app at this Mac's Fish server and sets the signing
# team. Run it through `mise run ios:device`.
#
# Override any detected value with an environment variable:
#   FISH_BASE_URL       server URL the phone should use
#   DEVELOPMENT_TEAM    10-character Apple team ID
#   FISH_BUNDLE_ID      bundle identifier
set -euo pipefail

cd "$(dirname "$0")/.."
out=ios/Local.xcconfig

if [[ "$(uname)" != "Darwin" ]]; then
  echo "Phone builds need a Mac with Xcode." >&2
  exit 1
fi

# Server address: the Mac's Bonjour name, which the phone can reach on the
# same Wi-Fi. App Transport Security allows plain http to .local names.
if [[ -z "${FISH_BASE_URL:-}" ]]; then
  host="$(scutil --get LocalHostName)"
  FISH_BASE_URL="http://${host}.local:${FISH_PORT:-8080}"
fi

# Signing team: read from the first "Apple Development" certificate in the
# keychain, which Xcode creates when you add your Apple ID to it.
if [[ -z "${DEVELOPMENT_TEAM:-}" ]]; then
  cert="$(security find-certificate -c "Apple Development" -p 2>/dev/null || true)"
  if [[ -n "$cert" ]]; then
    DEVELOPMENT_TEAM="$(printf '%s\n' "$cert" | openssl x509 -noout -subject 2>/dev/null |
      sed -nE 's/.*OU ?= ?([A-Z0-9]{10}).*/\1/p' | head -n 1)"
  fi
fi
if [[ -z "${DEVELOPMENT_TEAM:-}" ]]; then
  cat >&2 <<'EOF'
No Apple Development signing certificate found.

1. Open Xcode > Settings > Accounts and add your Apple ID (a free one works).
2. Select it, click Manage Certificates, then + > Apple Development.
3. Run `mise run ios:device` again.

Or set DEVELOPMENT_TEAM=<your 10-character team ID> yourself.
EOF
  exit 1
fi

# Bundle identifier: must be unique to your Apple ID, so add your username.
FISH_BUNDLE_ID="${FISH_BUNDLE_ID:-tech.sunnyside.fish.$(id -un | tr -cd 'a-zA-Z0-9-' | tr 'A-Z' 'a-z')}"

# "//" starts a comment in .xcconfig files, so write "http:/$()/host".
# sed rather than ${var/...}: bash 3.2, the macOS default, keeps the
# backslashes that pattern substitution needs and breaks the URL.
xcconfig_url="$(printf '%s\n' "$FISH_BASE_URL" | sed 's|//|/$()/|')"

cat >"$out" <<EOF
// Written by scripts/ios-device-setup.sh for this Mac. Not checked in.
// Delete it to go back to the simulator defaults in Config.xcconfig.
FISH_BASE_URL = ${xcconfig_url}
DEVELOPMENT_TEAM = ${DEVELOPMENT_TEAM}
PRODUCT_BUNDLE_IDENTIFIER = ${FISH_BUNDLE_ID}
EOF

echo "Wrote $out:"
echo "  server:     $FISH_BASE_URL"
echo "  team:       $DEVELOPMENT_TEAM"
echo "  bundle ID:  $FISH_BUNDLE_ID"
