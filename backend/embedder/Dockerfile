FROM python:3.12-slim
WORKDIR /app
RUN pip install --no-cache-dir torch==2.15.0+cpu --index-url https://download.pytorch.org/whl/cpu
COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt
ENV EMBED_MODEL=intfloat/multilingual-e5-small HF_HOME=/app/.cache
RUN python -c "from sentence_transformers import SentenceTransformer; SentenceTransformer('${EMBED_MODEL}')" \
    && chown -R 1000:1000 /app/.cache
COPY app.py .
# модель уже в образе, сеть к Hugging Face в кластере не нужна
ENV HF_HUB_OFFLINE=1
USER 1000:1000
EXPOSE 8090
CMD ["uvicorn", "app:app", "--host", "::", "--port", "8090"]
