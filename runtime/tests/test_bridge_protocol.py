import asyncio
from datetime import datetime, timezone

import pytest

from runtime.bridge.lifecycle import BridgeLifecycle
from runtime.bridge.protocol import ToolAuthorization


def test_bridge_lifecycle_closes_client() -> None:
    class FakeClient:
        closed = False

        async def close(self) -> None:
            self.closed = True

    async def run() -> None:
        client = FakeClient()
        lifecycle = BridgeLifecycle(client)  # type: ignore[arg-type]
        await lifecycle.start()
        assert lifecycle.started
        await lifecycle.stop()
        assert not lifecycle.started
        assert client.closed

    asyncio.run(run())


def test_authorization_contract_is_immutable() -> None:
    authorization = ToolAuthorization(
        token="opaque-token",
        expires_at=datetime.now(timezone.utc),
    )
    with pytest.raises(AttributeError):
        authorization.token = "changed"  # type: ignore[misc]
