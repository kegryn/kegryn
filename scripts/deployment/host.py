"""Print the final Compose overlay for one Linux host."""

import argparse
import os
from pathlib import Path


def worker_count(cpus: int, memory_mib: int, monitoring: bool) -> int:
    # Reserve the non-runtime containers' memory limits, plus room for Linux.
    reserve = 7168 + (3584 if monitoring else 0)
    return min(100, cpus - 3 - int(monitoring), (memory_mib - reserve) // 1536)


def overlay(count: int, monitoring: bool) -> str:
    names = ["runtime-private", *(f"runtime-private-{i}" for i in range(2, count + 1))]
    endpoints = ",".join(f"{name}:8090" for name in names)
    lines = [
        "services:",
        "    server:",
        "        environment:",
        f'            RUNTIME_ENDPOINTS: "{endpoints}"',
    ]
    for index, alias in enumerate(names, 1):
        service = "runtime" if index == 1 else f"runtime-{index}"
        lines.append(f"    {service}:")
        if index > 1:
            lines.append("        extends: {file: compose.yaml, service: runtime}")
        # Stop the media workers before shutting down the control plane.
        lines.extend(
            [
                "        depends_on:",
                "            server: {condition: service_started}",
                "            rtpengine: {condition: service_started}",
                "        networks: !override",
                "            runtime_control:",
                f"                aliases: [{alias}]",
                "            voice_media:",
                "            runtime_egress:",
            ]
        )
        if monitoring:
            lines.extend(
                [
                    "            telemetry:",
                    "                aliases: [voice-metrics]",
                    "        environment:",
                    '            RUNTIME_METRICS_PORT: "8092"',
                    "            TRACE_SAMPLE_RATIO: ${TRACE_SAMPLE_RATIO:-0.1}",
                    "            APP_ENV: ${APP_ENV:-production}",
                    "            OTEL_EXPORTER_OTLP_TRACES_ENDPOINT: ${OTEL_EXPORTER_OTLP_TRACES_ENDPOINT:-http://alloy:4317}",
                ]
            )
    return "\n".join(lines)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--monitoring", action="store_true")
    parser.add_argument("--workers", type=int, help="cap the number of workers")
    args = parser.parse_args()
    mem = Path("/proc/meminfo").read_text().splitlines()[0]
    size = worker_count(
        len(os.sched_getaffinity(0)), int(mem.split()[1]) // 1024, args.monitoring
    )
    if args.workers is not None:
        size = min(args.workers, size)
    if size < 1:
        parser.error(
            "insufficient host resources for a voice worker and reserved services"
        )
    print(overlay(size, args.monitoring))


if __name__ == "__main__":
    main()
