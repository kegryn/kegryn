#!/usr/bin/env bash
# Exercise the real monitoring overlay with synthetic scrape targets and a local webhook.
set -euo pipefail

fixture=$(mktemp)
compose=(docker compose -p kegryn-monitor-test --env-file .env
    -f deploy/compose/compose.yaml -f deploy/compose/observability.yaml -f "$fixture")
cleanup() {
    "${compose[@]}" down -v
    rm -f "$fixture"
}
trap cleanup EXIT
cat >"$fixture" <<'YAML'
services:
    fixture:
        image: python:3.12-alpine
        networks:
            telemetry:
                aliases: [server, worker, voice-metrics]
            monitoring:
        command:
            - python
            - -u
            - -c
            - |
                import json, threading
                from http.server import BaseHTTPRequestHandler, HTTPServer

                class Handler(BaseHTTPRequestHandler):
                    def do_GET(self):
                        self.send_response(200)
                        self.send_header("Content-Type", "text/plain; version=0.0.4")
                        self.end_headers()
                        if self.server.server_port == 8092:
                            self.wfile.write(b"runtime_admission_paused 1\n")

                    def do_POST(self):
                        event = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                        print(event["status"], event["groupLabels"]["alertname"])
                        self.send_response(200)
                        self.end_headers()

                for port in (8080, 8081, 8092):
                    server = HTTPServer(("", port), Handler)
                    threading.Thread(target=server.serve_forever).start()
YAML

"${compose[@]}" up -d --no-deps prometheus grafana fixture
"${compose[@]}" exec -T prometheus promtool check config /etc/prometheus/prometheus.yml
grafana() {
    local path=$1
    shift
    curl -fsS -u "admin:$GRAFANA_PASSWORD" "http://127.0.0.1:3000/api/$path" "$@"
}

# Exercise editable notification routing only in the disposable CI instance.
# Docker can reset connections before Grafana starts listening. Retry only the read.
deadline=$((SECONDS + 90))
until grafana health --max-time 3 | jq -e '.database == "ok"' >/dev/null; do
    if (( SECONDS >= deadline )); then
        echo "Grafana did not become ready within 90 seconds" >&2
        "${compose[@]}" logs --tail 80 grafana
        exit 1
    fi
    sleep 2
done

headers=(-H 'Content-Type: application/json' -H 'X-Disable-Provenance: true')
grafana v1/provisioning/contact-points "${headers[@]}" -d '{
    "name":"test-webhook", "type":"webhook",
    "settings":{"url":"http://fixture:8080/alerts","httpMethod":"POST"}
}' >/dev/null
grafana v1/provisioning/policies "${headers[@]}" -X PUT -d '{
    "receiver":"test-webhook", "group_by":["grafana_folder","alertname"]
}' >/dev/null

# Allow discovery, the production two-minute pending period and notification grouping.
for attempt in {1..65}; do
    sleep 5
    if "${compose[@]}" logs fixture 2>&1 | grep -F 'firing KegrynAdmissionPaused'; then
        dashboard=$(grafana dashboards/uid/overview)
        jq -e '.dashboard.panels | length > 0' <<<"$dashboard"
        while read -r query; do
            grafana "datasources/proxy/uid/prometheus/api/v1/query?query=$query" |
                jq -e '.status == "success"' >/dev/null
        done < <(jq -r '.dashboard.panels[].targets[].expr | @uri' <<<"$dashboard")
        grafana datasources/proxy/uid/prometheus/api/v1/targets |
            jq -e '[.data.activeTargets[] | select(.labels.job=="kegryn" and .health=="up") | .labels.component] | sort == ["runtime","server","worker"]'
        grafana prometheus/grafana/api/v1/rules |
            jq -e '[.data.groups[].rules[]] | length > 0 and all(.health != "error")'
        exit 0
    fi
done
"${compose[@]}" logs --tail 80
exit 1
