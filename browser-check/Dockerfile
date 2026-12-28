FROM python:3.13-slim-bookworm
RUN apt-get update && apt-get install -y --no-install-recommends git \
    && python -m pip install --no-cache-dir gunicorn==27.0.1
ENV PYTHONDONTWRITEBYTECODE=1
WORKDIR /work
COPY engine-bridge/ ./engine-bridge/
COPY browser-check/lobby.py browser-check/server.py browser-check/trial.py ./browser-check/
WORKDIR /work/browser-check
USER 65534:65534
EXPOSE 8080
CMD ["gunicorn","--bind","0.0.0.0:8080","--workers","1","--threads","10","--timeout","150","--limit-request-line","2048","--limit-request-fields","64","trial:application()"]
