# Communication port and path

Heartbeat, configuration updates and credential rotation all use one HTTPS
endpoint of the server: the communication port and path.

New server installations get a random port in 20000-49999 and a random path.
Both reach clients through the connection link, so no client setup is needed:

```console
xp2p server install --host hub.example.com
xp2p client install --link "<link printed by the server>"
```

Allow the TCP port in the server firewall. The port is the
`x-optional-xp2p-port` parameter of the link and `server.port` in
`xp2p-server.toml`.

The port is checked before anything is installed: a random port is one that is
free over TCP and UDP, and a busy explicit port stops `server install`, deploy
and `server communication set` with an error. A port taken over UDP only is
refused too. A reinstall that keeps its port is not checked.

Installations upgraded from earlier releases keep TCP/62022 without a path.

## Move an existing server

```console
xp2p server communication set
```

The server serves both the old and the new values, and connected clients move
by themselves within their subscription interval. Open the new port in the
firewall first. Once every client has moved, stop serving the old values:

```console
xp2p server communication retire
```

Clients that were offline until after `retire` need a new link.

## Advanced

Explicit values, accepted by `server communication set`, `server install`,
`server deploy` and `client deploy`:

```console
xp2p server communication set --communication-port 31000 --communication-path /hidden
```

A path of `/` means no path. `client install` accepts the same flags to
override the values of a link. `xp2p ping` needs `--communication-path` for a
direct ping of a server that has one:

```console
xp2p ping hub.example.com --port 31000 --communication-path /hidden
```

## Limits

- Clients older than 0.3.6 ignore the link parameters and only work with a
  server on TCP/62022 without a path. Upgrade clients before moving a server.
- All members of an HA group must use the same port and path.
- HA peer requests follow the same path, so a peer URL must include it:
  `https://hub-b.example.com:31000/hidden` in `server ha peer add`. Groups
  without a path keep their URLs.
