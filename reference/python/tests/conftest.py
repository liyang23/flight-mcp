"""共享测试夹具。"""
from __future__ import annotations

import json
from pathlib import Path

import pytest

FIXTURE_DIR = Path(__file__).parent / "fixtures"


def load_fixture(name: str) -> dict:
    """按名读取 JSON 夹具。"""
    return json.loads((FIXTURE_DIR / f"{name}.json").read_text(encoding="utf-8"))


@pytest.fixture
def qunar_fixtures() -> dict:
    return load_fixture("qunar")


@pytest.fixture
def fliggy_fixtures() -> dict:
    return load_fixture("fliggy")
