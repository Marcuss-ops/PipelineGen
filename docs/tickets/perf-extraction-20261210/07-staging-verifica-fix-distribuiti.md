# 07 — Staging stock: verificare che i fix siano davvero nel binario distribuito

**Data:** 2026-12-10
**Priorità:** **P2** — nessun codice nuovo atteso; rischio di rifare 10 minuti
di download per una sorgente lenta
**Area:** `internal/capabilities/youtube/usecase/extraction_staging.go`,
`internal/platform/downloader/mirror_sections.go`,
`internal/capabilities/assets/providers/stock/stockpipeline/ingest/step_stage_sources.go`,
`config.yaml`, systemd
**Stato:** VERIFICA

---

## 1. Perché un ticket di sola verifica

I tre difetti di staging osservati il 2026-12-10 sono già chiusi nel codice dai
ticket `stock-belen-stefano-20261210/01-05`:

| Fix | Evidenza nel codice |
|---|---|
| `VideoBlockCount=1` per la singola finestra sezionata | `extraction_staging.go:309`; `wire_stock_pipeline.go:316/328`; `downloader/mirror_sections.go:394` |
| `skip_unavailable_sources` esclude le sorgenti geo-bloccate prima del piano | `stockpipeline/query_resolution.go:284-407` |
| Timeout di staging configurabile (2700 s) | `jobs.youtube_section_download_timeout_seconds` → `RuntimeConfig.SourceStagingTimeout` |
| Una sorgente fallita non uccide il run | `ingest/step_stage_sources.go` (partial staging) |

Il rischio residuo è **distributivo**: il binario in esecuzione potrebbe non
contenere questi fix, oppure l'ambiente systemd potrebbe non passare il timeout
o il path `yt-dlp` giusto. La verifica va fatta prima di attribuire i tempi del
prossimo run al codice nuovo.

## 2. Checklist di verifica (da allegare al ticket)

### 2.1 Binario e commit

```bash
cd refactored
git log -1 --format='%H %ci %s'
ls -l bin/pipelinegen
systemctl show pipelinegen -p ExecStart
```

Confrontare l'hash del commit con quello usato per costruire il binario
(`scripts/build-isolated.sh` stampa il commit; se non lo stampa, aggiungerlo).
Se il binario è più vecchio del commit che contiene i fix, ricostruire e
ridistribuire.

### 2.2 Config

```bash
grep -n 'youtube_section_download_timeout_seconds' config.yaml
# atteso: 2700
systemctl show pipelinegen -p Environment | tr ' ' '\n' | grep -E 'FFMPEG|YTDLP'
# atteso:
#   FFMPEG_PATH=/usr/local/bin/ffmpeg        (7.0.2, cutter)
#   YTDLP_FFMPEG_PATH=.../bin/ffmpeg-nvenc/ffmpeg (8.1.4, muxer yt-dlp)
```

Il ticket stock 05 ha già stabilito che i due consumer devono usare build
diversi: il cutter 7.0.2 è certificato, il muxer 8.1.4 non segfaulta sulle
sezioni HLS. Se `FFMPEG_PATH` è stato cambiato a 8.1.4, il cutter fallisce la
validazione canonica: non è un fix, è una regressione.

### 2.3 Payload

```bash
jq '{skip_unavailable_sources, download_mode, target_duration_per_source_seconds}' \
  ops/jobs/belen_stefano_stock_20261210/*.stock-run.json
```

Attesi: `skip_unavailable_sources: true` (o assente, se il default è true),
`download_mode: "sections_only"`.

### 2.4 Prova con sorgente geo-bloccata

Usare una URL nota non disponibile in regione (es. `e3aj0BGr4QE` del ticket
stock 03). Atteso: preflight che la esclude, `failed_sources` popolato, run
parziale con le altre sorgenti, **nessun** dead-letter con `retry_count=0`.

### 2.5 Prova con sorgente lenta

Simulare una sorgente lenta (o usare quella del run Stefano,
`JBuQ7mfZ_-w`) con timeout 2700 s. Atteso: se supera il budget, il run
prosegue con `staged_sources=N-1` e `clips_produced>0`; il job non va in
`FAILED` totale.

## 3. Gap residuo: timeout per-sorgente

Il timeout è **globale** (2700 s). Una sorgente lenta può quindi far attendere
il job fino a 45 minuti, anche se le altre sono pronte. Il partial staging
salva il risultato, ma non il tempo.

Due opzioni, da decidere con una misura:

1. **Accettare** il globale 2700 s: una sorgente da 54 minuti su link lento
   può richiederlo; il partial evita la perdita totale.
2. **Aggiungere** un budget per sorgente più stretto
   (`jobs.stock_source_staging_timeout_seconds`, default 1200 s) passato come
   `PrepareRequest.Timeout` solo per lo stock. Una sorgente che lo supera
   diventa `failed_source` e il run prosegue. Il full-source mirror può
   mantenere il budget globale.

Non implementare l'opzione 2 senza aver misurato il tempo di staging delle
sorgenti lente reali: un budget troppo stretto trasforma una sorgente
recuperabile in un fallimento parziale.

## 4. Criteri di accettazione

- [ ] Il commit del binario in esecuzione contiene i fix dei ticket stock 01–05.
- [ ] `youtube_section_download_timeout_seconds: 2700` è nella config letta dal
      servizio.
- [ ] `FFMPEG_PATH` e `YTDLP_FFMPEG_PATH` sono separati e puntano ai build
      documentati.
- [ ] Un job con una sorgente geo-bloccata chiude `SUCCEEDED` con
      `failed_sources` popolato.
- [ ] Un job con una sorgente lenta non va in dead-letter con
      `retry_count=0`.
- [ ] I tempi di staging del prossimo run sono allegati e confrontati con
      Belén 9 m 41 s / Stefano 4 m 51 s.

## 5. Rollback

Nessuna modifica di codice prevista. Se si tocca il timeout, ripristinare il
valore precedente in `config.yaml` e restartare.

## 6. Rischi

- **Cache sorgenti.** Il secondo tentativo Stefano è passato perché la cache
  era calda, non perché il codice fosse diverso. Non usare un retry caldo come
  prova del fix: serve una run a cache fredda o un test che simuli il timeout.
- **Binario diverso dal commit.** È il rischio principale di questo ticket: un
  `git log` pulito non prova che il servizio esegua quel codice. Allegare
  `sha256sum bin/pipelinegen` e la data di build.
