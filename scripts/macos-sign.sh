#!/bin/sh
# Signs a macOS binary with the Developer ID, then has Apple notarize it, so
# that macOS opens it once downloaded. Run by GoReleaser after each macOS build
# (.goreleaser.yaml), on the macOS runner where ci.yml imported the certificate.
# Without MACOS_SIGN_IDENTITY (a local snapshot), it leaves the binary as is.
set -eu

bin=$1
if [ -z "${MACOS_SIGN_IDENTITY:-}" ]; then
	echo "macos-sign: MACOS_SIGN_IDENTITY unset, $bin left unsigned"
	exit 0
fi

codesign --force --options runtime --timestamp --sign "$MACOS_SIGN_IDENTITY" "$bin"
codesign --verify --strict --verbose=2 "$bin"

if [ -z "${MACOS_NOTARY_KEY_PATH:-}" ]; then
	echo "macos-sign: MACOS_NOTARY_KEY_PATH unset, $bin signed but not notarized"
	exit 0
fi

# Apple notarizes an archive; a bare binary cannot be stapled, so macOS checks
# the notarization online the first time it runs the binary.
zip=$(mktemp -d)/$(basename "$bin").zip
ditto -c -k --keepParent "$bin" "$zip"
out=$(xcrun notarytool submit "$zip" \
	--key "$MACOS_NOTARY_KEY_PATH" --key-id "$MACOS_NOTARY_KEY_ID" --issuer "$MACOS_NOTARY_ISSUER_ID" \
	--wait --timeout 20m --output-format json)
echo "$out"
status=$(printf '%s' "$out" | sed -n 's/.*"status":"\([^"]*\)".*/\1/p')
if [ "$status" != "Accepted" ]; then
	id=$(printf '%s' "$out" | sed -n 's/.*"id":"\([^"]*\)".*/\1/p')
	[ -n "$id" ] && xcrun notarytool log "$id" \
		--key "$MACOS_NOTARY_KEY_PATH" --key-id "$MACOS_NOTARY_KEY_ID" --issuer "$MACOS_NOTARY_ISSUER_ID" || true
	echo "macos-sign: notarization of $bin: ${status:-no status}" >&2
	exit 1
fi
