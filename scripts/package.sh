#!/usr/bin/env bash
# Build one release archive: scripts/package.sh <version> <goos> <goarch>
# goarch "universal" (darwin only) builds amd64 and arm64 and joins them with
# lipo, so it runs on a Mac. The overlay must already be built in
# overlay/dist. Writes dist/spritewright_<version>_<goos>_<goarch>.{tar.gz,zip}.
set -euo pipefail

ver="${1:?version}"
goos="${2:?goos}"
goarch="${3:?goarch}"

if [[ ! -f overlay/dist/index.html ]]; then
  echo "overlay/dist has no index.html: build the overlay first (make overlay)" >&2
  exit 1
fi

name="spritewright_${ver}_${goos}_${goarch}"
out="dist/$name"
rm -rf "$out"
mkdir -p "$out"
bin=spritewright
[[ "$goos" == windows ]] && bin=spritewright.exe
ldflags="-s -w -X main.version=${ver}"

if [[ "$goarch" == universal ]]; then
  [[ "$goos" == darwin ]] || { echo "universal is darwin only" >&2; exit 1; }
  for a in amd64 arm64; do
    GOOS=darwin GOARCH=$a go build -trimpath -ldflags "$ldflags" -o "$out/$bin-$a" .
  done
  lipo -create -output "$out/$bin" "$out/$bin-amd64" "$out/$bin-arm64"
  rm "$out/$bin-amd64" "$out/$bin-arm64"
else
  GOOS=$goos GOARCH=$goarch go build -trimpath -ldflags "$ldflags" -o "$out/$bin" .
fi

# The Castwright plugin manifest, stamped with this version.
sed "s/^version = \".*\"$/version = \"${ver}\"/" castwright/castwright-plugin.toml > "$out/castwright-plugin.toml"
grep -qx "version = \"${ver}\"" "$out/castwright-plugin.toml"

cp -R castwright/schemas "$out/" # its actions' params schemas

cp LICENSE NOTICE README.md "$out/"
mkdir -p "$out/docs/images"
cp docs/*.md "$out/docs/"
cp docs/images/*.png "$out/docs/images/"
[[ "$goos" == linux ]] && cp packaging/linux/spritewright.service "$out/"

cd dist
if [[ "$goos" == windows ]]; then
  rm -f "$name.zip"
  zip -qr "$name.zip" "$name"
else
  tar -czf "$name.tar.gz" "$name"
fi
rm -rf "$name"
echo "dist/$name built"
