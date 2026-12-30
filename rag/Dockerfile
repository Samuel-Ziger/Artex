FROM python:3.14-slim-bookworm
ARG ARTEX_UID=1000
WORKDIR /opt/artex
COPY rag/requirements-runtime.txt ./requirements-runtime.txt
RUN pip install --no-cache-dir 'torch==2.14.0+cpu' --index-url https://download.pytorch.org/whl/cpu \
    && pip install --no-cache-dir -r requirements-runtime.txt \
    && useradd -m -u "${ARTEX_UID}" client01
COPY rag/http_server.py ./rag_http_server.py
USER client01
ENV HOME=/home/client01 HF_HUB_OFFLINE=1 TRANSFORMERS_OFFLINE=1 HF_HUB_DISABLE_TELEMETRY=1 CUDA_VISIBLE_DEVICES="" OTEL_SDK_DISABLED=true
HEALTHCHECK --interval=15s --timeout=5s --retries=8 CMD python3 -c "import socket; socket.create_connection(('127.0.0.1',8890),3).close()" || exit 1
CMD ["python3", "rag_http_server.py"]
