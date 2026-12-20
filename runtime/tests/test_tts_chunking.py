from runtime.context.aggregation import extract_text_chunks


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


def test_opening_clause_and_numeric_deltas():
    def split(text):
        return extract_text_chunks(text, final=False, max_chunk_chars=180, first=True)

    clause = "Dr. Lee will be available tomorrow morning,"
    assert split(clause + " after") == ((clause,), "after")
    assert split("The total is 12.") == ((), "The total is 12.")
    assert split("The total is 12.50. Next") == (("The total is 12.50.",), "Next")
    assert split("hello " * 16)[0]


def test_out_of_range_alignment_falls_back_to_complete_chunk():
    from runtime.context.aggregation import SpeechProgress

    speech = SpeechProgress()
    speech.align("First part", 0, ((5, 80), (10, 320)))
    speech.record(320, 1, 8000)
    speech.finish_chunk("First part", 0)
    assert speech.spoken(80) == ""
    assert speech.spoken(160) == "First part"
