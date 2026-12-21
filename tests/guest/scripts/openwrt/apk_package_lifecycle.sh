#!/bin/sh
# Installs, upgrades and removes the apk package with signature checking on.
# Usage: apk_package_lifecycle.sh <base url serving r1/ and r2/>
set -eu

base=$1
step() { echo "== $*"; }
die() { echo "FAIL: $*" >&2; exit 1; }
running() { /etc/init.d/xp2p-server running >/dev/null 2>&1; }

step "clean start"
apk del xp2p >/dev/null 2>&1 || true
mkdir -p /etc/apk/repositories.d
: >/etc/apk/repositories.d/customfeeds.list

step "install through install-xp2p.sh"
wget -q -O /tmp/install.sh "$base/install-xp2p.sh"
sed -i "s|^BASE_URL=.*|BASE_URL=\"$base/r1\"|" /tmp/install.sh
sh /tmp/install.sh
apk list --installed xp2p | grep -q 'xp2p-[0-9.]*-r1' || die "r1 is not installed"
xp2p --version
[ -x /etc/xp2p/bin/xray ] || die "bundled xray is missing"
[ -d /etc/xp2p/.state/live ] || die "state directories are missing"

step "start the server service"
# Removal keeps the configuration, so a repeated run finds it.
xp2p server install --host 10.0.2.15 --force
/etc/init.d/xp2p-server enable
/etc/init.d/xp2p-server start
sleep 10
running || die "server service did not start"
old_pid=$(pidof xray)

step "upgrade while the service runs"
archives() { ls /etc/xp2p/upgrade-archives/state-*.tar.gz 2>/dev/null | wc -l; }
old_archives=$(archives)
echo "$base/r2/apk/x86_64/packages.adb" >/etc/apk/repositories.d/customfeeds.list
wget -q -O /etc/apk/keys/xp2p-apk.pem "$base/r2/xp2p-apk.pem"
apk update
apk add --upgrade xp2p
apk list --installed xp2p | grep -q 'xp2p-[0-9.]*-r2' || die "r2 is not installed"
sleep 10
running || die "server service was not started again"
/etc/init.d/xp2p-server enabled || die "server service lost its enabled state"
[ "$(pidof xray)" != "$old_pid" ] || die "xray was not restarted"
[ "$(archives)" -gt "$old_archives" ] || die "no new state archive"

step "remove"
apk del xp2p
! pidof xray >/dev/null || die "xray still runs after removal"
[ ! -e /usr/bin/xp2p ] || die "xp2p binary is left"
[ ! -e /etc/xp2p/bin/xray ] || die "bundled xray is left"
[ ! -e /etc/rc.d/S99xp2p-server ] || die "server service is still enabled"
[ -d /etc/xp2p/config-server ] || die "configuration was removed"
echo "apk package lifecycle passed"
