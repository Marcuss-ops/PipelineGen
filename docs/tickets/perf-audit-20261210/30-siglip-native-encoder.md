# 30 — SigLIP non caricato: SentenceTransformer sbagliato + sentencepiece assente

**Data:** 2026-12-10
**Priorità:** P1 (tutti gli endpoint visivi rispondevano 501)
**Area:** `scripts/services/embedding_server/`
**Stato:** **CHIUSO** — fix `0b4d53353`, verificato live su testo, immagine
singola e batch.

## Sintomo

`GET /health` riportava `visual_device: null`; i log del servizio:

```
SigLIP model not loaded (visual endpoints will return 501):
SiglipTokenizer requires the SentencePiece library but it was not found...
```

Dopo l'installazione di sentencepiece:

```
SigLIP model not loaded (visual endpoints will return 501):
'SiglipConfig' object has no attribute 'hidden_size'
```

`/embed_visual`, `/embed_visual_from_image`, `/embed_visual_from_images` e
`/visual_analyze` restituivano 501; la ricerca visiva e l'indicizzazione delle
immagini erano degradate.

## Causa 1 — sentencepiece non nel Python del servizio

Il servizio parte con `/usr/bin/python3` (3.10.12) e non vede i pacchetti
dell'utente. `sentencepiece` era presente solo in un site-packages estraneo
(`/home/pierone/freebuff_agents/profilo1/.local/...`), visibile nella shell
interattiva ma non nell'ambiente systemd. Il tokenizer SigLIP quindi non
riusciva a importarlo.

Fix: installazione mirata, senza aggiornare torch/transformers/tokenizers:

```bash
sudo /usr/bin/python3 -m pip install --no-deps 'sentencepiece==0.2.3'
```

Nota operativa: è una dipendenza di host, non di repository. Va aggiunta al
provisioning del servizio (stesso interprete di `ExecStart`) per non ripetere
il bug al prossimo rebuild della macchina.

## Causa 2 — SigLIP caricato con SentenceTransformer

`scripts/services/embedding_server/__init__.py` faceva:

```python
siglip_model = SentenceTransformer(VISUAL_MODEL_NAME, device=...)
```

`SentenceTransformer` non supporta i checkpoint SigLIP: non conosce le due
torri, tenta il mean pooling e poi legge `config.hidden_size`, che
`SiglipConfig` non espone. Il caricamento falliva **dopo** il tokenizer, per
questo il messaggio cambiava dopo l'installazione di sentencepiece.

Fix: nuovo adapter `scripts/services/embedding_server/siglip_encoder.py` con
`SiglipModel` + `SiglipProcessor`:

- testo → `get_text_features` con padding `max_length`;
- una PIL Image → `get_image_features`, vettore 1-D;
- lista di immagini → un solo forward batch, matrice 2-D;
- normalizzazione L2 (`F.normalize`) e `get_sentence_embedding_dimension()`
  letto da `text_config.hidden_size` (1152 per so400m).

L'endpoint batch continua a fare una sola acquisizione del semaforo visivo e
un solo forward per N immagini.

## Verifica eseguita (live, 2026-12-10 17:40 UTC)

```json
{"text_device":"cuda:0","visual_device":"cpu","audio_device":"cpu"}
```

| Richiesta | Esito |
|---|---|
| `POST /embed_visual {"text":"a red square"}` | 200, 1152 dimensioni |
| `POST /embed_visual_from_image` (PNG 64×64) | 200, 1152 dimensioni |
| `POST /embed_visual_from_images` (2 PNG) | 200, 2×1152 |
| `POST /embed` (E5) | 200, 768 dimensioni |

Comandi:

```bash
python3 -m py_compile scripts/services/embedding_server/{__init__,siglip_encoder,visual}.py
curl -s http://127.0.0.1:8001/health | jq '{text_device,visual_device,audio_device}'
curl -s -X POST http://127.0.0.1:8001/embed_visual \
  -H 'Content-Type: application/json' -d '{"text":"a red square"}' | jq '.dimensions'
```

## Deploy

Il servizio esegue il codice dal repository: basta `systemctl restart
pipelinegen-embedding-server.service`. Non c'è un binario da ricostruire.
Il restart ricarica i modelli (E5 su CUDA, SigLIP/CLAP su CPU) in ~60 s.

## Rollback

- Codice: tornare a `SentenceTransformer` **non** è un rollback utile (non
  funzionava). Per disabilitare solo il visivo: `SKIP_SIGLIP=1` e restart,
  accettando 501 sugli endpoint visivi.
- Dipendenza: `sudo /usr/bin/python3 -m pip uninstall sentencepiece` solo se
  un altro servizio sullo stesso interprete entra in conflitto.

## Residuo

SigLIP resta su CPU perché il modello so400m (~3 GiB) non convive con il
render sulla GPU da 16 GiB. Per spostarlo: verificare la VRAM libera con un
render attivo e impostare `PIPELINEGEN_VISUAL_EMBEDDING_DEVICE=cuda` nel
drop-in `render-isolation.conf`, poi misurare `/embed_visual` e il tempo di
render. Non è una modifica da fare alla cieca.
