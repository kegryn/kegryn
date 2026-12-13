import json

from websockets.asyncio.client import connect

from ..verification import ModelUnavailable, Selections, get
from .client import AssemblyAIConfig


class StreamingProbe(connect):
    def process_redirect(self, exc: Exception) -> Exception:
        # Never forward the API key to a redirect target.
        return exc


async def verify(key: str, models: Selections) -> None:
    token = await get(
        "https://streaming.assemblyai.com/v3/token?expires_in_seconds=60",
        {"Authorization": key},
    )
    if not token.get("token"):
        raise ValueError("missing streaming authorization")
    # No catalog is available. Confirm admission without sending customer audio.
    for _, name in models:
        config = AssemblyAIConfig(api_key=key, speech_model=name)
        async with StreamingProbe(
            config.transcription_url(16000),
            additional_headers={"Authorization": key},
            open_timeout=5,
            close_timeout=1,
            max_size=65536,
        ) as stream:
            event = json.loads(await stream.recv())
            if event.get("type") != "Begin" or not event.get("id"):
                raise ModelUnavailable
            await stream.send('{"type":"Terminate"}')
