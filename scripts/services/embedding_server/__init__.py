"""PipelineGen Embedding Server — FastAPI app + model loaders.

PostgreSQL + pgvector handles search/index; this server is only for generating embeddings
(E5 multilingual text + CLIP visual + CLAP audio + perceptual hash).

Package layout (split out from a 604-line single file):

  __init__.py  — model loaders (nlp, e5, clip, clap), FastAPI app,
                 concurrency primitives (semaphore + busy counters),
                 /health endpoint + tracking middleware.
  models.py    — Pydantic request schemas.
  text.py      — text endpoints (/embed, /embed_batch, /index, /index_bulk,
                 /index_transcript) + normalize_text helper.
  visual.py    — visual endpoints (/embed_visual, /visual_analyze,
                 /index_visual, /index_visual_multi, /phash).
  audio.py     — audio endpoints (/embed_audio, /index_audio).
  __main__.py  — argparse + uvicorn.

CrossEncoder Rerankar is REMOVED from this server; reranking is handled
by scripts/reranker_server.py on port 8091 (separate process per
architectural separation: embedding vs reranking).
"""

import logging
import os
import time
import asyncio
import hashlib

from fastapi import FastAPI

from scripts.services.device_policy import (
    assert_model_device,
    embedding_health_payload,
    env_flag,
    resolve_device,
)

log = logging.getLogger("embedding_server")

try:
    from sentence_transformers import SentenceTransformer
    import spacy
    import imagehash
    from PIL import Image
    import importlib.util
except ImportError as e:
    print(f"Missing dependency: {e}")
    print(
        "Install: pip install fastapi uvicorn sentence-transformers spacy imagehash pillow"
    )
    raise

# ── Concurrency control ──────────────────────────────────────────────────────
# Per-family limits: a SigLIP batch must not starve E5 text embeddings (or
# CLAP audio) on the shared sidecar. Each lane owns its semaphore; the text
# names stay as backward-compatible aliases for older callers.
def _positive_env_int(name: str, default: int) -> int:
    raw = os.environ.get(name, "").strip()
    if not raw:
        return default
    try:
        value = int(raw)
    except ValueError:
        return default
    return max(1, value)


TEXT_INFERENCE_CONCURRENCY = _positive_env_int(
    "PIPELINEGEN_TEXT_INFERENCE_CONCURRENCY", 2
)
VISUAL_INFERENCE_CONCURRENCY = _positive_env_int(
    "PIPELINEGEN_VISUAL_INFERENCE_CONCURRENCY", 1
)
AUDIO_INFERENCE_CONCURRENCY = _positive_env_int(
    "PIPELINEGEN_AUDIO_INFERENCE_CONCURRENCY", 1
)
_text_inference_sem = asyncio.Semaphore(TEXT_INFERENCE_CONCURRENCY)
_visual_inference_sem = asyncio.Semaphore(VISUAL_INFERENCE_CONCURRENCY)
_audio_inference_sem = asyncio.Semaphore(AUDIO_INFERENCE_CONCURRENCY)
INFERENCE_CONCURRENCY = TEXT_INFERENCE_CONCURRENCY
_inference_sem = _text_inference_sem
_request_count = 0
_busy_count = 0
_busy_lock = asyncio.Lock()

# ── Model loaders ───────────────────────────────────────────────────────────
# Loaded once at module import (so the FastAPI app shares them across requests).

EMBEDDING_DEVICE = os.environ.get("PIPELINEGEN_EMBEDDING_DEVICE", "auto")
EMBEDDING_REQUIRE_GPU = env_flag("PIPELINEGEN_EMBEDDING_REQUIRE_GPU")
DEVICE_SELECTION = resolve_device(
    EMBEDDING_DEVICE,
    require_gpu=EMBEDDING_REQUIRE_GPU,
)

# Per-model device overrides. The render GPU is the scarce resource and the
# three model families have very different footprints: E5 is ~0.4 GiB and fits
# beside a render, while SigLIP + CLAP together do not. A single global flag
# forced an all-or-nothing choice, so the service either ran everything on CPU
# or crashed loading SigLIP on a busy GPU. Each family now resolves its own
# device, with the global value as the fallback.
def _model_device(env_name: str) -> str:
    return os.environ.get(env_name, "").strip() or EMBEDDING_DEVICE


