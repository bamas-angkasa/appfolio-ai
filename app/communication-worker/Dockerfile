FROM python:3.13-slim
WORKDIR /app
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
COPY . .
RUN useradd --system --uid 10001 worker && mkdir -p /data/raw /data/attachments && chown -R worker /data
USER worker
CMD ["python", "worker.py"]
