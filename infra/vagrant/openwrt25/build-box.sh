#!/usr/bin/env bash
# Builds ../boxes/openwrt-25.12.7.box. Run from Git Bash on the VirtualBox host.
# It boots the Debian build VM to prepare the image and powers it off again.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../../.." && pwd)
box="$here/../boxes/openwrt-25.12.7.box"
vm=openwrt-25.template
work="$repo/.tmp/owrt25-box"
mkdir -p "$work"

ssh-keygen -y -f "$HOME/.vagrant.d/insecure_private_key" >"$work/vagrant.pub"
cd "$repo/infra/vagrant/debian12/ipk-build"
vagrant up
MSYS_NO_PATHCONV=1 vagrant ssh -c "sudo bash /srv/xray-p2p/infra/vagrant/openwrt25/prepare-image.sh /srv/xray-p2p/.tmp/owrt25-box/disk.img /srv/xray-p2p/.tmp/owrt25-box/vagrant.pub"
vagrant halt

# A fresh folder per run: VBoxManage refuses to overwrite its outputs.
cd "$(mktemp -d "$work/run.XXXXXX")"
mkdir package
VBoxManage convertfromraw "$(cygpath -w "$work/disk.img")" disk.vmdk --format VMDK
VBoxManage createvm --name "$vm" --ostype Linux_64 --register
VBoxManage modifyvm "$vm" --memory 1024 --cpus 2 --nic1 nat --audio-driver none --paravirtprovider none
VBoxManage storagectl "$vm" --name SATA --add sata --portcount 1
VBoxManage storageattach "$vm" --storagectl SATA --port 0 --device 0 --type hdd --medium "$(cygpath -w "$PWD/disk.vmdk")"
mac=$(VBoxManage showvminfo "$vm" --machinereadable | sed -n 's/^macaddress1="\(.*\)"/\1/p' | tr -d '\r')
VBoxManage export "$vm" -o "$(cygpath -w "$PWD/package/box.ovf")"
printf '{"provider":"virtualbox"}\n' >package/metadata.json
printf 'Vagrant::Config.run do |config|\n  config.vm.base_mac = "%s"\nend\n' "$mac" >package/Vagrantfile
tar -C package -czf "$box" .
VBoxManage unregistervm "$vm" --delete
echo "built $box"
