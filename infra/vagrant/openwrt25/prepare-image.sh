#!/usr/bin/env bash
# Downloads the official OpenWrt image and prepares it for Vagrant. Run with
# sudo on a Debian machine: prepare-image.sh <output.img> <vagrant.pub>
set -euo pipefail

OUTPUT=$1
PUBLIC_KEY=$2
RELEASE=25.12.7
IMAGE="openwrt-$RELEASE-x86-64-generic-ext4-combined.img.gz"
SHA256=968ef1e1c9aaa312048a13f175c9fe98de758b304fffa08cb9e61e182fca4821
URL="https://downloads.openwrt.org/releases/$RELEASE/targets/x86/64/$IMAGE"

work=$(mktemp -d)
root="$work/root"
mkdir -p "$root"
curl -fsSL "$URL" -o "$work/$IMAGE"
echo "$SHA256  $work/$IMAGE" | sha256sum -c -
# OpenWrt images carry trailing metadata, which gzip reports as exit status 2.
gzip -dc "$work/$IMAGE" >"$work/disk.img" || [ $? -eq 2 ]

# The stock root partition is too small for the package and its bundled core.
truncate -s 768M "$work/disk.img"
echo ", +" | sfdisk --no-reread -N 2 "$work/disk.img"
loop=$(losetup -P --show -f "$work/disk.img")
cleanup() {
  umount "$root/proc" "$root/dev" "$root" 2>/dev/null || true
  losetup -d "$loop" 2>/dev/null || true
}
trap cleanup EXIT
e2fsck -fy "${loop}p2" || [ $? -le 1 ]
resize2fs "${loop}p2"
mount "${loop}p2" "$root"

mount --bind /dev "$root/dev"
mount -t proc proc "$root/proc"
mkdir -p "$root/tmp/lock" "$root/tmp/run"
cp /etc/resolv.conf "$root/tmp/resolv.conf"
chroot "$root" /usr/bin/apk update
chroot "$root" /usr/bin/apk add bash curl sudo ca-bundle
umount "$root/proc" "$root/dev"

mkdir -p "$root/etc/dropbear" "$root/etc/uci-defaults"
# Vagrant halts a Linux guest with "shutdown -h now".
printf '#!/bin/sh\nexec /sbin/poweroff\n' >"$root/sbin/shutdown"
chmod 0755 "$root/sbin/shutdown"
cp "$PUBLIC_KEY" "$root/etc/dropbear/authorized_keys"
chmod 0600 "$root/etc/dropbear/authorized_keys"
# eth0 is the VirtualBox NAT adapter that Vagrant connects through.
cat >"$root/etc/uci-defaults/99-vagrant" <<'EOF'
uci batch <<'UCI'
set network.@device[0].ports='eth1'
delete network.wan
delete network.wan6
set network.wan=interface
set network.wan.device='eth0'
set network.wan.proto='dhcp'
UCI
uci set firewall.@zone[1].input='ACCEPT'
# Vagrant cannot set it here: this release has no hostname command.
uci set system.@system[0].hostname='openwrt-apk'
uci commit system
uci commit network
uci commit firewall
EOF

cleanup
trap - EXIT
cp "$work/disk.img" "$OUTPUT"
echo "prepared $OUTPUT"
