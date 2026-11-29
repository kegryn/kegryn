# syntax=docker/dockerfile:1

FROM python:3.12-slim AS builder

ENV PATH="/app/runtime/.venv/bin:$PATH" \
    UV_LINK_MODE=copy

WORKDIR /app

RUN python -m pip install --no-cache-dir --upgrade pip uv

COPY runtime/pyproject.toml /app/runtime/pyproject.toml
RUN uv sync --project /app/runtime --no-dev --no-install-project \
    && uv pip install --python /app/runtime/.venv/bin/python "grpcio-tools>=1.76.0" \
    && /app/runtime/.venv/bin/python -m spacy download en_core_web_sm

COPY proto /app/proto

RUN python -m grpc_tools.protoc \
    -I /app/proto \
    --python_out=/app \
    --grpc_python_out=/app \
    /app/proto/kegryn/runtime/runtime.proto

FROM python:3.12-slim AS runtime

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PATH="/app/runtime/.venv/bin:$PATH"

WORKDIR /app

RUN groupadd --system --gid 10001 kegryn \
    && useradd --system --uid 10001 --gid kegryn --home-dir /app kegryn

COPY --from=builder /app/runtime/.venv /app/runtime/.venv
COPY --from=builder /app/kegryn /app/kegryn
COPY runtime /app/runtime

USER 10001:10001

EXPOSE 8090

STOPSIGNAL SIGTERM

CMD ["python", "-m", "runtime.service"]
