"""Tests for the runtime gRPC service contract."""

import asyncio

from runtime.service import RuntimeService


def test_runtime_status_reports_unconfigured_capabilities() -> None:
    async def scenario() -> None:
        response = await RuntimeService().GetRuntimeStatus(None, None)  # type: ignore[arg-type]
        assert response.runtime_configured is False
        assert response.media_bridge_configured is False
        assert response.version == "0.1.0"

    asyncio.run(scenario())
