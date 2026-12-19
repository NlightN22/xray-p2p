from __future__ import annotations

import json

import pytest

from . import _helpers as helpers
from . import _runtime_disable as runtime
from . import _three_x_ui_xhttp as lab
from . import env as linux_env
from ._external_subscription_3xui import CONTAINER, FIXTURE_DIR, cleanup_3xui
from ._process import stop_process
from ._runtime_api_readiness import wait_for_runtime_api


pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]
CASES = [("trojan-baseline", 16446, "xp2pcomparetrojan", False),
         ("trojan-mux128", 16446, "xp2pcomparetrojan", True),
         ("xhttp-xmux1", 16445, "xp2pcomparexhttp", True)]


@pytest.fixture(scope="module")
def comparison_panel(aux_host, server_host):
    pid = None
    try:
        lab.checked(aux_host, f"sudo -n sh {FIXTURE_DIR}/reset.sh")
        lab.checked(aux_host, f"cd {FIXTURE_DIR} && sudo -n docker-compose up -d")
        configured = aux_host.run(f"sudo -n python3 {lab.GUEST}/three_x_ui_xhttp_fixture.py configure")
        (lab.report_root() / "panel-configuration-command.log").write_text(
            (configured.stdout or "") + (configured.stderr or ""), encoding="utf-8", newline="\n",
        )
        assert configured.rc == 0, configured.stderr
        lab.save_json("panel-inbounds.json", json.loads(configured.stdout))
        generated = lab.checked(aux_host, f"sudo -n docker exec {CONTAINER} cat /app/bin/config.json")
        panel_live = json.loads(generated.stdout)
        lab.save_json("panel-live-xray.json", panel_live)
        expected_rule = json.loads(configured.stdout)["echo_routing_exception"]
        assert expected_rule in panel_live["routing"]["rules"], "Panel template was not applied to running Xray"
        panel = lab.checked(aux_host, f"sudo -n docker exec {CONTAINER} /app/x-ui -v").stdout
        core = lab.checked(aux_host, f"sudo -n docker exec {CONTAINER} /app/bin/xray-linux-amd64 version").stdout
        assert "2.8.11" in panel and "26.2.6" in core
        lab.save_json("panel-versions.json", {"panel": panel.strip(), "xray": core.strip()})
        pid = lab.start_echo(server_host)
        yield
    except BaseException:
        logs = aux_host.run(f"sudo -n docker logs --tail 160 {CONTAINER}")
        (lab.report_root() / "panel-setup-failure.log").write_text(
            (logs.stdout or "") + (logs.stderr or ""), encoding="utf-8", newline="\n",
        )
        inspected = aux_host.run(f"sudo -n docker inspect {CONTAINER}")
        (lab.report_root() / "panel-setup-inspect.json").write_text(
            inspected.stdout or "", encoding="utf-8", newline="\n",
        )
        raise
    finally:
        if pid is not None:
            stop_process(server_host, pid)
        cleanup_3xui(aux_host)


@pytest.mark.parametrize("name,port,source,mux", CASES, ids=[case[0] for case in CASES])
def test_3xui_transport_connections(
    client_host, aux_host, xp2p_client_runner, comparison_panel, name, port, source, mux,
):
    run = xp2p_client_runner
    try:
        url = f"http://{lab.HUB}:2096/sub/{source}"
        added = run("client", "subscription", "add", "comparison", url, "--allow-http", check=True)
        assert added.rc == 0
        lab.set_mux_input(client_host, mux)
        desired = helpers.read_pending_client_config(client_host)
        endpoints = desired.get("endpoints") or []
        assert len(endpoints) == 1
        endpoint = endpoints[0]
        if name == "xhttp-xmux1":
            assert endpoint["profile"] == "vless-xhttp-tls"
            assert endpoint["xhttp"]["mode"] == "stream-one"
            assert endpoint["xhttp"]["max_connections"] == 1
        source_bytes = helpers.read_text(client_host, helpers.CLIENT_CONFIG_FILE)
        versions = {
            "xp2p": run("--version", check=True).stdout.strip(),
            "client_xray": lab.checked(client_host, "/etc/xp2p/bin/xray version").stdout.strip(),
        }
        installed = linux_env.ensure_xp2p_installed_cached(linux_env.DEFAULT_CLIENT, client_host)
        pin = json.loads((linux_env.REPO_ROOT / "go/internal/xray/pinned.json").read_text())["version"]
        assert versions["xp2p"] == installed["installed"]
        assert pin in versions["client_xray"]
        lab.save_json("client-versions.json", versions)
        results = []
        for streams in (32, 128):
            case = f"{name}-n{streams}"
            runtime.start_service(client_host, run, "client")
            live = runtime.wait_for_live_xray(client_host, "client")
            wait_for_runtime_api(client_host, live)
            outbound = next(o for o in live["outbounds"] if o["tag"] == endpoint["tag"])
            assert outbound["streamSettings"]["security"] == "tls"
            if name == "xhttp-xmux1":
                assert not outbound.get("mux", {}).get("enabled", False)
                stream = outbound["streamSettings"]
                assert stream["network"] == "xhttp" and stream["tlsSettings"]["alpn"] == ["h2"]
                assert stream["xhttpSettings"]["xmux"]["maxConnections"] == 1
                assert stream["xhttpSettings"]["mode"] == "stream-one"
            else:
                assert outbound["mux"]["enabled"] is mux
                if mux:
                    assert outbound["mux"]["concurrency"] == 128
            parsed = lab.checked(client_host, f"sudo -n /etc/xp2p/bin/xray run -test -config {helpers.CLIENT_LIVE_DIR}/xray.json")
            assert parsed.rc == 0
            measured = lab.load(client_host, port, streams)
            measured.update(profile=name, panel_port=port)
            lab.save_json(case + ".json", measured)
            lab.save_client_artifacts(client_host, case)
            assert measured["successful_streams"] == streams
            assert measured["established_min"] >= 1
            assert measured["application_retries"] == 0
            assert helpers.read_text(client_host, helpers.CLIENT_CONFIG_FILE) == source_bytes
            results.append(measured)
            runtime.stop_service(run, "client")
        lab.save_json(name + "-summary.json", results)
        if name == "trojan-baseline":
            assert all(r["established_min"] >= r["streams"] for r in results)
        else:
            assert all(r["established_max"] < r["streams"] for r in results)
    except BaseException:
        helpers.dump_failure_state(client_host, "3xui-xhttp-client")
        helpers.dump_failure_state(aux_host, "3xui-xhttp-panel")
        panel_log = aux_host.run(f"sudo -n docker logs --tail 120 {CONTAINER}")
        (lab.report_root() / (name + "-panel-failure.log")).write_text(
            (panel_log.stdout or "") + (panel_log.stderr or ""), encoding="utf-8", newline="\n",
        )
        raise
    finally:
        runtime.stop_service(run, "client")
