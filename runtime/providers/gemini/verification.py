from urllib.parse import quote

from ..verification import (
    BadRequest,
    CredentialRejected,
    ModelUnavailable,
    Selections,
    get,
)

BASE = "https://generativelanguage.googleapis.com/v1beta/models"


async def verify(key: str, models: Selections) -> None:
    headers = {"x-goog-api-key": key}
    try:
        if not models:
            data = await get(f"{BASE}?pageSize=1", headers)
            if not isinstance(data.get("models"), list):
                raise ValueError("missing model catalog")
        for _, name in models:
            if name in (".", "..") or "/" in name:
                raise ModelUnavailable
            item = await get(f"{BASE}/{quote(name, safe='')}", headers)
            if (
                item["name"] != f"models/{name}"
                or "generateContent" not in item["supportedGenerationMethods"]
            ):
                raise ModelUnavailable
    except BadRequest as error:
        details = error.payload.get("error", {}).get("details", [])
        if any(detail.get("reason") == "API_KEY_INVALID" for detail in details):
            raise CredentialRejected from None
        raise ModelUnavailable from None
