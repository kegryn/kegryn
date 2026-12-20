from uuid import UUID

from ..verification import ModelUnavailable, Selections, get

BASE = "https://api.deepgram.com/v1/projects"


async def verify(key: str, models: Selections) -> None:
    headers = {"Authorization": f"Token {key}"}
    projects = await get(BASE, headers)
    for project in projects["projects"]:
        project_id = UUID(project["project_id"])
        if not models:
            return
        catalog = await get(f"{BASE}/{project_id}/models", headers)
        available = {
            (role, name)
            for role in ("stt", "tts")
            for item in catalog.get(role, [])
            if role == "tts" or item.get("streaming") is True
            for name in (item.get("name"), item.get("canonical_name"))
            if name
        }
        if available.issuperset(models):
            return
    raise ModelUnavailable
