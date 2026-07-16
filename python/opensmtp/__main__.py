"""Command-line entry point: ``python -m opensmtp <command>``.

    python -m opensmtp download            pre-fetch the engine into the cache
    python -m opensmtp download --force    re-download even if cached
    python -m opensmtp where                print the resolved engine path
    python -m opensmtp version              print the SDK version

``download`` exists so a CI or Docker build can warm the binary cache in a layer,
turning the first real run into a no-op instead of a surprise network call.
"""

from __future__ import annotations

import argparse
import sys
from typing import List, Optional

from . import __version__
from .binary import (
    DEFAULT_CORE_VERSION,
    cache_dir,
    detect_platform,
    download_binary,
    resolve_binary,
)
from .errors import BinaryError


def _cmd_download(args: argparse.Namespace) -> int:
    version = args.engine_version or DEFAULT_CORE_VERSION
    slug = detect_platform()
    target = cache_dir(version) / slug
    if not args.force:
        existing = target / ("opensmtp.exe" if slug.startswith("windows") else "opensmtp")
        if existing.is_file():
            print(f"engine {version} already present: {existing}")
            return 0
    print(f"downloading engine {version} for {slug} ...")
    path = download_binary(version=version)
    print(f"engine ready: {path}")
    return 0


def _cmd_where(_: argparse.Namespace) -> int:
    path = resolve_binary(allow_download=False)
    print(path)
    return 0


def _cmd_version(_: argparse.Namespace) -> int:
    print(__version__)
    return 0


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="python -m opensmtp",
        description="Manage the OpenSMTP engine binary.",
    )
    sub = parser.add_subparsers(dest="command", required=True)

    dl = sub.add_parser("download", help="download the engine into the local cache")
    dl.add_argument(
        "--engine-version",
        help=f"engine release to fetch (default {DEFAULT_CORE_VERSION})",
    )
    dl.add_argument("--force", action="store_true", help="re-download if cached")
    dl.set_defaults(func=_cmd_download)

    where = sub.add_parser("where", help="print the resolved engine path")
    where.set_defaults(func=_cmd_where)

    ver = sub.add_parser("version", help="print the SDK version")
    ver.set_defaults(func=_cmd_version)

    return parser


def main(argv: Optional[List[str]] = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    try:
        exit_code: int = args.func(args)
        return exit_code
    except BinaryError as exc:
        print(f"error: {exc.message}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
