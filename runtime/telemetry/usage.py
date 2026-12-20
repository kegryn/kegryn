"""Provider-attributed operational estimates, independent of wallet settlement."""

import json
import math
from dataclasses import dataclass, field
from pathlib import Path

from opentelemetry import trace

from .metrics import MetricRegistry

type Rates = dict[str, dict[str, float]]
_UNITS = {"input_tokens", "output_tokens", "audio_seconds", "characters"}


def load_rates(path: Path = Path("/etc/kegryn/provider-rates.json")) -> Rates:
    try:
        rates = json.loads(path.read_bytes())
    except FileNotFoundError:
        return {}
    if not isinstance(rates, dict) or len(rates) > 256:
        raise ValueError("expected at most 256 provider model rates")
    for key, prices in rates.items():
        if not isinstance(prices, dict) or not prices or "/" not in key or len(key) > 320:
            raise ValueError("invalid provider rate")
        for unit, price in prices.items():
            if (
                unit not in _UNITS
                or type(price) not in (float, int)
                or not 0 <= price <= 1e6
                or not math.isfinite(price)
            ):
                raise ValueError("invalid USD unit price")
    return rates


@dataclass(frozen=True, slots=True)
class ProviderUsage:
    provider: str
    model: str
    prices: dict[str, float] = field(default_factory=dict)

    def record(self, metrics: MetricRegistry | None, stage: str, unit: str, amount: float) -> None:
        if metrics is None or not amount:
            return
        price = self.prices.get(unit)
        # Only operator-configured models can create new metric series.
        labels = {
            "provider": self.provider,
            "model": self.model if self.prices else "other",
            "stage": stage,
            "unit": unit,
            "priced": "yes" if price is not None else "no",
        }
        metrics.counter("runtime_provider_usage_total", labels).increment(amount)
        attributes = {**labels, "amount": amount}
        if price is not None:
            attributes["estimated_cost_usd"] = amount * price
            metrics.counter("runtime_provider_estimated_cost_usd_total", labels).increment(
                amount * price
            )
        trace.get_current_span().add_event("provider.usage", attributes)
