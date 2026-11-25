"""Lifecycle management for the control-plane bridge client."""

from runtime.bridge.client import ControlPlaneClient


class BridgeLifecycle:
    """Owns the bridge client's startup and shutdown lifecycle."""

    def __init__(self, client: ControlPlaneClient) -> None:
        self._client = client
        self._started = False

    @property
    def started(self) -> bool:
        return self._started

    async def start(self) -> None:
        if self._started:
            raise RuntimeError("control-plane bridge is already started")
        self._started = True

    async def stop(self) -> None:
        if not self._started:
            return
        await self._client.close()
        self._started = False
