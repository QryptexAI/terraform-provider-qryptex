#!/usr/bin/env bash
# Builds and signs a provider release in dist/, in the layout the Terraform Registry expects.
#   scripts/release.sh 0.1.0
# Then upload: gh release create v0.1.0 dist/* --title v0.1.0 --notes "…"
#
# Signing uses the provider's own keyring (GNUPGHOME, default ~/.config/qryptex/tf-gnupg)
# and its passphrase file (GPG_PASSPHRASE_FILE, default ~/.config/qryptex/tf-gpg-passphrase).
set -euo pipefail

VERSION="${1:?usage: scripts/release.sh <version, e.g. 0.1.0>}"
VERSION="${VERSION#v}"
NAME=terraform-provider-qryptex
PLATFORMS="darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64"
export GNUPGHOME="${GNUPGHOME:-$HOME/.config/qryptex/tf-gnupg}"
PASSFILE="${GPG_PASSPHRASE_FILE:-$HOME/.config/qryptex/tf-gpg-passphrase}"

cd "$(dirname "$0")/.."
rm -rf dist build && mkdir -p dist build

for p in $PLATFORMS; do
  os="${p%/*}"; arch="${p#*/}"
  bin="${NAME}_v${VERSION}"; [ "$os" = windows ] && bin="$bin.exe"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" -o "build/$os-$arch/$bin" .
  (cd "build/$os-$arch" && zip -q -X "../../dist/${NAME}_${VERSION}_${os}_${arch}.zip" "$bin")
done

cp terraform-registry-manifest.json "dist/${NAME}_${VERSION}_manifest.json"
(cd dist && shasum -a 256 *.zip *_manifest.json > "${NAME}_${VERSION}_SHA256SUMS")
gpg --batch --yes --pinentry-mode loopback --passphrase-file "$PASSFILE" \
  --detach-sign "dist/${NAME}_${VERSION}_SHA256SUMS"
gpg --verify "dist/${NAME}_${VERSION}_SHA256SUMS.sig" "dist/${NAME}_${VERSION}_SHA256SUMS" 2>/dev/null

rm -rf build
echo "dist/ ready for v${VERSION}:"; ls dist
