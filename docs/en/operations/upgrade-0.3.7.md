# Upgrade to 0.3.7

Version 0.3.7 reworks identity provider synchronization. Servers without
`server.identity_provider` need no action.

## Keycloak

The preissued bearer token `scim.token` is no longer supported. Create a client
with a service account and set `scim.client_id` and `secret`. The wrapped SCIM
`Resources` response format is no longer read. See
[Identity Provider](../reference/identity-provider.md).

## Automatic synchronization

The running server now synchronizes at start and every `interval` (default
`15m`), for LDAP and Keycloak. Earlier versions did not run the scheduled
synchronization. After the upgrade, accounts that are gone from the directory
lose their users without an administrator action, and accounts that are
disabled, unverified or outside `group_ids` are disabled.

A redirect that allows a parent group now also admits members of its subgroups.

## Check after the upgrade

Compare `xp2p server user list` with the directory: a managed user whose account
was deleted before the first synchronization and is missing from the cache is
not removed automatically.
