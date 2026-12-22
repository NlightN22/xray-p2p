from __future__ import annotations

import json
import time
from pathlib import PurePosixPath
from urllib import parse

import pytest
from testinfra.host import Host

from tests.host._communication import default_communication_args
from tests.host.openwrt import _helpers as helpers
from tests.host.openwrt import env as openwrt_env
from tests.host.tunnel import common as tunnel_common

pytestmark = [pytest.mark.host, pytest.mark.linux]

CLIENT_DEPLOY_LOG = PurePosixPath("/tmp/xp2p-client-deploy.log")
SERVER_DEPLOY_LOG = PurePosixPath("/tmp/xp2p-server-deploy.log")
DEPLOY_PORT = "62125"
TROJAN_PORT = "58601"
LOG_WAIT_TIMEOUT = 30
CLIENT_DIAG_PORT = "62023"
SERVER_DIAG_PORT = "62022"
SERVICE_START_TIMEOUT = 30


def _runner(host: Host):
    def _run(*args: str, check: bool = False):
        result = openwrt_env.run_xp2p(host, *args)
        if check and result.rc != 0:
            pytest.fail(
                "xp2p command failed "
                f"(exit {result.rc}).\nSTDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
            )
        return result

    return _run


@pytest.mark.host
@pytest.mark.linux
@pytest.mark.parametrize(
    "client_extra_args, expected_tun_enabled",
    [
        (None, True),
        (["--mode", "proxy"], False),
    ],
)
def test_openwrt_client_deploy_end_to_end(
    openwrt_server_host,
    openwrt_client_host,
    xp2p_openwrt_ipk,
    client_extra_args,
    expected_tun_enabled,
):
    server_runner = _runner(openwrt_server_host)
    client_runner = _runner(openwrt_client_host)

    helpers.cleanup_client_install(openwrt_client_host, client_runner)
    helpers.cleanup_server_install(openwrt_server_host, server_runner)
    helpers.dump_install_dirs(openwrt_client_host, "client deploy after cleanup")
    helpers.dump_install_dirs(openwrt_server_host, "client deploy after cleanup")

    openwrt_env.install_ipk_on_host(openwrt_server_host, xp2p_openwrt_ipk, force=True)
    openwrt_env.install_ipk_on_host(openwrt_client_host, xp2p_openwrt_ipk, force=True)
    for host, runner in (
        (openwrt_server_host, server_runner),
        (openwrt_client_host, client_runner),
    ):
        runner("client", "service", "stop")
        runner("server", "service", "stop")
        host.run("/etc/init.d/xp2p-client disable >/dev/null 2>&1 || true")
        host.run("/etc/init.d/xp2p-server disable >/dev/null 2>&1 || true")
        openwrt_env.run_guest_script(host, "scripts/linux/kill_xp2p_processes.sh")
    helpers.dump_install_dirs(openwrt_client_host, "client deploy after install")
    helpers.dump_install_dirs(openwrt_server_host, "client deploy after install")

    client_ip = _detect_host_ipv4(openwrt_client_host)
    server_ip = _detect_host_ipv4(openwrt_server_host)
    trojan_user = "deploy-suite@example.com"
    trojan_password = "deploy-pass-123"

    for host, log_path in (
        (openwrt_client_host, CLIENT_DEPLOY_LOG),
        (openwrt_server_host, SERVER_DEPLOY_LOG),
    ):
        helpers.remove_path(host, log_path)
        helpers.remove_path(host, helpers.HEARTBEAT_STATE_FILE)
        openwrt_env.run_guest_script(host, "scripts/linux/kill_xp2p_processes.sh")

    client_pid = None
    server_pid = None
    try:
        client_pid = _start_client_deploy(
            openwrt_client_host,
            log_path=CLIENT_DEPLOY_LOG,
            remote_host=server_ip,
            deploy_port=DEPLOY_PORT,
            trojan_user=trojan_user,
            trojan_password=trojan_password,
            trojan_port=TROJAN_PORT,
            extra_args=client_extra_args,
        )
        link = _wait_for_client_link(openwrt_client_host, CLIENT_DEPLOY_LOG)
        assert link.startswith("trojan://"), "xp2p client deploy did not emit connection link"

        server_pid = _start_server_deploy(
            openwrt_server_host,
            log_path=SERVER_DEPLOY_LOG,
            listen_addr=f":{DEPLOY_PORT}",
            deploy_link=link,
        )

        _wait_for_log_phrases(
            openwrt_server_host,
            SERVER_DEPLOY_LOG,
            [
                "server deploy: manifest decrypted",
                "server deploy: starting xray-core",
            ],
            timeout=LOG_WAIT_TIMEOUT,
        )
        _wait_for_log_phrases(
            openwrt_client_host,
            CLIENT_DEPLOY_LOG,
            [
                "client deploy: connection link received",
                "client deploy: local install completed",
                "client deploy: completed",
            ],
            timeout=LOG_WAIT_TIMEOUT,
        )
        helpers.wait_for_apply_request(openwrt_client_host, timeout_seconds=LOG_WAIT_TIMEOUT)
        helpers.wait_for_apply_request(openwrt_server_host, timeout_seconds=LOG_WAIT_TIMEOUT)

        _assert_internet_access(openwrt_client_host)

        _assert_link_matches(
            link,
            host=server_ip,
            trojan_port=TROJAN_PORT,
            trojan_user=trojan_user,
            trojan_password=trojan_password,
        )
        _assert_client_install_artifacts(
            openwrt_client_host,
            server_ip,
            trojan_user,
            trojan_password,
            deploy_link=link,
            deploy_log_path=CLIENT_DEPLOY_LOG,
        )
        _assert_client_state(openwrt_client_host, server_ip)
        desired = helpers.read_preferred_client_config(openwrt_client_host)
        assert desired.get("tun_enabled") is expected_tun_enabled
        _assert_client_routing(openwrt_client_host, server_ip)

        for host, runner in (
            (openwrt_client_host, client_runner),
            (openwrt_server_host, server_runner),
        ):
            runner("client", "service", "stop")
            runner("server", "service", "stop")
            host.run("/etc/init.d/xp2p-client disable >/dev/null 2>&1 || true")
            host.run("/etc/init.d/xp2p-server disable >/dev/null 2>&1 || true")
            openwrt_env.run_guest_script(host, "scripts/linux/kill_xp2p_processes.sh")

        _wait_for_port_closed(openwrt_client_host, CLIENT_DIAG_PORT, timeout=SERVICE_START_TIMEOUT)
        _wait_for_port_closed(openwrt_server_host, SERVER_DIAG_PORT, timeout=SERVICE_START_TIMEOUT)
        client_runner("client", "service", "start", check=True)
        server_runner("server", "service", "start", check=True)
        if not _wait_for_port_open(openwrt_client_host, CLIENT_DIAG_PORT, timeout=SERVICE_START_TIMEOUT):
            helpers.dump_logs(openwrt_client_host, "client deploy client")
            helpers.dump_logs(openwrt_server_host, "client deploy server")
            pytest.fail(f"Port {CLIENT_DIAG_PORT} did not open within {SERVICE_START_TIMEOUT}s")
        if not _wait_for_port_open(openwrt_server_host, SERVER_DIAG_PORT, timeout=SERVICE_START_TIMEOUT):
            helpers.dump_logs(openwrt_client_host, "client deploy client")
            helpers.dump_logs(openwrt_server_host, "client deploy server")
            pytest.fail(f"Port {SERVER_DIAG_PORT} did not open within {SERVICE_START_TIMEOUT}s")
        helpers.wait_for_apply_request_clear(openwrt_client_host, timeout_seconds=LOG_WAIT_TIMEOUT)
        helpers.wait_for_apply_request_clear(openwrt_server_host, timeout_seconds=LOG_WAIT_TIMEOUT)

        try:
            expected_tag = helpers.expected_proxy_tag(server_ip)

            deadline = time.time() + 30.0
            last_state = None
            while time.time() < deadline:
                last_state = helpers.wait_for_heartbeat_state(
                    openwrt_client_host,
                    timeout_seconds=2.0,
                    poll_interval=0.5,
                )
                try:
                    helpers.assert_heartbeat_entry(last_state, expected_tag, host=server_ip)
                    break
                except AssertionError:
                    time.sleep(1.0)
            else:
                raise AssertionError(
                    f"Heartbeat entry for {expected_tag}@{server_ip} did not appear within 30s.\n"
                    f"Last heartbeat state: {last_state}"
                )

            state_output = client_runner(
                "client",
                "state",
                "--json",
                "--path",
                helpers.INSTALL_ROOT.as_posix(),
                check=True,
            ).stdout or ""
            rows = tunnel_common.parse_state_result(state_output)
            tags = {row.get("TAG") for row in rows}
            hosts = {row.get("HOST") for row in rows}
            assert expected_tag in tags
            assert server_ip in hosts
        except AssertionError:
            helpers.dump_logs(openwrt_client_host, "client deploy client")
            helpers.dump_logs(openwrt_server_host, "client deploy server")
            helpers.dump_install_dirs(openwrt_client_host, "client deploy client failure")
            helpers.dump_install_dirs(openwrt_server_host, "client deploy server failure")
            raise
    finally:
        if client_pid:
            openwrt_env.stop_process(openwrt_client_host, client_pid)
        if server_pid:
            openwrt_env.stop_process(openwrt_server_host, server_pid)
        for host in (openwrt_client_host, openwrt_server_host):
            openwrt_env.run_guest_script(host, "scripts/linux/kill_xp2p_processes.sh")
        helpers.cleanup_client_install(openwrt_client_host, client_runner)
        helpers.cleanup_server_install(openwrt_server_host, server_runner)
        for host, log_path in (
            (openwrt_client_host, CLIENT_DEPLOY_LOG),
            (openwrt_server_host, SERVER_DEPLOY_LOG),
    ):
            helpers.remove_path(host, log_path)
            helpers.remove_path(host, helpers.HEARTBEAT_STATE_FILE)


