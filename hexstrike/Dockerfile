FROM python:3.12-slim-bookworm
WORKDIR /opt/hexstrike
RUN apt-get update && apt-get install -y --no-install-recommends \
      ca-certificates curl nmap dnsutils whois \
    && rm -rf /var/lib/apt/lists/*
COPY hexstrike/requirements-runtime.txt ./requirements-runtime.txt
RUN pip install --no-cache-dir -r requirements-runtime.txt \
    && useradd -m hexstrike
COPY hexstrike/hexstrike_server.py ./hexstrike_server.py
RUN chown -R hexstrike:hexstrike /opt/hexstrike
USER hexstrike
ENV HEXSTRIKE_HOST=0.0.0.0 HEXSTRIKE_PORT=8888
EXPOSE 8888
HEALTHCHECK --interval=10s --timeout=3s --retries=6 CMD curl -fsS http://127.0.0.1:8888/ready >/dev/null || exit 1
CMD ["python3", "-u", "hexstrike_server.py"]
