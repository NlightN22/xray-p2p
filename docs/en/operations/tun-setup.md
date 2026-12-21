# TUN setup

TUN interfaces default to `xp2pc` (client) and `xp2ps` (server). When you change the names, MTU values, or addresses, update the OS network configuration and re-run `xp2p {client,server} install`.

## Prerequisites

When TUN is enabled, `xp2p` performs a runtime preflight check and fails early (before starting Xray) if prerequisites are missing.

- OpenWrt: install the kernel module with `opkg update && opkg install kmod-tun` (ensure `/dev/net/tun` exists).
- Linux: ensure `/dev/net/tun` exists (`modprobe tun`) and run with sufficient privileges (root or `CAP_NET_ADMIN`).
- Windows: place `wintun.dll` next to `xray.exe` (typically `<install_dir>/bin`) and use a compatible version.

## OpenWrt

On OpenWrt, `xp2p` provisions the UCI network interface for you when TUN is enabled and removes it on `xp2p {client,server} remove`. Use the commands below only when you need manual overrides or recovery.

Client example (manual override):

```console
uci -q delete network.xp2pc
uci set network.xp2pc='interface'
uci set network.xp2pc.device='xp2pc'
uci set network.xp2pc.proto='static'
uci add_list network.xp2pc.ipaddr='198.18.0.1/30'
uci set network.xp2pc.xp2p_managed='1'
uci commit network
/etc/init.d/network reload
ip a show dev xp2pc
```

Server example (manual override):

```console
uci -q delete network.xp2ps
uci set network.xp2ps='interface'
uci set network.xp2ps.device='xp2ps'
uci set network.xp2ps.proto='static'
uci add_list network.xp2ps.ipaddr='198.18.0.5/30'
uci set network.xp2ps.xp2p_managed='1'
uci commit network
/etc/init.d/network reload
ip a show dev xp2ps
```

An unchanged interface is left alone: `xp2p` does not touch UCI or the network service. A changed interface is applied with `ifup`, and netifd reconfigures only sections that differ, so other interfaces are not restarted.

### Policy rules next to sing-box or PBR

Redirect CIDRs are routed through `xp2pc` in the `main` table. If another tool installs an earlier `ip rule` that sends the same destination elsewhere, ask the client for its own narrow rule in `xp2p-client.toml` and restart the client service:

```toml
[client]
route_table = "main"
policy_priority = 99
```

For every redirect CIDR with routes enabled, `xp2p` then owns `to <cidr> lookup <route_table> priority <policy_priority>`. With a table other than `main`, the route is also added to that table. The rules follow redirect changes, are removed when the client stops, and are restored on the next start. `policy_priority = 0` (default) adds no rule. These options apply to the OpenWrt client only. Choose a priority lower than the rule you need to precede, and keep redirect CIDRs away from the public XP2P endpoint so it stays on the underlay.

## Linux (routing)

On Linux, `xp2p` configures TUN routing at runtime using `ip rule` and `ip route`. The default policy route table is `20090` for `xp2pc` and `20091` for `xp2ps`.

## Windows

Place `wintun.dll` next to `xp2p.exe` and `xray.exe` (for MSI installs this is the `bin` directory). The TUN interface is created automatically when Xray starts.

### Multicast on the TUN interface

Windows sends multicast datagrams (mDNS, LLMNR, SSDP) on every new interface. Xray forwards each one through its own socket, Windows can route that datagram back into the TUN interface, and Xray forwards it again. The loop saturates the CPU until the Xray API stops answering. While the service runs, xp2p blocks outbound UDP multicast (`224.0.0.0/4` and `ff00::/8`) on the TUN interface only, with Windows Filtering Platform filters that work whether or not Windows Firewall is on. Multicast therefore is not carried through the tunnel, including by redirect rules for multicast CIDRs, and an application that sends multicast through the TUN interface gets a send error. The filters need no configuration and are removed when the service stops. Multicast on other interfaces is unchanged.
