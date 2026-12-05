"""Shared greeting helpers used by the worker."""


def greet(name: str = "world") -> str:
    if not name:
        name = "world"
    return f"hello, {name}"
