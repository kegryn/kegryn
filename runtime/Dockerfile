# syntax=docker/dockerfile:1

FROM ghcr.io/astral-sh/uv:0.13.9 AS uv

FROM python:3.12-slim AS builder

ENV PATH="/server/runtime/.venv/bin:$PATH" \
    UV_LINK_MODE=copy

WORKDIR /server

COPY --from=uv /uv /usr/local/bin/uv

COPY runtime/pyproject.toml runtime/uv.lock /server/runtime/
RUN --mount=type=secret,id=ca_bundle \
    if [ -f /run/secrets/ca_bundle ]; then \
        export SSL_CERT_FILE=/run/secrets/ca_bundle; \
    fi; \
    uv sync --locked --project /server/runtime --no-dev --group codegen

COPY proto /server/proto

RUN python -m grpc_tools.protoc \
    -I /server/proto \
    --python_out=/server \
    --grpc_python_out=/server \
    /server/proto/kegryn/runtime/runtime.proto \
    && uv sync --locked --offline --project /server/runtime --no-dev

FROM python:3.12-slim AS runtime

ENV OPENBLAS_NUM_THREADS=1 \
    OMP_NUM_THREADS=1 \
    PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PATH="/server/runtime/.venv/bin:$PATH"

WORKDIR /server

RUN groupadd --system --gid 10001 kegryn \
    && useradd --system --uid 10001 --gid kegryn --home-dir /server kegryn

COPY --from=builder /server/runtime/.venv /server/runtime/.venv
COPY --from=builder /server/kegryn /server/kegryn
COPY --chmod=u=rwX,go=rX runtime /server/runtime

RUN mkdir -p /var/lib/kegryn/recordings \
    && chown 10001:10001 /var/lib/kegryn/recordings \
    && chmod 0700 /var/lib/kegryn/recordings

USER 10001:10001

EXPOSE 8090

STOPSIGNAL SIGTERM

CMD ["python", "-m", "runtime.bridge.service"]
