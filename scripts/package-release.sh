#!/usr/bin/env bash
set -euo pipefail

tag=${RELEASE_TAG:?Set RELEASE_TAG to an existing release tag}
if [[ ! $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  printf 'Invalid release tag: %s\n' "$tag" >&2
  exit 1
fi

staging=$(mktemp -d)
trap 'rm -rf -- "$staging"' EXIT
mkdir -p release-assets "$staging/linux" "$staging/windows"
cli_version="-X github.com/DELMEERs/hattical/internal/cli.Version=${tag#v}"

GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "$cli_version" -o "$staging/linux/hat" ./cmd/hat
GOOS=linux GOARCH=amd64 CGO_ENABLED=1 go build -trimpath -tags desktop,production,webkit2_41 -o "$staging/linux/hattical" ./cmd/hattical
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "$cli_version" -o "$staging/windows/hat.exe" ./cmd/hat
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -tags desktop,production -ldflags '-H windowsgui' -o "$staging/windows/hattical.exe" ./cmd/hattical

test "$("$staging/linux/hat" version)" = "hattical ${tag#v}"
for platform in linux windows; do
  cp LICENSE THIRD_PARTY_NOTICES.md "$staging/$platform/"
  cp -r licenses "$staging/$platform/"
done

release_dir=$PWD/release-assets
tar -C "$staging/linux" -czf "$release_dir/hattical-$tag-linux-amd64.tar.gz" .
(cd "$staging/windows" && zip -qr "$release_dir/hattical-$tag-windows-amd64.zip" .)
(cd "$release_dir" && sha256sum "hattical-$tag-linux-amd64.tar.gz" "hattical-$tag-windows-amd64.zip" > SHA256SUMS)