TEXT_DEVICE_SELECTION = resolve_device(
    _model_device("PIPELINEGEN_TEXT_EMBEDDING_DEVICE"),
    require_gpu=False,
)
VISUAL_DEVICE_SELECTION = resolve_device(
    _model_device("PIPELINEGEN_VISUAL_EMBEDDING_DEVICE"),
    require_gpu=EMBEDDING_REQUIRE_GPU,
)
AUDIO_DEVICE_SELECTION = resolve_device(
    _model_device("PIPELINEGEN_AUDIO_EMBEDDING_DEVICE"),
    require_gpu=EMBEDDING_REQUIRE_GPU,
)

print(
    f"Embedding device policy: requested={DEVICE_SELECTION.requested} "
    f"effective={DEVICE_SELECTION.effective} "
    f"cuda_available={DEVICE_SELECTION.cuda_available} "
    f"gpu_required={DEVICE_SELECTION.require_gpu}"
)
print(
    f"Per-model devices: text={TEXT_DEVICE_SELECTION.effective} "
    f"visual={VISUAL_DEVICE_SELECTION.effective} "
    f"audio={AUDIO_DEVICE_SELECTION.effective}"
)

# Model identity facts come from the canonical registry mirror
# (scripts/services/model_registry_generated.py, generated from
# internal/kernel/models by cmd/model-registry-gen). Do NOT hardcode
# model names/versions here.
from scripts.services.model_registry_generated import (  # noqa: E402
    CLAP_MODEL_NAME,
    CLAP_MODEL_VERSION,
    TEXT_MODEL_DIMENSIONS,
    TEXT_MODEL_NAME,
    TEXT_MODEL_VERSION,
    VISUAL_MODEL_NAME,
    VISUAL_MODEL_DIMENSIONS,
    VISUAL_MODEL_VERSION,
)

print("Loading NLP model (en_core_web_sm)...")
nlp = None
if importlib.util.find_spec("en_core_web_sm") is not None:
    nlp = spacy.load("en_core_web_sm")
else:
    # spaCy is optional for text normalization; embeddings can still run
    # without the small English model.
    print("en_core_web_sm is not installed; using identity text normalization")

nlp_it = None
if importlib.util.find_spec("it_core_news_sm") is not None:
    try:
        print("Loading Italian NLP model (it_core_news_sm)...")
        nlp_it = spacy.load("it_core_news_sm")
    except Exception as e:
        print(f"Italian NLP model it_core_news_sm not loaded (using English fallback): {e}")
else:
    print("it_core_news_sm is not installed")

print(f"Loading SentenceTransformer model ({TEXT_MODEL_NAME})...")
model = SentenceTransformer(
    TEXT_MODEL_NAME, device=TEXT_DEVICE_SELECTION.effective
)
TEXT_MODEL_DEVICE = assert_model_device(
    model, TEXT_DEVICE_SELECTION, "text embedding"
)

TEXT_CONTRACT_VERSION = "v1"
TEXT_CONTRACT_DIMENSION = TEXT_MODEL_DIMENSIONS
TEXT_CONTRACT_NORMALIZATION = "l2"
TEXT_CONTRACT_DISTANCE = "Cosine"
TEXT_QUERY_PREFIX = "query: "
TEXT_DOCUMENT_PREFIX = "passage: "
TEXT_SEMANTIC_DOCUMENT_VERSION = "v3"
TEXT_CONTRACT_HASH = hashlib.sha256("|".join((
    TEXT_CONTRACT_VERSION, TEXT_MODEL_NAME, TEXT_MODEL_VERSION,
    str(TEXT_CONTRACT_DIMENSION), TEXT_CONTRACT_NORMALIZATION,
    TEXT_CONTRACT_DISTANCE, TEXT_QUERY_PREFIX, TEXT_DOCUMENT_PREFIX,
    TEXT_SEMANTIC_DOCUMENT_VERSION,
)).encode()).hexdigest()
siglip_model = None
if os.environ.get("SKIP_SIGLIP", "").lower() in ("1", "true", "yes"):
    if VISUAL_DEVICE_SELECTION.requested == "cuda" or VISUAL_DEVICE_SELECTION.require_gpu:
        raise RuntimeError("SigLIP cannot be skipped while its own device is CUDA or required")
    print("SKIP_SIGLIP set — skipping SigLIP model load (visual endpoints will return 501)")
