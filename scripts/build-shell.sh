#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

if [[ $# != 3 || ! $1 =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "Usage: $0 <vX.Y.Z> <windows|darwin|linux> <amd64|arm64>" >&2
  exit 2
fi
version=$1
os=$2
arch=$3
case "$os/$arch" in
  windows/amd64|windows/arm64|darwin/amd64|darwin/arm64|linux/amd64|linux/arm64) ;;
  *) exit 2 ;;
esac
flags="-X main.desktopVersion=$version"
name="sun-panel-desktop_${version}_${os}_${arch}"
if [[ $os == windows ]]; then
  flags="$flags -H=windowsgui"
  name="$name.exe"
fi
mkdir -p dist/shell
CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -mod=readonly -trimpath -ldflags "$flags" -o "dist/shell/$name" .
(cd dist/shell && shasum -a 256 "$name" > "$name.sha256")