@pytest.mark.host
@pytest.mark.linux
def test_openwrt_server_deploy_falls_back_to_self_signed_on_invalid_cert(
    openwrt_server_host,
    openwrt_client_host,
    xp2p_openwrt_ipk,
):
    server_runner = _runner(openwrt_server_host)
    client_runner = _runner(openwrt_client_host)

    openwrt_env.install_ipk_on_host(openwrt_server_host, xp2p_openwrt_ipk, force=True)
    openwrt_env.install_ipk_on_host(openwrt_client_host, xp2p_openwrt_ipk, force=True)

    helpers.cleanup_client_install(openwrt_client_host, client_runner)
    helpers.cleanup_server_install(openwrt_server_host, server_runner)

    server_ip = _detect_host_ipv4(openwrt_server_host)
    trojan_user = "deploy-invalid-cert@example.com"
    trojan_password = "deploy-invalid-cert-pass"
    bad_cert = PurePosixPath("/tmp/xp2p-invalid-cert.pem")
    bad_key = PurePosixPath("/tmp/xp2p-invalid-key.pem")

    for host, log_path in (
        (openwrt_client_host, CLIENT_DEPLOY_LOG),
        (openwrt_server_host, SERVER_DEPLOY_LOG),
    ):
        _remove_path(host, log_path)
        _remove_path(host, helpers.HEARTBEAT_STATE_FILE)
        openwrt_env.run_guest_script(host, "scripts/linux/kill_xp2p_processes.sh")
        _remove_path(host, bad_cert)
        _remove_path(host, bad_key)

    client_pid = None
    server_pid = None
    try:
        client_pid = _start_client_deploy(
            openwrt_client_host,
            log_path=CLIENT_DEPLOY_LOG,
            remote_host=server_ip,
            deploy_port=DEPLOY_PORT,
            trojan_user=trojan_user,
            trojan_password=trojan_password,
            trojan_port=TROJAN_PORT,
        )
        link = _wait_for_client_link(openwrt_client_host, CLIENT_DEPLOY_LOG)

        server_pid = _start_server_deploy_with_args(
            openwrt_server_host,
            log_path=SERVER_DEPLOY_LOG,
            listen_addr=f":{DEPLOY_PORT}",
            deploy_link=link,
            extra_args=[
                f"XP2P_SERVER_CERTIFICATE={bad_cert.as_posix()}",
                f"XP2P_SERVER_KEY={bad_key.as_posix()}",
            ],
        )

        _wait_for_log_phrases(
            openwrt_server_host,
            SERVER_DEPLOY_LOG,
            [
                "server deploy: manifest decrypted",
                "server deploy: certificate validation failed, using self-signed",
                "server deploy: starting xray-core",
            ],
            timeout=LOG_WAIT_TIMEOUT,
        )
        _wait_for_log_phrase(
            openwrt_client_host,
            CLIENT_DEPLOY_LOG,
            "client deploy: local install completed",
            timeout=LOG_WAIT_TIMEOUT,
        )

        cert_path = PurePosixPath("/etc/xp2p/tls/server/cert.pem")
        key_path = PurePosixPath("/etc/xp2p/tls/server/key.pem")
        assert helpers.path_exists(openwrt_server_host, cert_path), f"Expected cert at {cert_path}"
        assert helpers.path_exists(openwrt_server_host, key_path), f"Expected key at {key_path}"

        helpers.ensure_service_running(openwrt_server_host, "server")
        helpers.wait_for_apply_request_clear(openwrt_server_host, timeout_seconds=60.0)
        helpers.wait_for_live_config(openwrt_server_host, "server")
        inbounds = helpers.read_live_json(openwrt_server_host, helpers.SERVER_CONFIG_DIR / "inbounds.json")
        trojan = _find_trojan_inbound(inbounds)
        tls_settings = trojan.get("streamSettings", {}).get("tlsSettings", {})
        assert "allowInsecure" not in tls_settings
        certificates = tls_settings.get("certificates", [])
        assert certificates, "Expected TLS certificates after deploy fallback"
        primary = certificates[0]
        assert primary.get("certificateFile") == cert_path.as_posix()
        assert primary.get("keyFile") == key_path.as_posix()
    finally:
        if client_pid:
            openwrt_env.stop_process(openwrt_client_host, client_pid)
        if server_pid:
            openwrt_env.stop_process(openwrt_server_host, server_pid)
        for host in (openwrt_client_host, openwrt_server_host):
            openwrt_env.run_guest_script(host, "scripts/linux/kill_xp2p_processes.sh")
        helpers.cleanup_client_install(openwrt_client_host, client_runner)
        helpers.cleanup_server_install(openwrt_server_host, server_runner)
        for host, log_path in (
            (openwrt_client_host, CLIENT_DEPLOY_LOG),
            (openwrt_server_host, SERVER_DEPLOY_LOG),
    ):
            _remove_path(host, log_path)
            _remove_path(host, helpers.HEARTBEAT_STATE_FILE)