else:
    try:
        print(f"Loading SigLIP model ({VISUAL_MODEL_NAME}, {VISUAL_MODEL_DIMENSIONS}d)...")
        # SentenceTransformer does not support SigLIP (it falls back to mean
        # pooling and then reads a nonexistent config.hidden_size), so load the
        # native dual-tower model through the small encode() adapter.
        from scripts.services.embedding_server.siglip_encoder import SiglipEncoder

        siglip_model = SiglipEncoder(
            VISUAL_MODEL_NAME, device=VISUAL_DEVICE_SELECTION.effective
        )
        VISUAL_MODEL_DEVICE = assert_model_device(
            siglip_model, VISUAL_DEVICE_SELECTION, "visual embedding"
        )
        print(f"SigLIP model loaded, embedding dimension: {siglip_model.get_sentence_embedding_dimension()}")
    except Exception as e:
        if VISUAL_DEVICE_SELECTION.effective == "cuda" or VISUAL_DEVICE_SELECTION.require_gpu:
            raise RuntimeError(f"SigLIP GPU model load failed: {e}") from e
        print(f"SigLIP model not loaded (visual endpoints will return 501): {e}")

clap_model = None
if os.environ.get("SKIP_CLAP", "").lower() in ("1", "true", "yes"):
    if AUDIO_DEVICE_SELECTION.requested == "cuda" or AUDIO_DEVICE_SELECTION.require_gpu:
        raise RuntimeError("CLAP cannot be skipped while its own device is CUDA or required")
    print("SKIP_CLAP set — skipping CLAP model load (audio endpoints will return 501)")
else:
    try:
        print(f"Loading CLAP model ({CLAP_MODEL_NAME})...")
        clap_model = SentenceTransformer(
            CLAP_MODEL_NAME, device=AUDIO_DEVICE_SELECTION.effective
        )
        AUDIO_MODEL_DEVICE = assert_model_device(
            clap_model, AUDIO_DEVICE_SELECTION, "audio embedding"
        )
    except Exception as e:
        if AUDIO_DEVICE_SELECTION.effective == "cuda" or AUDIO_DEVICE_SELECTION.require_gpu:
            raise RuntimeError(f"CLAP GPU model load failed: {e}") from e
        print(f"CLAP model not loaded: {e}")

# ── FastAPI app ─────────────────────────────────────────────────────────────
if siglip_model is None:
    VISUAL_MODEL_DEVICE = None
if clap_model is None:
    AUDIO_MODEL_DEVICE = None

app = FastAPI(title="PipelineGen Embedding Server")


@app.middleware("http")
async def track_concurrency(request, call_next):
    global _request_count, _busy_count
    _request_count += 1
    start = time.monotonic()
    async with _busy_lock:
        _busy_count += 1
    try:
        response = await call_next(request)
        return response
    finally:
        async with _busy_lock:
            _busy_count -= 1
        elapsed = time.monotonic() - start
        if elapsed > 5.0:
            log.warning(
                "slow request %s %.1fs queue_depth=%d",
                request.url.path, elapsed, _busy_count,
            )


@app.get("/health")
async def health():
    return embedding_health_payload(
        queue_depth=_busy_count,
        total_requests=_request_count,
        inference_slots=TEXT_INFERENCE_CONCURRENCY,
        visual_inference_slots=VISUAL_INFERENCE_CONCURRENCY,
        audio_inference_slots=AUDIO_INFERENCE_CONCURRENCY,
        text_device=TEXT_MODEL_DEVICE,
        visual_device=VISUAL_MODEL_DEVICE,
        audio_device=AUDIO_MODEL_DEVICE,
        selection=TEXT_DEVICE_SELECTION,
    )


# Mount router sub-modules. Each sub-module defines its own APIRouter and
# algorithms; we just attach them to the FastAPI app here. This pattern
# avoids `from . import app` relative-import edge cases (where `app` could
# be ambiguously a submodule or an attribute).
from . import text, visual, audio  # noqa: E402, F401
app.include_router(text.router)
app.include_router(visual.router)
app.include_router(audio.router)
