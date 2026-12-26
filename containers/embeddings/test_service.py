import json
import threading
import unittest
from http.client import HTTPConnection
from unittest.mock import patch

import service
from service import CONTRACT, DIMENSIONS, EmbeddingServer


class Vector:
    def tolist(self):
        return [1.0] * DIMENSIONS


class BlockingEmbedder:
    def __init__(self):
        self.document_started = threading.Event()
        self.release_document = threading.Event()

    def embed(self, texts, batch_size):
        assert batch_size == 4
        if texts == ["search_document: The desk opens at nine."]:
            self.document_started.set()
            assert self.release_document.wait(3)
        else:
            assert texts == ["search_query: What are your hours?"]
        return [Vector() for _ in texts]


class TestEmbeddingEndpoint(unittest.TestCase):
    def test_default_listener_uses_loopback(self):
        with (
            patch("sys.argv", ["service.py"]),
            patch.object(service, "load") as load,
            patch.object(service, "embed"),
            patch.object(service, "EmbeddingServer") as server,
        ):
            service.main()
        server.assert_called_once_with(("127.0.0.1", 8081), load.return_value)

    def test_query_has_capacity_during_document_inference(self):
        model = BlockingEmbedder()
        with EmbeddingServer(("127.0.0.1", 0), model) as server:
            worker = threading.Thread(target=server.serve_forever, daemon=True)
            worker.start()

            def request(task, text, contract=CONTRACT):
                conn = HTTPConnection(*server.server_address, timeout=2)
                try:
                    conn.request(
                        "POST",
                        "/v1/embeddings",
                        json.dumps({**contract, "task": task, "texts": [text]}),
                    )
                    response = conn.getresponse()
                    return response.status, json.loads(response.read())
                finally:
                    conn.close()

            document_result = []
            document = threading.Thread(
                target=lambda: document_result.append(
                    request("document", "The desk opens at nine.")
                )
            )
            document.start()
            try:
                self.assertTrue(model.document_started.wait(2))
                self.assertEqual(request("document", "The desk opens at nine.")[0], 503)
                status, response = request("query", "What are your hours?")
                self.assertEqual(status, 200)
                self.assertEqual(response["revision"], CONTRACT["revision"])
                self.assertEqual(len(response["vectors"][0]), DIMENSIONS)
                self.assertEqual(
                    request(
                        "query",
                        "What are your hours?",
                        {**CONTRACT, "revision": "other"},
                    )[0],
                    400,
                )
            finally:
                model.release_document.set()
                document.join(3)
                server.shutdown()
                worker.join(3)
            self.assertEqual(document_result[0][0], 200)


if __name__ == "__main__":
    unittest.main()
