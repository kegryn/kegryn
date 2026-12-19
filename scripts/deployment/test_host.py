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
        self.assertEqual(worker_count(8, 16384, True), 3)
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
