import os

from fastapi import FastAPI
from pydantic import BaseModel, Field
from sentence_transformers import SentenceTransformer

MODEL_NAME = os.getenv("EMBED_MODEL", "intfloat/multilingual-e5-small")
model = SentenceTransformer(MODEL_NAME)
app = FastAPI()


class EmbedRequest(BaseModel):
    kind: str = Field(pattern="^(query|passage)$")
    texts: list[str] = Field(min_length=1, max_length=64)


@app.get("/healthz")
def healthz():
    return {"status": "ok"}


@app.post("/embed")
def embed(req: EmbedRequest):
    prefixed = [f"{req.kind}: {text[:2000]}" for text in req.texts]
    vectors = model.encode(prefixed, normalize_embeddings=True, batch_size=32)
    return {"model": MODEL_NAME, "dim": int(vectors.shape[1]), "vectors": vectors.tolist()}