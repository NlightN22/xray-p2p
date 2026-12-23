#!/bin/sh
set -eu

script_dir=$(cd "$(dirname "$0")" && pwd)
PROJECT_ROOT=${XP2P_PROJECT_ROOT:-$(cd "$script_dir/../.." && pwd)}
BUILD_ROOT=${XP2P_DEB_BUILD_ROOT:-"$PROJECT_ROOT/build/deb"}
STAGING_DIR="$BUILD_ROOT/staging"
ARTIFACT_DIR="$BUILD_ROOT/artifacts"
PKG_NAME=${XP2P_DEB_NAME:-xp2p}
PKG_ARCH=${XP2P_DEB_ARCH:-amd64}
VERSION_SOURCE=${XP2P_VERSION_SOURCE:-"./go/cmd/xp2p"}
DEPENDS=${XP2P_DEB_DEPENDS:-"adduser ca-certificates"}
DESCRIPTION=${XP2P_DEB_DESCRIPTION:-"xp2p tunnel CLI and helpers"}
HOMEPAGE=${XP2P_DEB_URL:-"https://github.com/NlightN22/xray-p2p"}
MAINTAINER=${XP2P_DEB_MAINTAINER:-"xp2p maintainers <maintainers@xray-p2p>"}
LICENSE=${XP2P_DEB_LICENSE:-"MIT"}
ALL_ARCHES=${XP2P_DEB_ALL_ARCHES:-"amd64 arm64 armhf 386"}

if [ "${1:-}" = "--all" ]; then
  shift
  list="${1:-$ALL_ARCHES}"
  for arch in $list; do
    echo "==> Building deb for arch=$arch"
    XP2P_DEB_ARCH="$arch" /bin/bash "$0"
  done
  exit 0
fi

require_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "Missing required command: $1" >&2
    exit 1
  fi
}

require_cmd go
require_cmd fpm

mkdir -p "$ARTIFACT_DIR"

echo "==> Determining xp2p version"
VERSION=$(
  cd "$PROJECT_ROOT"
  go run -buildvcs=false "$VERSION_SOURCE" --version | tr -d '[:space:]'
)

if [ -z "$VERSION" ]; then
  echo "Unable to determine xp2p version" >&2
  exit 1
fi

echo "==> Version: $VERSION"
echo "==> Preparing staging tree at $STAGING_DIR"
rm -rf "$STAGING_DIR"
mkdir -p \
  "$STAGING_DIR/usr/bin" \
  "$STAGING_DIR/usr/share/doc/xp2p" \
  "$STAGING_DIR/etc/xp2p/config-client" \
  "$STAGING_DIR/etc/xp2p/config-server" \
  "$STAGING_DIR/etc/xp2p/bin" \
  "$STAGING_DIR/var/log/xp2p" \
  "$STAGING_DIR/lib/systemd/system" \
  "$STAGING_DIR/usr/share/bash-completion/completions" \
  "$STAGING_DIR/usr/share/zsh/vendor-completions" \
  "$STAGING_DIR/usr/share/fish/vendor_completions.d"

GO_BUILD_ARCH="$PKG_ARCH"
GO_BUILD_ARM=
case "$PKG_ARCH" in
  armhf|armv7|armv7l|arm32)
    GO_BUILD_ARCH="arm"
    GO_BUILD_ARM="7"
    ;;
  armel)
    GO_BUILD_ARCH="arm"
    GO_BUILD_ARM="5"
    ;;
esac

echo "==> Building xp2p binary (GOARCH=$GO_BUILD_ARCH${GO_BUILD_ARM:+ GOARM=$GO_BUILD_ARM})"
LDFLAGS="-s -w -X github.com/NlightN22/xray-p2p/go/internal/version.current=${VERSION}"
(
  cd "$PROJECT_ROOT"
  if [ -n "$GO_BUILD_ARM" ]; then
    env GOOS=linux GOARCH="$GO_BUILD_ARCH" GOARM="$GO_BUILD_ARM" CGO_ENABLED=0 \
      go build -buildvcs=false -ldflags "$LDFLAGS" -o "$STAGING_DIR/usr/bin/xp2p" ./go/cmd/xp2p
  else
    env GOOS=linux GOARCH="$GO_BUILD_ARCH" CGO_ENABLED=0 \
      go build -buildvcs=false -ldflags "$LDFLAGS" -o "$STAGING_DIR/usr/bin/xp2p" ./go/cmd/xp2p
  fi
)
chmod 0755 "$STAGING_DIR/usr/bin/xp2p"

