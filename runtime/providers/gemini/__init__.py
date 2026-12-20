"""Google Gemini streaming language-model adapter."""

from .. import Provider
from .client import GeminiConfig
from .llm import GeminiLanguageModel
from .verification import verify

__all__ = ["provider", "GeminiConfig", "GeminiLanguageModel"]

provider = Provider(
    llm=lambda key, model, instructions: GeminiLanguageModel(
        GeminiConfig(api_key=key, model=model), system_instruction=instructions
    ),
    verify=verify,
    validates_models=True,
)