def _start_client_deploy(
    host: Host,
    *,
    log_path: PurePosixPath,
    remote_host: str,
    deploy_port: str,
    trojan_user: str,
    trojan_password: str,
    trojan_port: str,
    extra_args: list[str] | None = None,
) -> int:
    args = [
        "scripts/openwrt/start_xp2p_client_deploy.sh",
        log_path.as_posix(),
        remote_host,
        deploy_port,
        trojan_user,
        trojan_password,
        trojan_port,
    ]
    if extra_args:
        args.extend(extra_args)
    args.extend(default_communication_args(args))
    result = openwrt_env.run_guest_script(host, *args)
    if result.rc != 0:
        pytest.fail(
            "Failed to start xp2p client deploy.\n"
            f"STDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        )
    pid = _extract_marker(result.stdout, "__XP2P_PID__=")
    if not pid:
        pytest.fail(
            "xp2p client deploy script did not emit PID marker.\n"
            f"STDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        )
    return int(pid)


def _start_server_deploy(host: Host, *, log_path: PurePosixPath, listen_addr: str, deploy_link: str) -> int:
    return _start_server_deploy_with_args(
        host,
        log_path=log_path,
        listen_addr=listen_addr,
        deploy_link=deploy_link,
    )


def _start_server_deploy_with_args(
    host: Host,
    *,
    log_path: PurePosixPath,
    listen_addr: str,
    deploy_link: str,
    extra_args: list[str] | None = None,
) -> int:
    args = [
        "scripts/openwrt/start_xp2p_server_deploy.sh",
        log_path.as_posix(),
        listen_addr,
        deploy_link,
    ]
    if extra_args:
        args.extend(extra_args)
    result = openwrt_env.run_guest_script(host, *args)
    if result.rc != 0:
        pytest.fail(
            "Failed to start xp2p server deploy.\n"
            f"STDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        )
    pid = _extract_marker(result.stdout, "__XP2P_PID__=")
    if not pid:
        pytest.fail(
            "xp2p server deploy script did not emit PID marker.\n"
            f"STDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        )
    return int(pid)


def _pinned_peer_cert_sha256_from_link(link: str) -> str | None:
    parsed = parse.urlparse(link)
    query = parse.parse_qs(parsed.query)
    values = query.get("pinnedPeerCertSha256") or []
    if not values:
        return None
    if len(values) != 1 or not values[0]:
        raise AssertionError(f"pinnedPeerCertSha256 invalid: {query}")
    return values[0]


def _received_trojan_link_from_deploy_log(host: Host, log_path: PurePosixPath) -> str | None:
    text = _read_text(host, log_path)
    for line in text.splitlines():
        if "client deploy: connection link received" not in line:
            continue
        if "link:" not in line:
            continue
        return line.split("link:", 1)[1].strip()
    return None


def _assert_client_install_artifacts(
    host: Host,
    server_ip: str,
    user: str,
    password: str,
    *,
    deploy_link: str,
    deploy_log_path: PurePosixPath,
) -> None:
    assert helpers.path_exists(host, helpers.CLIENT_CONFIG_DIR), "client config directory missing after deploy"
    state = helpers.read_preferred_client_config(host)
    endpoints = state.get("endpoints", []) or []
    received_link = _received_trojan_link_from_deploy_log(host, deploy_log_path)
    expected_pin = _pinned_peer_cert_sha256_from_link(received_link or deploy_link)
    for endpoint in endpoints:
        if not isinstance(endpoint, dict):
            continue
        if (endpoint.get("hostname") or endpoint.get("address")) != server_ip:
            continue
        assert endpoint.get("password") == password
        assert endpoint.get("user") == user
        assert endpoint.get("server_name") == server_ip
        actual_pin = (endpoint.get("pinned_peer_cert_sha256") or "").strip()
        if expected_pin is not None:
            assert actual_pin == expected_pin
        assert (endpoint.get("verify_peer_cert_by_name") or "") == server_ip
        return
    raise AssertionError(f"Endpoint for {server_ip} not found: {endpoints}")


def _assert_client_state(host: Host, server_ip: str) -> None:
    state = helpers.read_preferred_client_config(host)
    recorded_hosts = {entry.get("hostname") for entry in state.get("endpoints", [])}
    assert recorded_hosts == {server_ip}, f"Unexpected endpoint entries recorded: {recorded_hosts}"


def _assert_client_routing(host: Host, server_ip: str) -> None:
    helpers.ensure_service_running(host, "client")
    helpers.wait_for_apply_request_clear(host, timeout_seconds=60.0)
    helpers.wait_for_live_config(host, "client")
    routing = helpers.read_live_json(host, helpers.CLIENT_CONFIG_DIR / "routing.json")
    helpers.assert_routing_rule(routing, server_ip)


def _assert_internet_access(host: Host) -> None:
    result = openwrt_env.run_guest_script(host, "scripts/openwrt/check_internet_openwrt.sh")
    if result.rc != 0:
        pytest.fail(
            "Client internet check failed.\n"
            f"STDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        )


def _read_text(host: Host, path: PurePosixPath) -> str:
    result = openwrt_env.run_guest_script(host, "scripts/linux/read_file.sh", path.as_posix())
    if result.rc != 0:
        pytest.fail(
            f"Failed to read remote text {path} (exit {result.rc}).\n"
            f"STDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        )
    return result.stdout or ""


def _read_json(host: Host, path: PurePosixPath) -> dict:
    content = _read_text(host, path)
    try:
        return json.loads(content)
    except json.JSONDecodeError as exc:
        pytest.fail(f"Failed to parse JSON from {path}: {exc}\nContent:\n{content}")


def _path_exists(host: Host, path: PurePosixPath) -> bool:
    result = openwrt_env.run_guest_script(host, "scripts/linux/path_exists.sh", path.as_posix())
    if result.rc == 0:
        return True
    if result.rc == 3:
        return False
    pytest.fail(
        f"Failed to check path {path} (exit {result.rc}).\n"
        f"STDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
    )


def _remove_path(host: Host, path: PurePosixPath) -> None:
    result = openwrt_env.run_guest_script(host, "scripts/linux/remove_path.sh", path.as_posix())
    if result.rc not in (0, 3):
        pytest.fail(
            f"Failed to remove path {path} (exit {result.rc}).\n"
            f"STDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        )


def _find_trojan_inbound(data: dict) -> dict:
    for inbound in data.get("inbounds", []):
        if inbound.get("protocol") == "trojan":
            return inbound
    raise AssertionError("Expected trojan inbound in server configuration")


def _wait_for_client_link(host: Host, log_path: PurePosixPath) -> str:
    def _extract_link(text: str) -> str | None:
        for line in text.splitlines():
            if "client deploy: link generated" in line and "link:" in line:
                return line.split("link:", 1)[1].strip()
        return None

    link = _wait_for_log_value(
        host,
        log_path,
        extractor=_extract_link,
        description="xp2p client deploy link",
        timeout=LOG_WAIT_TIMEOUT,
    )
    if not link:
        pytest.fail("xp2p client deploy log did not include a deploy link")
    return link


def _assert_link_matches(
    link: str,
    *,
    host: str,
    trojan_port: str,
    trojan_user: str,
    trojan_password: str,
) -> None:
    parsed = parse.urlparse(link)
    assert parsed.scheme == "trojan", f"unexpected scheme in link: {parsed.scheme}"
    assert parsed.hostname == host, f"unexpected host in link (got {parsed.hostname}, want {host})"
    assert parsed.port == int(trojan_port), f"unexpected port in link (got {parsed.port}, want {trojan_port})"
    assert parsed.username == trojan_password, "password is not in link userinfo"
    fragment = parse.unquote(parsed.fragment or "")
    assert fragment == trojan_user, f"user fragment mismatch (got {fragment}, want {trojan_user})"
    query = parse.parse_qs(parsed.query)
    assert query.get("deploy_version") == ["2"], f"deploy_version missing/mismatch: {query}"
    install_dir = query.get("install_dir")
    if install_dir is not None:
        assert install_dir == [helpers.INSTALL_ROOT.as_posix()], f"install_dir mismatch: {query}"
    assert query.get("security") == ["tls"], f"security param missing: {query}"
    assert query.get("sni") == [host], f"sni mismatch (got {query.get('sni')}, want {host})"
    pin_values = query.get("pinnedPeerCertSha256") or []
    if pin_values:
        assert len(pin_values) == 1 and pin_values[0], f"pinnedPeerCertSha256 invalid: {query}"
        assert query.get("verifyPeerCertByName") == [host], (
            f"verifyPeerCertByName mismatch (got {query.get('verifyPeerCertByName')}, want {host})"
        )
    else:
        assert not query.get("verifyPeerCertByName"), f"verifyPeerCertByName unexpected: {query}"


def _wait_for_log_phrase(host: Host, path: PurePosixPath, phrase: str, *, timeout: int) -> None:
    _wait_for_log_phrases(host, path, [phrase], timeout=timeout)


def _wait_for_log_phrases(
    host: Host,
    path: PurePosixPath,
    phrases: list[str],
    *,
    timeout: int,
) -> None:
    expected_variants = []
    for phrase in phrases:
        expected_variants.append(phrase)
        expected_variants.append(f"{phrase}")

    def _matcher(text: str) -> bool | None:
        for variant in expected_variants:
            if variant not in text:
                return None
        return True

    description = ", ".join(f"'{phrase}'" for phrase in phrases)
    _wait_for_log_value(
        host,
        path,
        extractor=_matcher,
        description=f"{description} in {path}",
        timeout=timeout,
    )


def _wait_for_log_value(
    host: Host,
    path: PurePosixPath,
    *,
    extractor,
    description: str,
    timeout: int,
):
    deadline = time.time() + timeout
    last_text = ""
    while time.time() < deadline:
        text = _read_optional_log(host, path)
        if text:
            value = extractor(text)
            if value:
                return value
            last_text = text
        time.sleep(1)
    tail = "\n".join((last_text or "").splitlines()[-30:])
    pytest.fail(f"Timed out waiting for {description}. Recent log tail:\n{tail}")


def _read_optional_log(host: Host, path: PurePosixPath) -> str:
    if not _path_exists(host, path):
        return ""
    return _read_text(host, path)


def _wait_for_port_closed(host: Host, port: str, *, timeout: int) -> None:
    deadline = time.time() + timeout
    while time.time() < deadline:
        result = host.run(f"netstat -lnptu 2>/dev/null | grep -q ':{port} '")
        if result.rc != 0:
            return
        time.sleep(1)
    listeners = host.run(f"netstat -lnptu 2>/dev/null | grep ':{port} ' || true")
    ps_output = host.run("ps w | grep -E 'xp2p|xray' | grep -v grep || true")
    pytest.fail(
        f"Port {port} did not close within {timeout}s.\n"
        f"Listeners:\n{listeners.stdout}\n{listeners.stderr}\n"
        f"Processes:\n{ps_output.stdout}\n{ps_output.stderr}"
    )


def _wait_for_port_open(host: Host, port: str, *, timeout: int) -> bool:
    deadline = time.time() + timeout
    while time.time() < deadline:
        result = host.run(f"netstat -lnptu 2>/dev/null | grep -q ':{port} '")
        if result.rc == 0:
            return True
        time.sleep(1)
    return False


def _extract_marker(output: str | None, marker: str) -> str | None:
    for raw in (output or "").splitlines():
        line = raw.strip()
        if line.startswith(marker):
            return line[len(marker) :].strip()
    return None


def _detect_host_ipv4(host: Host) -> str:
    result = openwrt_env.run_guest_script(host, "scripts/linux/get_primary_ipv4.sh")
    if result.rc != 0:
        pytest.fail(
            "Failed to detect IPv4 addresses.\n"
            f"STDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        )
    addresses = [line.strip() for line in (result.stdout or "").splitlines() if line.strip()]
    if not addresses:
        pytest.fail("No IPv4 addresses found on host")
    for addr in addresses:
        if not addr.startswith("10.0.2."):
            return addr
    return addresses[0]


def _write_server_config(
    host: Host,
    *,
    certificate: PurePosixPath | None = None,
    key: PurePosixPath | None = None,
) -> None:
    lines = ["[server]"]
    if certificate is not None:
        lines.append(f'certificate = "{certificate.as_posix()}"')
    if key is not None:
        lines.append(f'key = "{key.as_posix()}"')
    helpers.write_text(host, helpers.SERVER_CONFIG_FILE, "\n".join(lines) + "\n")
