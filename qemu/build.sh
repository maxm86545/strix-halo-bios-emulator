#!/bin/sh
set -eu
cd "$(dirname "$0")"

version=11.2.0
sha256=baae6eac4a6dbeffaff194e23f0fe7f72514480071bb2d0f0e9b70c3b4aaded5
tarball=qemu-$version.tar.xz

[ -f "$tarball" ] || { curl -fL -o "$tarball.part" "https://download.qemu.org/$tarball" && mv "$tarball.part" "$tarball"; }
if command -v sha256sum >/dev/null; then actual=$(sha256sum "$tarball"); else actual=$(shasum -a 256 "$tarball"); fi
[ "${actual%% *}" = "$sha256" ] || { echo "$tarball: wrong checksum ${actual%% *}" >&2; exit 1; }

rm -rf "qemu-$version" build
tar xf "$tarball"
patch -s -p1 -d "qemu-$version" < strix.patch

mkdir build
cd build
"../qemu-$version/configure" --target-list=x86_64-softmmu --without-default-features \
    --enable-tcg --enable-vnc --enable-png --enable-pixman --disable-docs --disable-werror
ninja qemu-system-x86_64
