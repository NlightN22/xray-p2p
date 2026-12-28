from __future__ import annotations

import shlex
import time

import pytest

from tests.host import _credential_migration as credentials

from . import _credential_migration_upgrade as upgrade
from . import _helpers as helpers
from . import env as linux_env

pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]

USER = "dns@example.test"
PUBLIC_IP, OFFICE_IP, RESOLVER = "10.98.0.2", "10.98.1.2", "10.98.2.53"
SCRIPT = "/srv/xray-p2p/tests/guest/scripts/linux/split_dns.py"
TOML = helpers.CONFIG_ROOT / "xp2p-server.toml"
LIVE = helpers.SERVER_LIVE_DIR / "xray.json"


def _checked(host, script: str) -> str:
    result = host.run(f"sudo -n sh -c {shlex.quote(script)}")
    assert result.rc == 0, f"{script}\nSTDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
    return result.stdout


def _serve(host, ip: str, port: int, answer: str) -> None:
    _checked(host, f"ip addr replace {ip}/32 dev lo && "
                   f"nohup python3 {SCRIPT} serve {ip} {port} {answer} >/tmp/xp2p-dns.log 2>&1 </dev/null &")


def _resolve(client_host, name: str, expected: str | None) -> None:
    command = f"python3 {SCRIPT} query 51180 {RESOLVER} {name}"
    deadline = time.monotonic() + (60 if expected else 1)
    while True:
        result = client_host.run(command)
        if expected is None:
            assert result.rc != 0, f"{name} resolved without interception: {result.stdout}"
            return
        if result.rc == 0 and result.stdout.strip() == expected:
            return
        assert time.monotonic() < deadline, f"{name}: rc={result.rc} {result.stdout} {result.stderr}"
        time.sleep(1)


def _pid(host) -> str:
    result = host.run("sudo -n pidof xray")
    return result.stdout.strip() if result.rc == 0 else ""


def _wait(check, what: str) -> None:
    deadline = time.monotonic() + 60
    while not check():
        assert time.monotonic() < deadline, what
        time.sleep(1)


def _remove_fakes(server_host, client_host) -> None:
    # Separate commands: pkill -f also matches the shell that runs it, and a
    # leftover address would be taken for the server address by the next run.
    for host, ip in ((server_host, PUBLIC_IP), (client_host, OFFICE_IP)):
        host.run(f"sudo -n pkill -f '[s]plit_dns.py serve {ip}'")
        host.run(f"sudo -n ip addr del {ip}/32 dev lo")


def test_split_dns_through_reverse_with_runtime_and_restart_changes(
    client_host, server_host, xp2p_client_runner, xp2p_server_runner
):
    client, server = xp2p_client_runner, xp2p_server_runner
    _remove_fakes(server_host, client_host)
    server_ip = upgrade.detect_host_ipv4(server_host)
    server_args = ("--path", helpers.INSTALL_ROOT.as_posix(), "--config-dir", helpers.SERVER_CONFIG_DIR_NAME)
    client_args = ("--path", helpers.INSTALL_ROOT.as_posix(), "--config-dir", helpers.CLIENT_CONFIG_DIR_NAME)
    helpers.cleanup_client_install(client_host, client)
    helpers.cleanup_server_install(server_host, server)
    try:
        server("server", "install", *server_args, "--host", server_ip, "--profile", "vless-xhttp-tls",
               "--force", check=True)
        added = server("server", "user", "add", "--json", *server_args, "--id", USER, "--password",
                       "550e8400-e29b-41d4-a716-446655440061", "--host", server_ip, check=True)
        client("client", "install", *client_args, "--link", credentials.connection_link(added.stdout or ""),
               "--mode", "proxy", check=True)
        client("client", "redirect", "add", *client_args, "--cidr", f"{RESOLVER}/32", "--tag",
               helpers.expected_proxy_tag(server_ip), check=True)
        base = helpers.read_text(server_host, TOML)
        reverse = helpers.expected_reverse_tag(USER, server_ip)

        def configure(user: str, domain: str) -> None:
            helpers.write_text(server_host, TOML, base + f'''
[server.dns]
servers = ["{PUBLIC_IP}:5354"]
users = ["{user}"]

[[server.dns.zones]]
domains = ["{domain}"]
server = "{OFFICE_IP}:5353"
via = "{reverse}"
''')

        _serve(server_host, PUBLIC_IP, 5354, "10.2.2.2")
        _serve(client_host, OFFICE_IP, 5353, "10.1.1.1")
        configure("someone-else", "corp.test")
        server("server", "service", "start", check=True)
        client("client", "service", "start", check=True)
        _wait(lambda: _pid(server_host), "xray did not start")
        before = _pid(server_host)
        # The user is not listed, so the query leaves for a resolver that does not exist.
        _resolve(client_host, "host.corp.test", None)

        configure(USER, "corp.test")
        _resolve(client_host, "host.corp.test", "10.1.1.1")
        _resolve(client_host, "host.example.test", "10.2.2.2")
        assert _pid(server_host) == before, "the user list must apply without a restart"

        configure(USER, "other.test")
        _resolve(client_host, "host.other.test", "10.1.1.1")
        _resolve(client_host, "host.corp.test", "10.2.2.2")
        assert _pid(server_host) not in ("", before), "a zone change needs a restart"
        assert not linux_env.path_exists(server_host, helpers.STATE_ROOT / "apply.error")
    except Exception:
        print(server_host.run(f"sudo -n cat {LIVE}").stdout)
        helpers.dump_failure_state(server_host, "split-dns-server")
        helpers.dump_failure_state(client_host, "split-dns-client")
        raise
    finally:
        client("client", "service", "stop")
        server("server", "service", "stop")
        _remove_fakes(server_host, client_host)
        helpers.cleanup_client_install(client_host, client)
        helpers.cleanup_server_install(server_host, server)
