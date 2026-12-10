# 18 — A1: embedding server su CPU e encode sincrono sull'event loop

**Stato:** **fatto e verificato live** il 2026-12-10: text su CUDA, SigLIP nativo su CPU a 1152d, event loop libero. Commit `0b4d53353`.

## Sintomo

`/embed` andava in timeout a ~8 s nonostante una RTX A4000 con ~10,8 GB di
VRAM libera. I tre semafori per famiglia (testo/visivo/audio) non servivano a
nulla: un batch SigLIP bloccava `/health` e ogni altro endpoint.

## Causa

1. `pipelinegen-embedding-server.service` (live, non versionato in
   `refactored/scripts/systemd/`) forza `PIPELINEGEN_EMBEDDING_DEVICE=cpu`.
2. `scripts/services/embedding_server/{text,visual,audio}.py`: tutti gli
   endpoint sono `async def` ma chiamano `model.encode(...)` /
   `siglip_model.encode(...)` / `clap_model.encode(...)` in modo sincrono.
   L'inferenza gira sul thread dell'event loop, quindi i semafori
   (`_text_inference_sem`, ecc.) serializzano il processo intero invece del
   solo modello.

## Fix applicato

Tutte le 11 chiamate `encode` sono ora offload:

```python
embedding = (await asyncio.to_thread(model.encode, prefixed,
                                     normalize_embeddings=True)).tolist()
```

in `text.py` (5 punti), `visual.py` (4), `audio.py` (2). `import asyncio`
aggiunto in ogni modulo. La semantica di risposta non cambia: stessi vettori,
stesso ordine, stessi errori HTTP.

Inoltre il device è ora **per modello**: `PIPELINEGEN_TEXT_EMBEDDING_DEVICE`,
`PIPELINEGEN_VISUAL_EMBEDDING_DEVICE`, `PIPELINEGEN_AUDIO_EMBEDDING_DEVICE`,
con `PIPELINEGEN_EMBEDDING_DEVICE` come fallback. Serve perché E5 (~0,4 GiB)
convive con il render, mentre SigLIP + CLAP insieme no.

## Deploy live (sudo)

```bash
# Il device globale resta cpu per non contendere la GPU al render.
# Solo E5 va su CUDA; SigLIP/CLAP restano su CPU.
sudo tee /etc/systemd/system/pipelinegen-embedding-server.service.d/render-isolation.conf <<'EOF'
[Service]
Environment=PIPELINEGEN_EMBEDDING_DEVICE=cpu
Environment=PIPELINEGEN_TEXT_EMBEDDING_DEVICE=cuda
EOF
sudo systemctl daemon-reload
sudo systemctl restart pipelinegen-embedding-server.service
curl -s http://127.0.0.1:8001/health | jq .
```

Il payload `/health` riporta `text_device=cuda:0`, `visual_device=cpu`,
`audio_device=cpu`. Non mettere SigLIP su CUDA insieme al render: il modello
so400m occupa ~3 GiB e il render è la priorità. `SKIP_SIGLIP=1` resta
sconsigliato su questo host perché la ricerca visiva è usata.

## Verifica

- `python3 -m py_compile scripts/services/embedding_server/{__init__,text,visual,audio,siglip_encoder}.py` → 0.
- Dopo il restart: due richieste `/embed` concorrenti devono entrambe
  rispondere e `/health` deve rispondere durante un `/embed_visual_from_images`.

## Esito live 2026-12-10 (attivo)

`PIPELINEGEN_EMBEDDING_DEVICE=cpu` (isolamento render) +
`PIPELINEGEN_TEXT_EMBEDDING_DEVICE=cuda` nel drop-in
`render-isolation.conf`. Stato **prima** del fix SigLIP:

```json
{"device":"cuda","text_device":"cuda:0",
 "visual_device":null,"audio_device":"cpu"}
```

`/embed` → HTTP 200 in 2,68 s; `/health` → HTTP 200 in 8,8 ms durante il
caricamento; GPU 10,7/16 GiB con il render residente.

**Aggiornamento 17:40 UTC — SigLIP ora caricato.** Il modello restava `null`
per un bug reale, non per la VRAM: veniva istanziato con
`SentenceTransformer`, che non supporta i checkpoint SigLIP e fallisce su
`config.hidden_size`. Il fix `0b4d53353` usa `SiglipModel` + `SiglipProcessor`
(adapter `siglip_encoder.py`). Inoltre `sentencepiece==0.2.3` mancava nel Python
di sistema del servizio ed è stato installato con `--no-deps`.

Verifica live del 2026-12-10 17:40 UTC:

```json
{"text_device":"cuda:0","visual_device":"cpu","audio_device":"cpu"}
```

- `POST /embed_visual` → 1152 dimensioni.
- `POST /embed_visual_from_image` → 1152 dimensioni.
- `POST /embed_visual_from_images` (2 immagini) → 2×1152.
- `POST /embed` → 768 dimensioni (E5, CUDA).

Dettaglio del bug e procedura: [30-siglip-native-encoder.md](30-siglip-native-encoder.md).

## Rollback

Rimettere `PIPELINEGEN_EMBEDDING_DEVICE=cpu`, togliere il drop-in per-modello e
riavviare. Il codice `asyncio.to_thread` resta corretto anche su CPU: evita
comunque il blocco dell'event loop. Per il solo SigLIP, `SKIP_SIGLIP=1`
riporta gli endpoint visivi a 501 senza toccare testo e audio.
