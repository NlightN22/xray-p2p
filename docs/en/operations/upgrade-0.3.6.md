# Upgrade to 0.3.6

Version 0.3.6 adds APK packages for OpenWrt 25.12 and apk-based snapshots. No
configuration changes are needed.

## MIPS routers

This version adds a `mips_24kc` package (ath79 and other big-endian routers).
The `mipsel_24kc` package now ships the soft float Xray core: earlier packages
carried a hard float build, which needs an FPU that these routers do not have.

## OpenWrt with apk

Run the usual installer. It adds the signing key and the signed repository for
the device architecture. See [Install](../getting-started/install.md).

## OpenWrt with opkg

Releases up to 24.10 keep using the existing feed and `opkg upgrade xp2p`. The
upgrade from 0.3.5 to 0.3.6 with a running server and the removal were checked
on OpenWrt 24.10.2 x86_64.

## Verification notes

- The x86_64 APK package is tested on OpenWrt 25.12.7: installation, upgrade
  with a running server and removal. Other APK architectures are built but not
  run on a device.
- On apk systems, upgrade and removal with the client service or the full tunnel
  were not tested.

## Communication port and path

Upgraded servers and clients keep TCP/62022 without a path. New server
installations draw random values. See
[Communication port and path](communication-port.md).
