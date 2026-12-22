#!/bin/sh
set -eu

SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
PROJECT_ROOT=$(cd "$SCRIPT_DIR/../.." && pwd)
BUILD_ROOT=${XP2P_BUILD_ROOT:-"/tmp/build"}
TARGET_FILTER=${XP2P_TARGETS:-""}
LDFLAGS=${XP2P_LDFLAGS:-""}
CGO_OPTION=${XP2P_CGO_ENABLED:-0}
STRIP_ENABLE=${XP2P_STRIP:-1}
STRIP_BIN=${XP2P_STRIP_BIN:-strip}
GOEXPERIMENT_OPT=${XP2P_GOEXPERIMENT:-""}
completion_helper=""
completion_helper_dir=""

bundle_dir_for_target() {
  case "$1" in
    linux-amd64) echo "$PROJECT_ROOT/distro/linux/bundle/x86_64" ;;
    linux-386) echo "$PROJECT_ROOT/distro/linux/bundle/x86" ;;
    linux-arm64) echo "$PROJECT_ROOT/distro/linux/bundle/arm64" ;;
    linux-armhf) echo "$PROJECT_ROOT/distro/linux/bundle/arm32" ;;
    linux-mipsle-softfloat) echo "$PROJECT_ROOT/distro/linux/bundle/mips32le" ;;
    linux-mips-softfloat) echo "$PROJECT_ROOT/distro/linux/bundle/mips32" ;;
    linux-mips64le) echo "$PROJECT_ROOT/distro/linux/bundle/mips64le" ;;
    linux-riscv64) echo "$PROJECT_ROOT/distro/linux/bundle/riscv64" ;;
    *) return 1 ;;
  esac
}

usage() {
  cat <<'EOF'
Usage: scripts/build/build_xp2p_binaries.sh

Builds the xp2p CLI for selected targets and places the binaries under /tmp/build
(override via XP2P_BUILD_ROOT). Targets must be specified via --targets/--target
(comma or space separated GOOS-GOARCH identifiers) or by setting XP2P_TARGETS.
EOF
}

TARGET_ARGS=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -h|--help)
      usage
      exit 0
      ;;
    --targets)
      shift
      [ "$#" -eq 0 ] && { echo "ERROR: --targets requires an argument" >&2; exit 2; }
      TARGET_ARGS="$TARGET_ARGS $1"
      shift
      ;;
    --target)
      shift
      [ "$#" -eq 0 ] && { echo "ERROR: --target requires an argument" >&2; exit 2; }
      TARGET_ARGS="$TARGET_ARGS $1"
      shift
      ;;
    --)
      shift
      break
      ;;
    -*)
      echo "ERROR: unknown flag $1" >&2
      usage
      exit 2
      ;;
    *)
      echo "ERROR: unexpected argument $1" >&2
      usage
      exit 2
      ;;
  esac
done

if [ -n "$TARGET_ARGS" ]; then
  TARGET_FILTER=$(printf "%s %s" "$TARGET_FILTER" "$TARGET_ARGS")
fi

if [ -z "$(printf "%s" "$TARGET_FILTER" | tr -d '[:space:],')" ]; then
  echo "ERROR: specify targets via --targets/--target or XP2P_TARGETS" >&2
  exit 2
fi

normalize_targets() {
  printf "%s\n" "$TARGET_FILTER" | tr ',\t ' '\n' | sed '/^$/d'
}

resolve_canonical_target() {
  case "$1" in
    linux-armhf) echo "linux-arm" ;;
    linux-mipsle-softfloat) echo "linux-mipsle" ;;
    linux-mips-softfloat) echo "linux-mips" ;;
    linux-mips64le) echo "linux-mips64le" ;;
    linux-386) echo "linux-386" ;;
    *) echo "$1" ;;
  esac
}

TARGETS=$(normalize_targets)

if [ -z "$LDFLAGS" ]; then
  VERSION=$(cd "$PROJECT_ROOT" && go run ./go/cmd/xp2p --version)
  LDFLAGS="-s -w -X github.com/NlightN22/xray-p2p/go/internal/version.current=$VERSION"
fi

export CGO_ENABLED="$CGO_OPTION"
export GOEXPERIMENT="$GOEXPERIMENT_OPT"
cleanup_completion_helper() {
  if [ -n "$completion_helper_dir" ] && [ -d "$completion_helper_dir" ]; then
    rm -rf "$completion_helper_dir"
  fi
}
trap cleanup_completion_helper EXIT

ensure_completion_helper() {
  if [ -n "$completion_helper" ] && [ -x "$completion_helper" ]; then
    return
  fi
  completion_helper_dir=$(mktemp -d)
  completion_helper="$completion_helper_dir/xp2p-completion"
  (cd "$PROJECT_ROOT" && go build -ldflags "$LDFLAGS" -o "$completion_helper" ./go/cmd/xp2p)
}

generate_completions() {
  dest="$1/completions"
  ensure_completion_helper
  mkdir -p "$dest/bash" "$dest/zsh" "$dest/fish"
  "$completion_helper" completion bash >"$dest/bash/xp2p"
  "$completion_helper" completion zsh >"$dest/zsh/_xp2p"
  "$completion_helper" completion fish >"$dest/fish/xp2p.fish"
}

mkdir -p "$BUILD_ROOT"

for target in $TARGETS; do
  canonical=$(resolve_canonical_target "$target")
  out_dir="${BUILD_ROOT%/}/$target"
  mkdir -p "$out_dir"
  echo "==> Building xp2p for $target into $out_dir"
  (cd "$PROJECT_ROOT" && \
    go run ./go/tools/targets build \
      --target "$canonical" \
      --out-dir "$out_dir" \
      --binary xp2p \
      --pkg ./go/cmd/xp2p \
      --ldflags "$LDFLAGS")

  if [ "$STRIP_ENABLE" = "1" ] && command -v "$STRIP_BIN" >/dev/null 2>&1; then
    binary_path="$out_dir/xp2p"
    if [ ! -f "$binary_path" ] && [ -f "${binary_path}.exe" ]; then
      binary_path="${binary_path}.exe"
    fi
    if [ -f "$binary_path" ]; then
      "$STRIP_BIN" --strip-unneeded "$binary_path" >/dev/null 2>&1 || true
    fi
  fi

  if bundle_dir=$(bundle_dir_for_target "$target"); then
    if [ -d "$bundle_dir" ] && [ -f "$bundle_dir/xray" ]; then
      for src in "$bundle_dir"/*; do
        name=$(basename "$src")
        [ "$name" = ".gitkeep" ] && continue
        [ -f "$src" ] || continue
        cp "$src" "$out_dir/$name"
        if [ "$name" = "xray" ]; then
          chmod 0755 "$out_dir/$name"
        else
          chmod 0644 "$out_dir/$name"
        fi
      done
    else
      echo "ERROR: xray bundle for $target not found at $bundle_dir" >&2
      exit 1
    fi
  fi

  generate_completions "$out_dir"
done

echo "xp2p binaries are available under $BUILD_ROOT"