echo "==> Generating completion scripts"
tmp_exec_dir=$(mktemp -d)
cp "$STAGING_DIR/usr/bin/xp2p" "$tmp_exec_dir/xp2p"
chmod 0755 "$tmp_exec_dir/xp2p"
"$tmp_exec_dir/xp2p" completion bash >"$STAGING_DIR/usr/share/bash-completion/completions/xp2p"
"$tmp_exec_dir/xp2p" completion zsh >"$STAGING_DIR/usr/share/zsh/vendor-completions/_xp2p"
"$tmp_exec_dir/xp2p" completion fish >"$STAGING_DIR/usr/share/fish/vendor_completions.d/xp2p.fish"
rm -rf "$tmp_exec_dir"

map_xray_bundle_arch() {
  case "$1" in
    amd64|x86_64) echo "x86_64" ;;
    arm64|aarch64) echo "arm64" ;;
    armhf|armv7l|armv7|arm32) echo "arm32" ;;
    armel) echo "arm32" ;;
    386|x86) echo "x86" ;;
    mipsel|mips32le) echo "mips32le" ;;
    mips64el|mips64le) echo "mips64le" ;;
    riscv64) echo "riscv64" ;;
    *) return 1 ;;
  esac
}

BUNDLE_ARCH=$(map_xray_bundle_arch "$PKG_ARCH") || {
  echo "Unsupported XP2P_DEB_ARCH=$PKG_ARCH (no xray bundle mapping)" >&2
  exit 1
}
BUNDLE_DIR="$PROJECT_ROOT/distro/linux/bundle/$BUNDLE_ARCH"
if [ ! -d "$BUNDLE_DIR" ] || [ ! -f "$BUNDLE_DIR/xray" ]; then
  echo "xray bundle not found at $BUNDLE_DIR" >&2
  exit 1
fi
echo "==> Staging xray bundle from $BUNDLE_DIR"
rm -rf "$STAGING_DIR/etc/xp2p/bin/"*
for src in "$BUNDLE_DIR"/*; do
  name=$(basename "$src")
  [ "$name" = ".gitkeep" ] && continue
  [ -f "$src" ] || continue
  if [ "$name" = "xray" ]; then
    install -m 0755 "$src" "$STAGING_DIR/etc/xp2p/bin/$name"
  else
    install -m 0644 "$src" "$STAGING_DIR/etc/xp2p/bin/$name"
  fi
done

install -m 0644 "$PROJECT_ROOT/THIRD_PARTY_NOTICES" "$STAGING_DIR/usr/share/doc/xp2p/THIRD_PARTY_NOTICES"

echo "==> Staging systemd unit files"
install -m 0644 "$PROJECT_ROOT/distro/linux/systemd/xp2p-client.service" "$STAGING_DIR/lib/systemd/system/xp2p-client.service"
install -m 0644 "$PROJECT_ROOT/distro/linux/systemd/xp2p-server.service" "$STAGING_DIR/lib/systemd/system/xp2p-server.service"

PACKAGE_PATH="$ARTIFACT_DIR/${PKG_NAME}_${VERSION}_${PKG_ARCH}.deb"

if [ -e "$PACKAGE_PATH" ]; then
  echo "==> Removing existing package at $PACKAGE_PATH"
  if ! rm -f "$PACKAGE_PATH"; then
    suffix=$(date +%Y%m%d%H%M%S)
    PACKAGE_PATH="$ARTIFACT_DIR/${PKG_NAME}_${VERSION}_${suffix}_${PKG_ARCH}.deb"
    echo "==> Existing package busy; using $PACKAGE_PATH instead"
  fi
fi

echo "==> Packaging $PACKAGE_PATH"

set --
for dep in $DEPENDS; do
  if [ -n "$dep" ]; then
    set -- "$@" --depends "$dep"
  fi
done

BEFORE_REMOVE_SCRIPT="$PROJECT_ROOT/distro/linux/deb/before-remove.sh"
AFTER_REMOVE_SCRIPT="$PROJECT_ROOT/distro/linux/deb/after-remove.sh"
AFTER_INSTALL_SCRIPT="$PROJECT_ROOT/distro/linux/deb/after-install.sh"

fpm -s dir -t deb \
  -n "$PKG_NAME" \
  -v "$VERSION" \
  --architecture "$PKG_ARCH" \
  --description "$DESCRIPTION" \
  --url "$HOMEPAGE" \
  --maintainer "$MAINTAINER" \
  --license "$LICENSE" \
  --deb-no-default-config-files \
  "$@" \
  --package "$PACKAGE_PATH" \
  --after-install "$AFTER_INSTALL_SCRIPT" \
  --before-remove "$BEFORE_REMOVE_SCRIPT" \
  --after-remove "$AFTER_REMOVE_SCRIPT" \
  -C "$STAGING_DIR" \
  usr etc var lib

echo "==> Package ready: $PACKAGE_PATH"
