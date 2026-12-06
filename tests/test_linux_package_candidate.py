import pytest

from tests.host.linux import _credential_migration_upgrade as upgrade


def test_upgrade_uses_explicit_candidate_instead_of_cached_artifact(tmp_path, monkeypatch):
    artifacts = tmp_path / "build" / "deb" / "artifacts"
    artifacts.mkdir(parents=True)
    (artifacts / "xp2p_0.2.9_amd64.deb").write_bytes(b"stale")
    candidate = tmp_path / "candidate.deb"
    candidate.write_bytes(b"release candidate")
    monkeypatch.setattr(upgrade, "REPO_ROOT", tmp_path)
    monkeypatch.setattr(upgrade, "DEB_ROOT", artifacts.parent)
    monkeypatch.setenv("XP2P_TEST_DEB_PACKAGE", "candidate.deb")

    assert upgrade.current_candidate_deb() == candidate.resolve()


def test_missing_explicit_candidate_cannot_fall_back_to_cached_artifact(tmp_path, monkeypatch):
    artifacts = tmp_path / "artifacts"
    artifacts.mkdir()
    (artifacts / "xp2p_0.2.9_amd64.deb").write_bytes(b"stale")
    monkeypatch.setattr(upgrade, "DEB_ROOT", artifacts.parent)
    monkeypatch.setenv("XP2P_TEST_DEB_PACKAGE", str(tmp_path / "missing.deb"))

    with pytest.raises(AssertionError, match="XP2P_TEST_DEB_PACKAGE is missing"):
        upgrade.current_candidate_deb()
