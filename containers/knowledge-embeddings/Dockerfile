# syntax=docker/dockerfile:1

FROM python:3.12-slim

WORKDIR /app
ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    TOKENIZERS_PARALLELISM=false \
    OPENBLAS_NUM_THREADS=1 \
    OMP_NUM_THREADS=1 \
    HF_HUB_DISABLE_TELEMETRY=1 \
    HF_HUB_DISABLE_IMPLICIT_TOKEN=1

COPY requirements.txt .
RUN pip install --no-cache-dir --requirement requirements.txt

COPY service.py .
RUN python service.py --download-model

ENV HF_HUB_OFFLINE=1
USER 10001:10001
RUN --network=none python service.py --check

EXPOSE 8080
CMD ["python", "service.py"]
