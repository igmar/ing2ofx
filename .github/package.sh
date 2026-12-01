#!/usr/bin/env bash
# Cross-compiles ing2ofx for every released platform and packs each binary
# with the README and LICENSE: .tar.gz for Linux and macOS, .zip for Windows.
# Also writes SHA256SUMS.
#
#   .github/package.sh <version> <output directory>
set -euo pipefail

version=${1:?usage: package.sh <version> <output directory>}
mkdir -p "${2:?usage: package.sh <version> <output directory>}"
out=$(cd "$2" && pwd)

platforms="linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64"

for platform in $platforms; do
	os=${platform%/*}
	arch=${platform#*/}
	name="ing2ofx-$version-$os-$arch"
	stage=$(mktemp -d)
	mkdir "$stage/$name"

	binary=ing2ofx
	if [ "$os" = windows ]; then binary=ing2ofx.exe; fi

	CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "$stage/$name/$binary" .
	cp README.md LICENSE "$stage/$name/"

	if [ "$os" = windows ]; then
		(cd "$stage" && zip -q -r "$out/$name.zip" "$name")
	else
		tar -C "$stage" -czf "$out/$name.tar.gz" "$name"
	fi
	rm -rf "$stage"
	echo "built $name"
done

(cd "$out" && sha256sum ing2ofx-* > SHA256SUMS)
