#!/usr/bin/env bash
# Builds apk-tools from a pinned commit and prints the path of the apk binary.
# Runs without the signing key in its environment.
set -euo pipefail

COMMIT=cad864700df5e54571a3be77f4011cfccabe8144 # v3.0.5

work=$(mktemp -d)
{
  sudo apt-get update
  sudo apt-get install -y meson ninja-build pkg-config libssl-dev zlib1g-dev libzstd-dev
  git init -q "$work/apk-tools"
  # The GitHub mirror serves the same pinned object when GitLab refuses the runner.
  git -C "$work/apk-tools" fetch -q --depth 1 \
    https://gitlab.alpinelinux.org/alpine/apk-tools.git "$COMMIT" ||
    git -C "$work/apk-tools" fetch -q --depth 1 \
      https://github.com/alpinelinux/apk-tools.git "$COMMIT"
  git -C "$work/apk-tools" checkout -q "$COMMIT"
  meson setup "$work/apk-tools/build" "$work/apk-tools" \
    -Ddocs=disabled -Dhelp=disabled -Dlua=disabled -Dpython=disabled -Ddefault_library=static
  ninja -C "$work/apk-tools/build"
} >&2
echo "$work/apk-tools/build/src/apk"
