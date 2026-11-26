# syntax=docker/dockerfile:1

FROM python:3.14-slim

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PATH="/app/runtime/.venv/bin:$PATH" \
    RUNTIME_HTTP_HOST=0.0.0.0 \
    RUNTIME_HTTP_PORT=8090

WORKDIR /app

RUN groupadd --system --gid 10001 kegryn \
    && useradd --system --uid 10001 --gid kegryn --home-dir /app kegryn

COPY runtime/pyproject.toml /app/runtime/pyproject.toml

RUN python -m pip install --no-cache-dir --upgrade pip uv \
    && uv sync --project /app/runtime --no-dev --no-install-project

COPY runtime /app/runtime

USER 10001:10001

EXPOSE 8090

STOPSIGNAL SIGTERM

CMD ["python", "-m", "runtime.service"]
