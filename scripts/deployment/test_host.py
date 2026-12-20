"""Validate rendered worker addresses against the actual Compose merge rules."""

import json
import os
import subprocess
import tempfile
import unittest

from scripts.deployment.host import overlay, worker_count


class HostTest(unittest.TestCase):
    def test_budget(self):
        self.assertLess(worker_count(2, 16384, False), 1)
        self.assertEqual(worker_count(8, 16384, False), 5)
        self.assertEqual(worker_count(8, 16384, True), 4)
        self.assertEqual(worker_count(16, 10240, False), 2)

    def test_private_workers(self):
        for monitoring in (False, True):
            command = [
                "docker",
                "compose",
                "--env-file",
                os.getenv("COMPOSE_ENV_FILE", ".env"),
                "-f",
                "deploy/compose/compose.yaml",
            ]
            if monitoring:
                command.extend(["-f", "deploy/compose/observability.yaml"])
            with tempfile.NamedTemporaryFile(mode="w", suffix=".yaml") as file:
                file.write(overlay(3, monitoring))
                file.flush()
                result = subprocess.check_output(
                    [*command, "-f", file.name, "config", "--format", "json"]
                )
            services = json.loads(result)["services"]
            endpoints = services["server"]["environment"]["RUNTIME_ENDPOINTS"].split(
                ","
            )
            self.assertEqual(len(set(endpoints)), 3)
            for name, endpoint in zip(
                ("runtime", "runtime-2", "runtime-3"), endpoints, strict=True
            ):
                worker = services[name]
                networks = worker["networks"]
                self.assertEqual(
                    networks["runtime_control"]["aliases"], [endpoint.split(":")[0]]
                )
                self.assertEqual("telemetry" in networks, monitoring)
                self.assertNotIn("ports", worker)
                self.assertIn("server", worker["depends_on"])
                self.assertEqual(worker["stop_grace_period"], "1m30s")
            for service in services.values():
                self.assertTrue(service["mem_limit"] and service["cpus"])
                self.assertEqual(
                    service["logging"],
                    {
                        "driver": "local",
                        "options": {"max-size": "10m", "max-file": "3"},
                    },
                )
            if not monitoring:
                base = set(services)
                continue
            self.assertEqual(set(services) - base, {"prometheus", "grafana"})
            prometheus = services["prometheus"]
            self.assertNotIn("ports", prometheus)
            self.assertIn("--storage.tsdb.retention.time=15d", prometheus["command"])
            self.assertIn("--storage.tsdb.retention.size=4GB", prometheus["command"])
            self.assertEqual(services["grafana"]["ports"][0]["host_ip"], "127.0.0.1")
            for name in ("runtime", "runtime-2", "runtime-3"):
                self.assertEqual(
                    services[name]["networks"]["telemetry"]["aliases"],
                    ["voice-metrics"],
                )
                self.assertEqual(
                    services[name]["environment"]["RUNTIME_METRICS_PORT"], "8092"
                )
