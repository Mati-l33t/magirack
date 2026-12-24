#!/usr/bin/env bash
# Builds the files of a release into release/. Usage: deploy/release.sh [private key]
#
# The version is the one in web/package.json. Without a key the files are not
# signed, so they are only good for tests. To make a key:
#   openssl genpkey -algorithm ed25519 -out magirack-release.pem
# Its public part belongs into internal/update/release.go and deploy/install.sh:
#   openssl pkey -in magirack-release.pem -pubout -outform DER | tail -c 32 | base64
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
key=${1:+$(realpath "$1")}
cd "$root"

if [[ -n $key ]]; then
  public=$(openssl pkey -in "$key" -pubout -outform DER | tail -c 32 | base64)
  grep -qF "publicKey = \"$public\"" internal/update/release.go || { echo "internal/update/release.go has another key: $public" >&2; exit 1; }
  grep -qxF "public_key=\"$public\"" deploy/install.sh || { echo "deploy/install.sh has another key: $public" >&2; exit 1; }
fi

(cd web && npm ci --no-fund --no-audit)
node deploy/licenses.mjs
(cd web && npm run build)
version=$(node -p 'require("./web/package.json").version')

rm -rf release
mkdir release
for machine in amd64 arm64; do
  CGO_ENABLED=0 GOOS=linux GOARCH=$machine go build -trimpath -ldflags='-s -w' -o "release/magirack_${version}_linux_$machine" ./cmd/magirack
done
cp deploy/install.sh deploy/proxmox.sh deploy/magirack.service deploy/magirack-update.service deploy/magirack-update.path release/
cd release
sha256sum -- * > checksums.txt
if [[ -n $key ]]; then
  openssl pkeyutl -sign -rawin -inkey "$key" -in checksums.txt -out checksums.txt.sig
fi
echo "MagiRack $version is in release/. Publish all files with the tag v$version."
