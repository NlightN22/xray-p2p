#!/usr/bin/env bash
# Builds one signed apk repository per architecture under <pages>/apk/<arch>/.
# apk packages do not depend on the OpenWrt release, so releases share them.
# Meant for a disposable CI runner: the work directory is left to the runner.
set -euo pipefail

INPUT_DIR=$1
PAGES_DIR=$2
APK_TOOLS_VERSION=${APK_TOOLS_VERSION:-3.0.5}
PUBLIC_KEY="openwrt/repo/xp2p-apk.pem"

shopt -s nullglob
packages=("$INPUT_DIR"/xp2p_*.apk)
if [ ${#packages[@]} -eq 0 ]; then
  echo "No .apk release assets; skipping apk repositories."
  exit 0
fi
if [ -z "${XP2P_APK_KEY:-}" ] || [ ! -f "$PUBLIC_KEY" ]; then
  echo "ERROR: .apk assets exist but XP2P_APK_KEY or $PUBLIC_KEY is missing" >&2
  exit 1
fi

work=$(mktemp -d)
apk_bin=${APK_BIN:-}
if [ -z "$apk_bin" ]; then
  sudo apt-get update
  sudo apt-get install -y meson ninja-build pkg-config libssl-dev zlib1g-dev libzstd-dev
  git clone --depth 1 --branch "v$APK_TOOLS_VERSION" \
    https://gitlab.alpinelinux.org/alpine/apk-tools.git "$work/apk-tools"
  meson setup "$work/apk-tools/build" "$work/apk-tools" \
    -Ddocs=disabled -Dhelp=disabled -Dlua=disabled -Dpython=disabled -Ddefault_library=static
  ninja -C "$work/apk-tools/build"
  apk_bin="$work/apk-tools/build/src/apk"
fi

(umask 077 && printf '%s\n' "$XP2P_APK_KEY" >"$work/key.pem")

name_re='^xp2p_([0-9]+\.[0-9]+\.[0-9]+-r[0-9]+)_(.+)\.apk$'
for package in "${packages[@]}"; do
  [[ $(basename "$package") =~ $name_re ]] || {
    echo "ERROR: unexpected apk asset name $(basename "$package")" >&2
    exit 1
  }
  version=${BASH_REMATCH[1]}
  repo="$PAGES_DIR/apk/${BASH_REMATCH[2]}"
  mkdir -p "$repo"
  # apk fetches <name>-<version>.apk next to the index.
  cp "$package" "$repo/xp2p-$version.apk"
  (cd "$repo" && "$apk_bin" mkndx --allow-untrusted --sign-key "$work/key.pem" \
    --output packages.adb "xp2p-$version.apk")
done
cp "$PUBLIC_KEY" "$PAGES_DIR/xp2p-apk.pem"
