"""Detect abandoned media independently of conversational silence."""


def media_idle(now: float, last_packet: float) -> bool:
    return now - last_packet > 30
