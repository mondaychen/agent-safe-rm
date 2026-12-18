#!/bin/sh
# Builds the release archives into dist/.
#
#   sh scripts/build-release.sh v0.1.0
#
# The result is one archive for each platform, and checksums.txt. The
# archive names do not contain the version, thus the address
# .../releases/latest/download/<name> always gives the newest release.
set -eu

version=${1:?usage: build-release.sh VERSION}
cd "$(dirname "$0")/.."

mkdir -p dist
find dist -mindepth 1 -delete

for platform in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64; do
	os=${platform%/*}
	arch=${platform#*/}
	stage="dist/stage_${os}_${arch}"
	mkdir -p "$stage"
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath \
		-ldflags "-s -w -X main.version=$version" \
		-o "$stage/agent-safe-rm" .
	cp README.md "$stage/"
	tar -czf "dist/agent-safe-rm_${os}_${arch}.tar.gz" -C "$stage" agent-safe-rm README.md
	find "$stage" -delete
	echo "built dist/agent-safe-rm_${os}_${arch}.tar.gz"
done

cd dist
if command -v sha256sum >/dev/null 2>&1; then
	sha256sum agent-safe-rm_*.tar.gz >checksums.txt
else
	shasum -a 256 agent-safe-rm_*.tar.gz >checksums.txt
fi
echo "built dist/checksums.txt"
