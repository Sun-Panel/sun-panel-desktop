#!/usr/bin/env bash
set -euo pipefail

dest=$1
arch=$2
case "$arch" in
  amd64) runtime_arch=x86_64; runtime_sha=2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d ;;
  arm64) runtime_arch=aarch64; runtime_sha=00cbdfcf917cc6c0ff6d3347d59e0ca1f7f45a6df1a428a0d6d8a78664d87444 ;;
  *) exit 2 ;;
esac

case "$(uname -m)" in
  x86_64) host_arch=x86_64; tool_sha=ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0 ;;
  aarch64) host_arch=aarch64; tool_sha=f0837e7448a0c1e4e650a93bb3e85802546e60654ef287576f46c71c126a9158 ;;
  *) exit 2 ;;
esac

# The tool runs on the build host. The embedded runtime matches the target.
mkdir -p "$dest"
cd "$dest"

fetch() {
  local url=$1 name=$2 checksum=$3
  if [[ -f $name ]] && printf '%s  %s\n' "$checksum" "$name" | sha256sum -c >/dev/null 2>&1; then
    return
  fi
  curl --fail --silent --show-error --location --retry 3 --connect-timeout 15 --max-time 180 \
    "$url" -o "$name.download"
  printf '%s  %s\n' "$checksum" "$name.download" | sha256sum -c
  mv "$name.download" "$name"
}

fetch "https://github.com/AppImage/appimagetool/releases/download/1.9.1/appimagetool-$host_arch.AppImage" \
  appimagetool "$tool_sha"
fetch "https://github.com/AppImage/type2-runtime/releases/download/20251108/runtime-$runtime_arch" \
  runtime "$runtime_sha"
chmod +x appimagetool
