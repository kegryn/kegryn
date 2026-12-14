"""Sample a Linux worker by PID into CSV without touching call contents."""

import argparse
import csv
import os
import sys
import time
from pathlib import Path


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("pid", type=int)
    parser.add_argument("--seconds", type=int, default=86400)
    parser.add_argument("--interval", type=int, default=10)
    args = parser.parse_args()
    if min(args.pid, args.seconds, args.interval) < 1:
        parser.error("arguments must be positive")
    proc = Path("/proc") / str(args.pid)
    ticks = os.sysconf("SC_CLK_TCK")
    page = os.sysconf("SC_PAGE_SIZE")
    writer = csv.writer(sys.stdout)
    writer.writerow(["elapsed_s", "cpu_percent", "rss_bytes", "threads", "fds"])
    start = previous = time.monotonic()
    identity = last_cpu = None
    while True:
        fields = (proc / "stat").read_text().rsplit(")", 1)[1].split()
        if identity is not None and fields[19] != identity:
            raise SystemExit("worker PID was reused")
        identity = fields[19]
        now = time.monotonic()
        cpu = (int(fields[11]) + int(fields[12])) / ticks
        percent = (
            ""
            if last_cpu is None
            else round(100 * (cpu - last_cpu) / (now - previous), 2)
        )
        writer.writerow(
            [
                round(now - start, 3),
                percent,
                int(fields[21]) * page,
                fields[17],
                len(list((proc / "fd").iterdir())),
            ]
        )
        sys.stdout.flush()
        previous, last_cpu = now, cpu
        remaining = start + args.seconds - now
        if remaining <= 0:
            return
        time.sleep(min(args.interval, remaining))


if __name__ == "__main__":
    main()
