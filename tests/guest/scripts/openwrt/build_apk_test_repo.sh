#!/usr/bin/env bash
# Run on the IPK build VM. Builds two releases of the x86_64 apk package and
# signs a repository for each with a throwaway key under build/apk/test-repo.
set -euo pipefail

root=/srv/xray-p2p
release=25.12.7
sdk="$HOME/openwrt-sdk-$release-linux-amd64"
work=$(mktemp -d)
out="$root/build/apk/test-repo"
openssl ecparam -name prime256v1 -genkey -noout -out "$work/key.pem"
mkdir -p "$work/src/openwrt/repo" "$out"
openssl ec -in "$work/key.pem" -pubout -out "$work/src/openwrt/repo/xp2p-apk.pem" 2>/dev/null

for pkg_release in 1 2; do
  mkdir -p "$work/r$pkg_release"
  MAKEFLAGS="PKG_RELEASE=$pkg_release" bash "$root/scripts/build/build_openwrt_ipk.sh" \
    --target linux-amd64 --openwrt-release "$release" --force-build --output-dir "$work/r$pkg_release"
  (cd "$work/src" && XP2P_APK_KEY="$(cat "$work/key.pem")" APK_BIN="$sdk/staging_dir/host/bin/apk" \
    bash "$root/scripts/publish/apk_repository.sh" "$work/r$pkg_release" "$out/r$pkg_release")
done
echo "repositories under $out"
