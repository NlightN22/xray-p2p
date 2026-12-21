# Upgrade to 0.3.5

Version 0.3.5 fixes a multicast loop on the Windows TUN interface. No
configuration changes are needed.

## Windows TUN

Xray could forward UDP multicast from the TUN interface back into it in a loop,
saturate the CPU and stop answering its API. 0.3.4 blocked IPv4 mDNS only; the
same loop occurs with other groups such as LLMNR and SSDP. The service now
blocks all outbound UDP multicast (`224.0.0.0/4` and `ff00::/8`) on its own TUN
interface. Other interfaces and unicast UDP are not filtered.

Multicast is no longer carried through the tunnel, including by redirect rules
for multicast CIDRs, and an application that sends multicast through the TUN
interface gets a send error. See
[TUN setup](tun-setup.md#multicast-on-the-tun-interface).

## Verification notes

- Go tests pass on Windows and Linux.
- Windows host tests for the server redirect routes and the client full tunnel
  pass. The full host suites were not rerun for this release.
- Linux and OpenWrt behavior is unchanged; whether the loop can occur there was
  not tested.
