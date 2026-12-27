#!/usr/bin/env bash
# Packs the programs in dist/ into one archive per platform, with checksums, in
# release/. Usage: scripts/package.sh <version>
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?usage: scripts/package.sh <version>}

mkdir release # fails if it exists, so archives of two versions never mix
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

for program in dist/cruftoff-*; do
  platform=$(basename "$program" .exe)
  platform=${platform#cruftoff-}
  name="cruftoff-$version-$platform"
  mkdir "$work/$name"
  cp README.md LICENSE NOTICE "$work/$name/"
  if [[ $program == *.exe ]]; then
    cp "$program" "$work/$name/cruftoff.exe"
    (cd "$work" && zip -qr "$name.zip" "$name")
    mv "$work/$name.zip" release/
  else
    install -m 755 "$program" "$work/$name/cruftoff"
    tar -czf "release/$name.tar.gz" -C "$work" "$name"
  fi
done
(cd release && shasum -a 256 -- cruftoff-* > SHA256SUMS)
