"""Check a shared Nomic session against serial inference and report query latency."""

import math
from concurrent.futures import ThreadPoolExecutor
from threading import Barrier
from time import perf_counter

import numpy as np
from service import embed, load

ROUNDS = 20
QUERY = [
    "Can residents apply for an appointment online, and when does the office close?"
]
DOCUMENTS = [
    f"Office {number}. "
    + (
        "Residents can apply for appointments online. "
        "The office answers questions about deadlines, fees, and required documents. "
        "Applications received after closing are reviewed the next business morning. "
    )
    * (2 + number % 5)
    for number in range(8)
]


def timed_embedding(model, task, texts, barrier=None):
    if barrier is not None:
        barrier.wait(timeout=10)
    started = perf_counter()
    vectors = embed(model, task, texts)["vectors"]
    return vectors, (perf_counter() - started) * 1000


def p95(values):
    return sorted(values)[math.ceil(0.95 * len(values)) - 1]


def main():
    model = load()
    document_reference, _ = timed_embedding(model, "document", DOCUMENTS)
    query_reference, _ = timed_embedding(model, "query", QUERY)
    serial = [timed_embedding(model, "query", QUERY)[1] for _ in range(ROUNDS)]
    concurrent = []
    with ThreadPoolExecutor(max_workers=2) as pool:
        for _ in range(ROUNDS):
            barrier = Barrier(2)
            document = pool.submit(
                timed_embedding, model, "document", DOCUMENTS, barrier
            )
            query = pool.submit(timed_embedding, model, "query", QUERY, barrier)
            query_vectors, elapsed = query.result(timeout=30)
            document_vectors, _ = document.result(timeout=30)
            np.testing.assert_allclose(
                query_vectors, query_reference, rtol=1e-4, atol=1e-5
            )
            np.testing.assert_allclose(
                document_vectors, document_reference, rtol=1e-4, atol=1e-5
            )
            concurrent.append(elapsed)
    print(f"{ROUNDS} concurrent rounds matched serial Nomic embeddings.")
    print(
        f"Query inference p95: {p95(serial):.1f} ms alone, {p95(concurrent):.1f} ms with indexing."
    )


if __name__ == "__main__":
    main()
