"""Tests for transcript privacy configuration."""

import pytest
from runtime.privacy.config import PrivacyConfig


def test_privacy_config_defaults_include_network_identifiers() -> None:
    config = PrivacyConfig()

    assert {
        "CREDIT_CARD",
        "EMAIL_ADDRESS",
        "IBAN_CODE",
        "PERSON",
        "PHONE_NUMBER",
        "US_BANK_NUMBER",
        "URL",
        "IP_ADDRESS",
        "CREDENTIAL",
        "SPOKEN_NUMBER",
        "US_SSN",
        "LOCATION",
    } <= set(config.entities)
    assert config.redaction_text == "<{entity_type}>"
    assert config.anonymizer_operator == "replace"


@pytest.mark.parametrize(
    "operator",
    ["replace", "mask", "hash", "redact"],
)
def test_privacy_config_accepts_supported_operators(operator: str) -> None:
    config = PrivacyConfig(anonymizer_operator=operator)  # type: ignore[arg-type]

    assert config.anonymizer_operator == operator


def test_privacy_config_rejects_empty_redaction_text() -> None:
    with pytest.raises(ValueError, match="redaction_text"):
        PrivacyConfig(redaction_text="")


def test_privacy_config_rejects_unknown_operator() -> None:
    with pytest.raises(ValueError, match="anonymizer_operator"):
        PrivacyConfig(anonymizer_operator="encrypt")  # type: ignore[arg-type]
