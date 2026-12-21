#!/usr/bin/env bash
# Builds one signed apk repository per architecture under <pages>/apk/<arch>/.
# apk packages do not depend on the OpenWrt release, so releases share them.
# Meant for a disposable CI runner: the work directory is left to the runner.
set -euo pipefail

INPUT_DIR=$1
PAGES_DIR=$2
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

apk_bin=${APK_BIN:?set APK_BIN to the apk tool (scripts/publish/build_apk_tools.sh)}
work=$(mktemp -d)
(umask 077 && printf '%s\n' "$XP2P_APK_KEY" >"$work/key.pem")

# Index only the newest version of every architecture.
name_re='^xp2p_([0-9]+\.[0-9]+\.[0-9]+-r[0-9]+)_(.+)\.apk$'
declare -A newest
for package in "${packages[@]}"; do
  [[ $(basename "$package") =~ $name_re ]] || {
    echo "ERROR: unexpected apk asset name $(basename "$package")" >&2
    exit 1
  }
  version=${BASH_REMATCH[1]}
  arch=${BASH_REMATCH[2]}
  newest[$arch]=$(printf '%s\n' "${newest[$arch]:-}" "$version" | sort -V | tail -n1)
done

for arch in "${!newest[@]}"; do
  version=${newest[$arch]}
  repo="$PAGES_DIR/apk/$arch"
  mkdir -p "$repo"
  # Keep only the indexed package: earlier deployments leave older ones behind.
  find "$repo" -maxdepth 1 -type f -name 'xp2p-*.apk' ! -name "xp2p-$version.apk" -delete
  # apk fetches <name>-<version>.apk next to the index.
  cp "$INPUT_DIR/xp2p_${version}_${arch}.apk" "$repo/xp2p-$version.apk"
  (cd "$repo" && "$apk_bin" mkndx --allow-untrusted --sign-key "$work/key.pem" \
    --output packages.adb "xp2p-$version.apk")
done
cp "$PUBLIC_KEY" "$PAGES_DIR/xp2p-apk.pem"
