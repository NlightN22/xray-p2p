import pytest

from scripts.publish.pages_limits import check_size, prune_architectures


def test_pruning_removes_only_unsupported_managed_architectures(tmp_path):
    for name in ("24.10.3/x86_64", "24.10.3/mips_24kc", "docs/reference"):
        directory = tmp_path / name
        directory.mkdir(parents=True)
        (directory / "file").write_bytes(b"content")
    assert prune_architectures(tmp_path, ["24.10.3"], ["x86_64"]) == 1
    assert (tmp_path / "24.10.3/x86_64/file").is_file()
    assert (tmp_path / "docs/reference/file").is_file()
    assert not (tmp_path / "24.10.3/mips_24kc").exists()


def test_pruning_rejects_paths_outside_generated_release_tree(tmp_path):
    with pytest.raises(ValueError, match="invalid managed release directory"):
        prune_architectures(tmp_path, ["../outside"], [])


def test_size_gate_rejects_content_above_publication_limit(tmp_path):
    (tmp_path / "content").write_bytes(b"1234")
    assert check_size(tmp_path, 4) == 4
    with pytest.raises(ValueError, match="4 bytes; maximum is 3"):
        check_size(tmp_path, 3)
