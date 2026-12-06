#!/usr/bin/env python3
import argparse
from pathlib import Path
import re
import shutil


MAX_PAGES_BYTES = 1_000_000_000


def prune_architectures(root: Path, releases: list[str], arches: list[str]) -> int:
    root = root.resolve()
    candidates = []
    for release in releases:
        if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", release):
            raise ValueError(f"invalid managed release directory: {release}")
        directory = root / release
        if directory.is_symlink():
            raise ValueError(f"managed release directory is a symlink: {directory}")
        if not directory.exists():
            continue
        for child in directory.iterdir():
            if child.is_dir() and child.name not in arches:
                if child.is_symlink() or not child.resolve().is_relative_to(root):
                    raise ValueError(f"unsafe generated feed directory: {child}")
                candidates.append(child)
    for child in candidates:
        shutil.rmtree(child)
    return len(candidates)


def check_size(root: Path, maximum: int = MAX_PAGES_BYTES) -> int:
    if maximum <= 0:
        raise ValueError("Pages size limit must be positive")
    total = 0
    for path in root.rglob("*"):
        if path.is_symlink():
            raise ValueError(f"Pages artifacts cannot contain symlinks: {path}")
        if path.is_file():
            total += path.stat().st_size
    if total > maximum:
        raise ValueError(f"Pages content is {total} bytes; maximum is {maximum}")
    return total


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=("prune", "check"))
    parser.add_argument("--pages-root", type=Path, required=True)
    parser.add_argument("--manifest", type=Path, default=Path("openwrt/feed-manifest.yml"))
    parser.add_argument("--max-bytes", type=int, default=MAX_PAGES_BYTES)
    args = parser.parse_args()
    if args.action == "prune":
        import yaml

        manifest = yaml.safe_load(args.manifest.read_text(encoding="utf-8"))
        removed = prune_architectures(args.pages_root, manifest["releases"], manifest["arches"])
        print(f"Pruned {removed} unsupported generated feed directories")
    else:
        print(f"Pages content: {check_size(args.pages_root, args.max_bytes)} bytes")


if __name__ == "__main__":
    main()
