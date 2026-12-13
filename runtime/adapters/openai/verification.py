from ..verification import ModelUnavailable, Selections, get


def supports(role: str, model: str) -> bool:
    name = model.removeprefix("ft:")
    if role == "tts":
        return name.startswith(("tts-", "gpt-4o-mini-tts"))
    excluded = ("tts", "audio", "realtime", "transcribe", "image")
    return (
        role == "llm"
        and name.startswith(("gpt-", "o1", "o3", "o4"))
        and not any(part in name for part in excluded)
    )


async def verify(key: str, models: Selections) -> None:
    data = await get("https://api.openai.com/v1/models", {"Authorization": f"Bearer {key}"})
    available = {item["id"] for item in data["data"]}
    if any(name not in available or not supports(role, name) for role, name in models):
        raise ModelUnavailable
