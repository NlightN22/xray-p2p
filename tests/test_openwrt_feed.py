from pathlib import Path

import yaml

from scripts.publish.openwrt_feed import assemble_to_pages

MANIFEST = Path(__file__).resolve().parents[1] / "openwrt" / "feed-manifest.yml"


def test_packages_are_stored_once_for_all_releases(tmp_path):
    manifest = yaml.safe_load(MANIFEST.read_text(encoding="utf-8"))
    inputs = tmp_path / "inputs" / "openwrt" / "staging" / "stable"
    inputs.mkdir(parents=True)
    pages = tmp_path / "pages"
    release, arch = manifest["releases"][0], manifest["arches"][0]
    name = f"xp2p_1.2.3-1_{arch}.ipk"
    (inputs / name).write_bytes(b"package")
    stale = pages / release / arch / f"xp2p_1.2.2-1_{arch}.ipk"
    stale.parent.mkdir(parents=True)
    stale.write_bytes(b"old copy")

    assemble_to_pages(manifest_path=MANIFEST, inputs_root=tmp_path / "inputs",
                      pages_root=pages, state_dir=tmp_path / "state")

    assert list(pages.rglob("*.ipk")) == [pages / "pool" / arch / name]
    assert all((pages / r / arch).is_dir() for r in manifest["releases"])
