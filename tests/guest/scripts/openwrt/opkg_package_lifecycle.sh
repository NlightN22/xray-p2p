#!/bin/sh
# Upgrades an installed ipk with a running server, then removes it.
# Usage: opkg_package_lifecycle.sh <previous.ipk> <candidate.ipk>
set -eu

previous=$1
candidate=$2
step() { echo "== $*"; }
die() { echo "FAIL: $*" >&2; exit 1; }
running() { /etc/init.d/xp2p-server running >/dev/null 2>&1; }
archives() { ls /etc/xp2p/upgrade-archives/state-*.tar.gz 2>/dev/null | wc -l; }

step "install the previous release"
opkg remove xp2p >/dev/null 2>&1 || true
opkg install --force-downgrade "$previous"
previous_version=$(basename "$previous" | cut -d_ -f2)
opkg list-installed xp2p | grep -q "$previous_version" || die "previous release is not installed"
xp2p --version
[ -x /etc/xp2p/bin/xray ] || die "bundled xray is missing"
[ -d /etc/xp2p/.state/live ] || die "state directories are missing"

step "start the server service"
# The package starts its services on install; configure them while stopped.
/etc/init.d/xp2p-client stop >/dev/null 2>&1 || true
/etc/init.d/xp2p-server stop >/dev/null 2>&1 || true
xp2p server install --host 10.0.2.15 --force
/etc/init.d/xp2p-server enable
/etc/init.d/xp2p-server start
sleep 10
running || die "server service did not start"
old_pid=$(pidof xray)
old_archives=$(archives)

step "upgrade while the service runs"
opkg install "$candidate"
opkg list-installed xp2p | grep -q "$(basename "$candidate" | cut -d_ -f2)" || die "candidate is not installed"
sleep 10
running || die "server service was not started again"
/etc/init.d/xp2p-server enabled || die "server service lost its enabled state"
[ "$(pidof xray)" != "$old_pid" ] || die "xray was not restarted"
[ "$(archives)" -gt "$old_archives" ] || die "no new state archive"

step "remove"
opkg remove xp2p
! pidof xray >/dev/null || die "xray still runs after removal"
[ ! -e /usr/bin/xp2p ] || die "xp2p binary is left"
[ ! -e /etc/xp2p/bin/xray ] || die "bundled xray is left"
[ ! -e /etc/rc.d/S99xp2p-server ] || die "server service is still enabled"
[ -d /etc/xp2p/config-server ] || die "configuration was removed"
echo "opkg package lifecycle passed"
