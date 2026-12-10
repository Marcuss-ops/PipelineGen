# 02 — `sections_only` scarica l'intero sorgente, e per giunta due volte

**Data:** 2026-12-10
**Priorità:** P1 (banda, disco e timeout: è la causa diretta del ticket 01)
**Osservato durante:** run Belén (`job_1796887455296982462_acccafa2`) e Stefano
(`job_1796888125119430982_202a848a`)
**Area:** `internal/platform/downloader/mirror_sections.go`,
`internal/platform/acquisition/filesystem_stager_prepare.go`,
`internal/capabilities/assets/providers/stock/stockpipeline/staging.go`,
`internal/capabilities/assets/providers/stock/stockpipeline/ingest/step_stage_sources.go`

**Stato:** FIXED (2026-12-10, vedi §6)

---

## 1. Cosa è successo

Il payload chiede `download_mode: "sections_only"` e una finestra di 60 s per
sorgente (`download_section: "*00:03:25.000-00:04:25.000"`). Il log di staging
mostra però che il file staggiato è **l'intero video**:

| Sorgente | Durata video | Finestra richiesta | Byte staggiati | Byte attesi per 60 s |
|---|---|---|---|---|
| `IJo4-GdYRt0` | 515 s | 00:03:25–00:04:25 | 87.920.397 | ~10 MB |
| `PIT6SJSeetg` | 636 s | 00:03:54–00:04:54 | 241.537.331 | ~23 MB |
| `x2oNAJpRrfU` | 5.852 s | 00:37:14–00:38:14 | 739.467.568 | ~7,6 MB |
| `JBuQ7mfZ_-w` | 3.279 s | 00:17:07–00:18:07 | 864.099.967 | ~16 MB |

I byte corrispondono al file completo (`bitrate ≈ 1–2 Mbps × durata`), non alla
finestra. La finestra viene poi tagliata in locale da `stock_stage_*/source.mp4`.

In più, per la **stessa URL** girano contemporaneamente due `yt-dlp`:

```text
PID 110751  yt-dlp … -o /var/tmp/pipelinegen/stock_pipeline_staging/https_www.youtube.com_watch_v_x2oNAJpRrfU.partial.%(ext)s
PID 112665  yt-dlp … -o /var/cache/pipelinegen/ytdlp-mirror/.fetch-b763974423f903b400b30765e4678180.%(ext)s
```

Uno è lo staging dell'acquisition port, l'altro è il *mirror* delle sezioni
(`tryDownloadSectionsViaMirror`, `mirror_sections.go`). Al momento
dell'osservazione il primo aveva 466 MB su disco e il secondo 593 MB: lo stesso
video scaricato due volte in parallelo.

## 2. Causa

- `stage_sources` chiama l'acquisition port con `DownloadSection`, ma il
  `SourceStager` scarica il file intero e solo dopo ritaglia la sezione
  (`staging.go:365-371` passa `DownloadSection`, `filesystem_stager_prepare.go`
  esegue il download completo).
- Il passo di estrazione usa a sua volta `DownloadSections`, che passa dal
  mirror (`/var/cache/pipelinegen/ytdlp-mirror`) invece di riusare il file già
  staggiato: il mirror non sa che la sorgente è già su disco.

## 3. Impatto

- Banda e disco doppi (fino a ~1,7 GB per una sorgente da 54 minuti) e tempo di
  staging raddoppiato: è ciò che fa scattare il timeout da 10 minuti del
  ticket [01](01-una-sorgente-lenta-uccide-il-run.md).
- Il contratto `sections_only` documentato nel runbook non descrive il
  comportamento reale: chi pianifica `clips_per_source × clip_duration` crede di
  scaricare 60 s per sorgente.

## 4. Criterio di accettazione

1. Con `download_mode: sections_only` i byte scaricati per sorgente sono
   dell'ordine della finestra richiesta (tolleranza: GOP/chunk), non del file
   intero.
2. Una sola fetch di rete per URL e per run: lo staging e l'estrazione
   condividono lo stesso artefatto (o il mirror consulta la cache di staging
   prima di scaricare).
3. Test che asserisce l'assenza di due download concorrenti per la stessa URL e
   che il mirror serve una sorgente già staggiata senza rete.

## 5. Evidenza

- Log `orchestrator: stock.stage_sources: staged source` con
  `download_section` + `bytes` (tabella al §1).
- `ps -eo pid,etime,args | grep .local/bin/yt-dlp` durante il run: due processi
  per `x2oNAJpRrfU`, due per `ZIPAubvqiIc`, due per `JBuQ7mfZ_-w`.
- Directory `/var/cache/pipelinegen/ytdlp-mirror/.fetch-*` con `.part` da
  593–722 MB nello stesso intervallo.

---

## 6. Chiusura (2026-12-10)

**Stato: FIXED (codice + test + prova live sui byte staggiati).**

- `ytdlpStockFetch` dichiara `VideoBlockCount: 1` per la singola finestra
  stock: a mirror FREDDO il downloader usa il percorso di sezione (solo la
  finestra richiesta) invece di scaricare l'intero video per ritagliarne 60 s.
  A mirror CALDO l'entry esistente viene ancora riusata senza rete.
- `DownloadWithSourceWindow` continua a copiare/linkare l'artefatto mirror in
  staging, quindi l'estrazione non riapre una seconda fetch.
- Test: `downloader/ytdlp_mirror_test.go::TestDownloadWithSourceWindow_SingleBlockColdDoesNotFetchFullSource`
  (1 sola fetch di rete, mirror vuoto). Passa.
- Prova live: la sezione staggiata per `jNQXAC9IVRw` è 163.888 byte (4 s)
  contro 533.932 byte del sorgente completo; il job che la usa chiude
  `SUCCEEDED`.
