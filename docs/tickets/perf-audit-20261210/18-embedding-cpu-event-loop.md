# 18 — A1: embedding server su CPU e encode sincrono sull'event loop

**Stato:** codice fatto; unit live da cambiare e riavviare.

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

Il payload `/health` deve riportare `text_device`/`visual_device`/
`audio_device` = `cuda` e `gpu_required` coerente. Se SigLIP + CLAP + E5
insieme superano la VRAM, usare `SKIP_SIGLIP=1` **solo** su un host che non fa
ricerca visiva: non è il caso di questa macchina.

## Verifica

- `python3 -m py_compile scripts/services/embedding_server/{text,visual,audio}.py` → 0.
- Dopo il restart: due richieste `/embed` concorrenti devono entrambe
  rispondere e `/health` deve rispondere durante un `/embed_visual_from_images`.

## Esito live 2026-12-10 (attivo)

`PIPELINEGEN_EMBEDDING_DEVICE=cpu` (isolamento render) +
`PIPELINEGEN_TEXT_EMBEDDING_DEVICE=cuda` nel drop-in
`render-isolation.conf`. Dopo il restart:

```json
{"device":"cuda","text_device":"cuda:0",
 "visual_device":null,"audio_device":"cpu"}
```

`/embed` → HTTP 200 in 2,68 s; `/health` → HTTP 200 in 8,8 ms durante il
caricamento; GPU 10,7/16 GiB con il render residente. SigLIP e CLAP restano su
CPU (SigLIP non è caricato: `visual_device=null`), quindi nessun OOM.

## Rollback

Rimettere `PIPELINEGEN_EMBEDDING_DEVICE=cpu` e riavviare. Il codice
`asyncio.to_thread` resta corretto anche su CPU: evita comunque il blocco
dell'event loop.
