"""Thread-safe, dependency-free runtime metric instruments."""

from __future__ import annotations

import math
import threading
from dataclasses import dataclass
from typing import TypeAlias

Labels: TypeAlias = tuple[tuple[str, str], ...]
DEFAULT_BUCKETS = (
    0.005,
    0.01,
    0.025,
    0.05,
    0.1,
    0.25,
    0.5,
    1.0,
    2.5,
    5.0,
    10.0,
)


def _validate_name(name: str) -> str:
    if not name or not name.strip():
        raise ValueError("metric name must not be empty")
    return name


def _normalize_labels(labels: dict[str, str] | None) -> Labels:
    if labels is None:
        return ()
    if any(not key or not key.strip() for key in labels):
        raise ValueError("label names must not be empty")
    return tuple(
        sorted((str(key), str(value)) for key, value in labels.items())
    )


def _finite(value: float, field: str) -> float:
    number = float(value)
    if not math.isfinite(number):
        raise ValueError(f"{field} must be finite")
    return number


class Counter:
    """A monotonically increasing counter."""

    def __init__(self, name: str, labels: Labels = ()) -> None:
        self.name = _validate_name(name)
        self.labels = labels
        self._value = 0.0
        self._lock = threading.Lock()

    def increment(self, amount: float = 1.0) -> None:
        amount = _finite(amount, "counter increment")
        if amount < 0:
            raise ValueError("counter increments must not be negative")
        with self._lock:
            self._value += amount

    @property
    def value(self) -> float:
        with self._lock:
            return self._value


class Gauge:
    """A value that can increase, decrease, or be set."""

    def __init__(self, name: str, labels: Labels = ()) -> None:
        self.name = _validate_name(name)
        self.labels = labels
        self._value = 0.0
        self._lock = threading.Lock()

    def set(self, value: float) -> None:
        value = _finite(value, "gauge value")
        with self._lock:
            self._value = value

    def add(self, amount: float) -> None:
        amount = _finite(amount, "gauge adjustment")
        with self._lock:
            self._value += amount

    @property
    def value(self) -> float:
        with self._lock:
            return self._value


@dataclass(frozen=True, slots=True)
class HistogramSnapshot:
    """Immutable cumulative histogram snapshot."""

    count: int
    total: float
    buckets: tuple[tuple[float | None, int], ...]


class Histogram:
    """A bounded-bucket histogram for durations and other distributions."""

    def __init__(
        self,
        name: str,
        labels: Labels = (),
        buckets: tuple[float, ...] = DEFAULT_BUCKETS,
    ) -> None:
        self.name = _validate_name(name)
        self.labels = labels
        normalized = tuple(_finite(bound, "histogram bucket") for bound in buckets)
        if any(bound < 0 for bound in normalized):
            raise ValueError("histogram buckets must not be negative")
        if tuple(sorted(set(normalized))) != normalized:
            raise ValueError("histogram buckets must be strictly increasing")
        self._bounds = normalized
        self._counts = [0] * (len(normalized) + 1)
        self._count = 0
        self._total = 0.0
        self._lock = threading.Lock()

    def observe(self, value: float) -> None:
        value = _finite(value, "histogram observation")
        for index, bound in enumerate(self._bounds):
            if value <= bound:
                bucket_index = index
                break
        else:
            bucket_index = len(self._bounds)

        with self._lock:
            self._counts[bucket_index] += 1
            self._count += 1
            self._total += value

    def snapshot(self) -> HistogramSnapshot:
        with self._lock:
            cumulative = 0
            buckets: list[tuple[float | None, int]] = []
            for bound, count in zip(self._bounds, self._counts, strict=False):
                cumulative += count
                buckets.append((bound, cumulative))
            cumulative += self._counts[-1]
            buckets.append((None, cumulative))
            return HistogramSnapshot(self._count, self._total, tuple(buckets))


@dataclass(frozen=True, slots=True)
class MetricSample:
    """One immutable registry observation."""

    name: str
    labels: Labels
    kind: str
    value: float | HistogramSnapshot


class MetricRegistry:
    """Creates and reuses metric instruments by name and label set."""

    def __init__(self) -> None:
        self._instruments: dict[
            tuple[str, Labels, type[Counter] | type[Gauge] | type[Histogram]],
            Counter | Gauge | Histogram,
        ] = {}
        self._lock = threading.Lock()

    def _get(
        self,
        instrument_type: type[Counter] | type[Gauge] | type[Histogram],
        name: str,
        labels: dict[str, str] | None,
        buckets: tuple[float, ...] = DEFAULT_BUCKETS,
    ) -> Counter | Gauge | Histogram:
        key = (_validate_name(name), _normalize_labels(labels), instrument_type)
        with self._lock:
            instrument = self._instruments.get(key)
            if instrument is None:
                if instrument_type is Histogram:
                    instrument = Histogram(name, key[1], buckets)
                else:
                    instrument = instrument_type(name, key[1])
                self._instruments[key] = instrument
            elif (
                isinstance(instrument, Histogram)
                and instrument._bounds != tuple(buckets)
            ):
                raise ValueError(f"histogram {name!r} already exists with different buckets")
            return instrument

    def counter(self, name: str, labels: dict[str, str] | None = None) -> Counter:
        instrument = self._get(Counter, name, labels)
        assert isinstance(instrument, Counter)
        return instrument

    def gauge(self, name: str, labels: dict[str, str] | None = None) -> Gauge:
        instrument = self._get(Gauge, name, labels)
        assert isinstance(instrument, Gauge)
        return instrument

    def histogram(
        self,
        name: str,
        labels: dict[str, str] | None = None,
        buckets: tuple[float, ...] = DEFAULT_BUCKETS,
    ) -> Histogram:
        instrument = self._get(Histogram, name, labels, buckets)
        assert isinstance(instrument, Histogram)
        return instrument

    def snapshot(self) -> tuple[MetricSample, ...]:
        """Return a stable, immutable snapshot of all registered instruments."""
        with self._lock:
            instruments = tuple(self._instruments.items())

        samples: list[MetricSample] = []
        for key, instrument in instruments:
            name, labels, _instrument_type = key
            if isinstance(instrument, Counter):
                value: float | HistogramSnapshot = instrument.value
                kind = "counter"
            elif isinstance(instrument, Gauge):
                value = instrument.value
                kind = "gauge"
            else:
                value = instrument.snapshot()
                kind = "histogram"
            samples.append(MetricSample(name, labels, kind, value))
        return tuple(
            sorted(samples, key=lambda item: (item.name, item.labels, item.kind))
        )
