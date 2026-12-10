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

## Deploy live (sudo)

```bash
grep -n EMBEDDING_DEVICE /etc/systemd/system/pipelinegen-embedding-server.service
sudo sed -i 's/^Environment=PIPELINEGEN_EMBEDDING_DEVICE=cpu/Environment=PIPELINEGEN_EMBEDDING_DEVICE=cuda/' \
  /etc/systemd/system/pipelinegen-embedding-server.service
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

## Tentativo live 2026-12-10 (esito: rollback)

Con `PIPELINEGEN_EMBEDDING_DEVICE=cuda` il processo carica E5 e poi esce con
`status=1` durante il caricamento di SigLIP; `systemd` riavvia, il check a 180 s
non vede mai `/health` verde, quindi il drop-in è stato riportato a `cpu`.
La GPU ospita già il render (~5,6 GiB su 16 GiB): E5 + SigLIP + CLAP insieme non
ci stanno. Il fix `asyncio.to_thread` resta valido e utile anche su CPU (elimina
il blocco dell'event loop). Per spostare davvero i modelli servono `SKIP_SIGLIP`
(o `SKIP_CLAP`), che toglie capacità, oppure un partizionamento per modello su
processi/GPU diverse: è una decisione operativa, non un cambio di codice.

## Rollback

Rimettere `PIPELINEGEN_EMBEDDING_DEVICE=cpu` e riavviare. Il codice
`asyncio.to_thread` resta corretto anche su CPU: evita comunque il blocco
dell'event loop.
