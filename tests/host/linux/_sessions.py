from __future__ import annotations

from contextlib import contextmanager
from pathlib import Path, PurePosixPath

from testinfra.host import Host

from ._guest_scripts import run_guest_script
from ._guest_scripts import run_guest_script_with_env
from ._process import stop_process
from ._util import _install_marker, _posix


@contextmanager
def xp2p_run_session(
    host: Host,
    role: str,
    install_dir: str | Path | PurePosixPath,
    config_dir: str,
    *,
    runtime_metrics_file: str = "",
    test_heartbeat_interval: str = "",
    process_env: dict[str, str] | None = None,
):
    install_arg = _posix(install_dir)
    args = ("scripts/linux/start_xp2p_run.sh", role, install_arg, config_dir)
    if runtime_metrics_file or test_heartbeat_interval or process_env:
        environment = dict(process_env or {})
        if runtime_metrics_file:
            environment.update(
                {
                    "XP2P_RUNTIME_METRICS_FILE": runtime_metrics_file,
                    "XP2P_RUNTIME_METRICS_INTERVAL": "1s",
                }
            )
        if test_heartbeat_interval:
            environment.update(
                {
                    "XP2P_TEST_MODE": "1",
                    "XP2P_TEST_HEARTBEAT_INTERVAL": test_heartbeat_interval,
                }
            )
        result = run_guest_script_with_env(
            host,
            args[0],
            environment,
            *args[1:],
        )
    else:
        result = run_guest_script(host, *args)
    if result.rc != 0:
        raise RuntimeError(
            f"Failed to start xp2p {role} run (exit {result.rc}).\nSTDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        )
    pid_value = _install_marker("__XP2P_PID__=", result.stdout)
    if not pid_value:
        raise RuntimeError(
            f"xp2p {role} run script did not emit PID marker.\nSTDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        )
    try:
        yield {"pid": int(pid_value)}
    except BaseException:
        from ._helpers import dump_failure_state

        dump_failure_state(host, f"{role}-run-session")
        log = host.run(f"sudo -n tail -n 100 /tmp/xp2p-{role}-run.log")
        print(f"{role} session log:\n{log.stdout}\n{log.stderr}")
        raise
    finally:
        stop_process(host, pid_value)


@contextmanager
def xp2p_run_session_with_env(
    host: Host,
    role: str,
    install_dir: str | Path | PurePosixPath,
    config_dir: str,
    *,
    allow_mismatch: bool = False,
    auto_install: bool = True,
):
    install_arg = _posix(install_dir)
    allow_arg = "1" if allow_mismatch else "0"
    auto_arg = "1" if auto_install else "0"
    result = run_guest_script(
        host,
        "scripts/linux/start_xp2p_run_with_env.sh",
        role,
        install_arg,
        config_dir,
        allow_arg,
        auto_arg,
    )
    if result.rc != 0:
        raise RuntimeError(
            f"Failed to start xp2p {role} run with env (exit {result.rc}).\n"
            f"STDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        )
    pid_value = _install_marker("__XP2P_PID__=", result.stdout)
    if not pid_value:
        raise RuntimeError(
            f"xp2p {role} run script did not emit PID marker.\nSTDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        )
    try:
        yield {"pid": int(pid_value)}
    finally:
        stop_process(host, pid_value)
