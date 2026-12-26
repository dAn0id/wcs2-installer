#!/usr/bin/env bash
set -euo pipefail
root=$PWD
deps=$(mktemp -d)
trap 'rm -rf -- "$deps"' EXIT
fetch() {
  git init -q "$deps/$2"
  git -C "$deps/$2" fetch -q --depth=1 "https://github.com/alliedmodders/$1.git" "$3"
  git -C "$deps/$2" checkout -q FETCH_HEAD
}
fetch metamod-source mm 551efc551e811a88370d7d77e9199bc8dbfcde2a
git -C "$deps/mm" submodule update --init --recursive -q
fetch s2sdk hl2sdk-cs2 c31158d444c947c7ba4f3a14a9cf62fed8fa9d88
fetch ambuild ambuild 5b0aa725beef33c9cf6a1b00659a010c3d9120d3
python3 -m pip install --target "$deps/python" -q "$deps/ambuild"
export PYTHONPATH="$deps/python"
export PATH="$deps/python/bin:$PATH"
cp -r "$deps/mm/samples/s2_sample_mm" "$deps/project"
cp native/plugin.cpp native/admin.h "$deps/project/src/"
cp native/plugin-metadata.json "$deps/project/"
cd "$deps/project"
mkdir build && cd build
export CC=$(command -v clang-22 || command -v clang || echo /usr/lib/llvm-22/bin/clang)
export CXX=$(command -v clang++-22 || command -v clang++ || echo /usr/lib/llvm-22/bin/clang++)
"$CC" --version
python3 ../configure.py -s cs2 --targets=x86_64 --enable-optimize --mms_path="$deps/mm" --hl2sdk-root="$deps" --hl2sdk-manifests="$deps/mm/hl2sdk-manifests"
ambuild -j 2
out="$PWD/package/cs2"
bin="$out/addons/wcs2_installer/bin/linuxsteamrt64"
test -s "$bin/wcs2_installer.so"
test -s "$out/addons/metamod/wcs2_installer.vdf"
readelf -Ws "$bin/wcs2_installer.so" | grep 'CreateInterface' > /dev/null
cd "$root"
cp wcs2-setup "$bin/wcs2-setup"
readelf -V "$bin/wcs2_installer.so" | grep -oE 'GLIBC_[.0-9]+' | sort -Vu
strip --strip-unneeded "$bin/wcs2_installer.so"
mkdir -p dist
cd "$out"
python3 -m zipfile -c "$root/dist/wcs2-installer-linux-x64.zip" addons
cd "$root/dist"
sha256sum wcs2-installer-linux-x64.zip > SHA256SUMS.txt
