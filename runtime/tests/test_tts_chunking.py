from runtime.processors.speech.chunking import extract_text_chunks


def test_extracts_sentence_boundaries() -> None:
    chunks, remainder = extract_text_chunks(
        "Hello world. How are you?",
        final=False,
        max_chunk_chars=180,
    )

    assert chunks == ("Hello world.", "How are you?")
    assert remainder == ""


def test_retains_incomplete_sentence_until_final() -> None:
    chunks, remainder = extract_text_chunks(
        "Hello there",
        final=False,
        max_chunk_chars=180,
    )

    assert chunks == ()
    assert remainder == "Hello there"

    final_chunks, final_remainder = extract_text_chunks(
        remainder,
        final=True,
        max_chunk_chars=180,
    )

    assert final_chunks == ("Hello there",)
    assert final_remainder == ""


def test_splits_long_text_at_word_boundary() -> None:
    text = "alpha beta gamma delta epsilon zeta"
    chunks, remainder = extract_text_chunks(
        text,
        final=False,
        max_chunk_chars=16,
    )

    assert chunks == ("alpha beta", "gamma delta")
    assert remainder == "epsilon zeta"


def test_splits_long_unbroken_text_at_limit() -> None:
    chunks, remainder = extract_text_chunks(
        "x" * 40,
        final=False,
        max_chunk_chars=32,
    )

    assert chunks == ("x" * 32,)
    assert remainder == "x" * 8
