"""Tiny worker that greets using py-utils and the generated proto constants."""

from __future__ import annotations

import os
import sys

ROOT = os.environ.get("POLYREP_ROOT", "")
sys.path[:0] = [
    os.path.join(ROOT, "libs", "py-utils"),
    os.path.join(ROOT, "libs", "proto", "dist"),
]

from greet import greet  # noqa: E402


def handle(name: str) -> str:
    try:
        import constants  # type: ignore

        service = getattr(constants, "SERVICE", "worker")
    except Exception:
        service = "worker"
    return f"[{service}] {greet(name)}"


if __name__ == "__main__":
    print(handle(sys.argv[1] if len(sys.argv) > 1 else "world"))
