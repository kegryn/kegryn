from ..verification import ModelUnavailable, Selections, fetch_json, get, voice_selection

BASE = "https://api.elevenlabs.io/v1"


def selection(value: str) -> tuple[str, str]:
    model, voice = voice_selection(value)
    if model == "eleven_v3":
        raise ModelUnavailable
    return model, voice


async def verify(key: str, models: Selections) -> None:
    headers = {"xi-api-key": key}
    catalog = await fetch_json(f"{BASE}/models", headers)
    if not isinstance(catalog, list):
        raise ValueError("missing model catalog")
    available = {item["model_id"] for item in catalog if item.get("can_do_text_to_speech") is True}
    for role, value in models:
        model, voice = selection(value)
        if role != "tts" or model not in available:
            raise ModelUnavailable
        item = await get(f"{BASE}/voices/{voice}", headers)
        if item["voice_id"] != voice:
            raise ModelUnavailable
