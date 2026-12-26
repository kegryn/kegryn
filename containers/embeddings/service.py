"""Private CPU embedding service for the Knowledge index."""

import argparse
import json
import logging
import math
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from threading import BoundedSemaphore

MODEL = "nomic-ai/nomic-embed-text-v1.5-Q"
REPOSITORY = "nomic-ai/nomic-embed-text-v1.5"
REVISION = "e9b6763023c676ca8431644204f50c2b100d9aab"
DIMENSIONS = 768
MODEL_DIR = "/models/nomic"
CONTRACT = {"model": MODEL, "revision": REVISION, "dimensions": DIMENSIONS}
TASKS = {
    "document": ("search_document: ", 8, 1400),
    "query": ("search_query: ", 1, 1000),
}
MAX_BODY = 80 * 1024
LOGGER = logging.getLogger(__name__)


def download():
    from huggingface_hub import snapshot_download

    snapshot_download(
        repo_id=REPOSITORY,
        revision=REVISION,
        local_dir=MODEL_DIR,
        allow_patterns=[
            "onnx/model_quantized.onnx",
            "config.json",
            "tokenizer.json",
            "tokenizer_config.json",
            "special_tokens_map.json",
            "LICENSE*",
            "README.md",
        ],
    )


def load():
    from fastembed import TextEmbedding

    return TextEmbedding(
        model_name=MODEL,
        cache_dir="/tmp/fastembed",
        specific_model_path=MODEL_DIR,
        local_files_only=True,
        providers=["CPUExecutionProvider"],
        threads=2,
        max_batch_tokens=2048,
    )


def parse_request(data):
    if not isinstance(data, dict) or any(
        data.get(key) != value for key, value in CONTRACT.items()
    ):
        raise ValueError("embedding model contract mismatch")
    task = data.get("task")
    if not isinstance(task, str) or task not in TASKS:
        raise ValueError("invalid embedding task")
    _, batch_limit, text_limit = TASKS[task]
    texts = data.get("texts")
    if (
        not isinstance(texts, list)
        or not 1 <= len(texts) <= batch_limit
        or any(
            not isinstance(text, str) or not text.strip() or len(text) > text_limit
            for text in texts
        )
    ):
        raise ValueError("invalid embedding inputs")
    return task, texts


def embed(model, task, texts):
    prefix, _, _ = TASKS[task]
    vectors = [
        vector.tolist()
        for vector in model.embed([prefix + text for text in texts], batch_size=4)
    ]
    if len(vectors) != len(texts) or any(
        len(vector) != DIMENSIONS
        or not all(math.isfinite(value) for value in vector)
        or not any(vector)
        for vector in vectors
    ):
        raise RuntimeError("invalid embedding output")
    return {**CONTRACT, "vectors": vectors}


class EmbeddingServer(ThreadingHTTPServer):
    def __init__(self, address, model):
        super().__init__(address, Handler)
        self.model = model
        # A document batch may run alongside a query but cannot occupy its slot.
        self.slots = {task: BoundedSemaphore(1) for task in TASKS}


class Handler(BaseHTTPRequestHandler):
    timeout = 12

    def do_GET(self):
        if self.path != "/readyz":
            self.send_error(404)
            return
        self.respond(200, CONTRACT)

    def do_POST(self):
        if self.path != "/v1/embeddings":
            self.send_error(404)
            return
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if not 0 < size <= MAX_BODY:
                self.respond(413, {"error": "invalid embedding request size"})
                return
            task, texts = parse_request(json.loads(self.rfile.read(size)))
        except (ValueError, TimeoutError):
            self.respond(400, {"error": "invalid embedding request"})
            return

        slot = self.server.slots[task]
        if not slot.acquire(blocking=False):
            self.respond(503, {"error": "embedding task is busy"})
            return
        try:
            result = embed(self.server.model, task, texts)
        except Exception as err:  # noqa: BLE001 - ONNX uses its own exception classes.
            LOGGER.error(
                "embedding inference failed for %s task (%s)", task, type(err).__name__
            )
            self.respond(503, {"error": "embedding unavailable"})
            return
        finally:
            slot.release()
        self.respond(200, result)

    def respond(self, status, data):
        payload = json.dumps(data, separators=(",", ":"), allow_nan=False).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        try:
            self.wfile.write(payload)
        except (BrokenPipeError, ConnectionResetError, TimeoutError):
            pass

    def log_message(self, *_args):
        # Request URLs and content are never written to access logs.
        pass


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--host", default="127.0.0.1", help="listen address (default: loopback)"
    )
    parser.add_argument(
        "--port", type=int, default=8081, help="listen port (default: 8081)"
    )
    action = parser.add_mutually_exclusive_group()
    action.add_argument("--download-model", action="store_true")
    action.add_argument("--check", action="store_true")
    args = parser.parse_args()
    if not args.host or not 1 <= args.port <= 65535:
        parser.error("a listen address and a port between 1 and 65535 are required")
    if args.download_model:
        download()
        return
    model = load()
    embed(model, "query", ["Knowledge embedding readiness"])
    if args.check:
        return
    with EmbeddingServer((args.host, args.port), model) as server:
        server.serve_forever()


if __name__ == "__main__":
    main()
