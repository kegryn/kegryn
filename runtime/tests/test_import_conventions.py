"""Enforce package-relative imports within the runtime implementation."""

import ast
from pathlib import Path

RUNTIME_ROOT = Path(__file__).resolve().parents[1]
TESTS_DIRECTORY = "tests"


def test_runtime_modules_use_relative_internal_imports() -> None:
    """Reject absolute imports that target the runtime's own top-level package."""
    violations: list[str] = []

    for source_path in sorted(RUNTIME_ROOT.rglob("*.py")):
        relative_path = source_path.relative_to(RUNTIME_ROOT)
        if TESTS_DIRECTORY in relative_path.parts or any(
            part in {".venv", ".git", "__pycache__"} for part in relative_path.parts
        ):
            continue

        tree = ast.parse(source_path.read_text(encoding="utf-8"), filename=str(source_path))
        for node in ast.walk(tree):
            if isinstance(node, ast.Import):
                violations.extend(
                    f"{relative_path}:{node.lineno}: import {alias.name}"
                    for alias in node.names
                    if alias.name == "runtime" or alias.name.startswith("runtime.")
                )
            elif isinstance(node, ast.ImportFrom) and node.level == 0:
                module = node.module or ""
                if module == "runtime" or module.startswith("runtime."):
                    violations.append(f"{relative_path}:{node.lineno}: from {module} import ...")

    assert not violations, (
        "Runtime implementation modules must use package-relative imports "
        "for internal dependencies:\n" + "\n".join(violations)
    )
