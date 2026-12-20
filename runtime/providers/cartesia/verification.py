from ..verification import ModelUnavailable, Selections, get, voice_selection
from .client import CartesiaConfig

VOICES = "https://api.cartesia.ai/voices"


def selection(value: str) -> tuple[str, str]:
    model, voice = voice_selection(value)
    # The voice API does not advertise model entitlements.
    if model not in {"sonic-3", "sonic-2"}:
        raise ModelUnavailable
    return model, voice


async def verify(key: str, models: Selections) -> None:
    headers = {"X-API-Key": key, "Cartesia-Version": CartesiaConfig(key).api_version}
    if not models:
        catalog = await get(f"{VOICES}?limit=1", headers)
        if not isinstance(catalog.get("data"), list):
            raise ValueError("missing voice catalog")
    for role, value in models:
        if role != "tts":
            raise ModelUnavailable
        _, voice = selection(value)
        item = await get(f"{VOICES}/{voice}", headers)
        if item["id"] != voice:
            raise ModelUnavailable
