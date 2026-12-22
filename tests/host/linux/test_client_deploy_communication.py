from __future__ import annotations

import pytest

from tests.host import _credential_migration as credentials
from tests.host.linux import _helpers as helpers
from tests.host.linux import env as linux_env
from tests.host.linux.flows import client_deploy_impl as impl

pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]

USER = "deploy-communication@example.com"
PASSWORD = "550e8400-e29b-41d4-a716-446655440032"


def test_deploy_random_values_reach_the_client(
    client_host, server_host, xp2p_client_runner, xp2p_server_runner
):
    server_ip = impl._detect_host_ipv4(server_host)
    client_pid = server_pid = None
    try:
        client_pid = impl._start_client_deploy(
            client_host,
            log_path=impl.CLIENT_DEPLOY_LOG,
            remote_host=server_ip,
            deploy_port=impl.DEPLOY_PORT,
            trojan_user=USER,
            trojan_password=PASSWORD,
            trojan_port=impl.TROJAN_PORT,
            extra_args=["--mode", "proxy"],
            fresh_communication=True,
        )
        link = impl._wait_for_client_link(client_host, impl.CLIENT_DEPLOY_LOG)
        server_pid = impl._start_server_deploy(
            server_host,
            log_path=impl.SERVER_DEPLOY_LOG,
            listen_addr=f":{impl.DEPLOY_PORT}",
            deploy_link=link,
        )
        impl._wait_for_log_phrase(
            client_host,
            impl.CLIENT_DEPLOY_LOG,
            "client deploy: completed",
            timeout=impl.LOG_WAIT_TIMEOUT,
        )
        linux_env.stop_process(client_host, str(client_pid))
        linux_env.stop_process(server_host, str(server_pid))
        client_pid = server_pid = None

        server = helpers.read_toml(server_host, impl.SERVER_DESIRED_CONFIG_FILE)["server"]
        port, path = server["port"], server["communication_path"]
        assert port != "62022" and 20000 <= int(port) <= 49999 and path.startswith("/")
        endpoint = credentials.client_endpoint(helpers.read_pending_client_config(client_host), USER)
        assert (str(endpoint["communication_port"]), endpoint["communication_path"]) == (port, path)

        xp2p_server_runner("server", "service", "start", check=True)
        xp2p_client_runner("client", "service", "start", check=True)
        state = helpers.wait_for_heartbeat_state(
            client_host, path=impl.CLIENT_HEARTBEAT_STATE_FILE, timeout_seconds=90.0
        )
        helpers.assert_heartbeat_entry(
            state, helpers.expected_proxy_tag(server_ip), host=server_ip, user=USER
        )
    finally:
        if client_pid:
            linux_env.stop_process(client_host, str(client_pid))
        if server_pid:
            linux_env.stop_process(server_host, str(server_pid))
        xp2p_client_runner("client", "service", "stop")
        xp2p_server_runner("server", "service", "stop")
