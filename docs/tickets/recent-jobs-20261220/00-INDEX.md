# Analisi job recenti — 20 dicembre 2026

**Fonte live:** API locale `127.0.0.1:8000`, `GET /api/jobs?limit=250` e `GET /api/jobs/{id}/full`, letti il 20/12/2026 intorno alle 18:30 UTC. Intervallo delle attività: 09:30–18:29 UTC.

**Snapshot:** 250 job: 195 `SUCCEEDED`, 29 `FAILED`, 9 `CANCELLED`, 12 `QUEUED`, 5 `RUNNING`. Il servizio interrogato dichiara PipelineGen `fe8e78138`, binario `refactored/bin/pipelinegen`, worker `YOutube`, avvio 18:18Z. Questo endpoint non identifica Producer 77; non attribuire questi job a Producer 77 senza una seconda verifica sul Producer.

La lettura è stata solo GET. Non sono stati ritentati, cancellati, modificati o inviati job. Gli stati sono uno snapshot e possono essere cambiati dopo la lettura.

## Ordine di intervento

| Ticket | Priorità | Evidenza principale | Risultato richiesto |
|---|---:|---|---|
| [RJ-01 — Partial success ritenta errori deterministici](01-partial-success-retry.md) | P0 | item `retryable=false` terminati dopo due retry | classificazione per segmento; errore originario conservato |
| [RJ-02 — Staging condiviso rimosso durante il job](02-staging-root-lifecycle.md) | P1 | job falliti con `stock_pipeline_staging: no such file or directory` | directory stabile e cleanup coordinato con lease |
| [RJ-03 — Finestre clip oltre la durata utile della sorgente](03-clip-window-eof.md) | P0 | 11 item con `ffprobe_validation_failed`, output corto di 2–2,4 s | finestre validate prima dell’invio e taglio misurato correttamente |
| [RJ-04 — Ricevuta audio per sorgenti mute](04-copyright-receipt-no-audio.md) | P1 | due segmenti `unavailable_no_audio` | policy esplicita per sorgenti senza audio |
| [RJ-05 — Verifica dei batch parziali e degli artefatti residui](05-batch-partial-verification.md) | P1 | report Chicago/Lil Durk/Whack100 documentano asset consegnati da tentativi falliti | manifest cumulativo e verifica delle consegne |

## Registro dei 29 job falliti

### `youtube_clip.extract` — 14 fallimenti

| Famiglia | Job | Dettaglio verificato | Ticket |
|---|---|---|---|
| Clip più corte della richiesta | `job_1797788976380577493_ed666c6e`, `job_1797788976391005708_10d90824`, `job_1797785575550146188_ba19c9e5`, `job_1797785571520143841_c467cb55`, `job_1797785563345250717_167474b8`, `job_1797785550765976728_ce789c47`, `job_1797785287565071886_d1dd3c28`, `job_1797783320301782895_3985663b`, `job_1797783306213748110_24a5d7b3`, `job_1797765545321085851_34320794`, `job_1797760790230439621_8b030350` | 2–2,4 s in meno; item `retryable=false`; dieci record finali ridotti a `retry exhausted (2/2)`, uno conserva l’errore terminale | RJ-01, RJ-03 |
| Trattamento audio non applicabile | `job_1797785548734985122_68b781ee` | `COPYRIGHT_RECEIPT_AUDIO: status="unavailable_no_audio" applied=false, want applied`; due finestre | RJ-01, RJ-04 |
| Staging sorgente mancante | `job_1797783310234090706_b573b398`, `job_1797783308223698191_e302b12b` | `section_staging_failed`; `/var/tmp/pipelinegen/stock_pipeline_staging` inesistente; item terminali | RJ-02 |

Riproduzione concreta: `job_1797788976380577493_ed666c6e` ha processato due segmenti; `yt_lwg82pJbvw0_33_37_v1` è fallito perché il file atteso da 4 s dura 2 s. `job_1797788976391005708_10d90824` ripete lo schema per `yt_M3vZqnQxj14_517_526_v1` (9 s richiesti, 6,8 s prodotti). L’evento contiene la causa; `jobs.error` finale mostra soltanto `retry exhausted (2/2)`.

### `script.generate` — 15 fallimenti

| Job | Causa osservata | Ticket già dettagliato |
|---|---|---|
| `job_1797772964640318215_fd8c178e` | clip-only senza render certificato `it`; il sorgente non viene passato come fallback | [SG-08](../script-generate-20261220/08-sottotitoli.md), [SG-04](../script-generate-20261220/04-preflight.md) |
| `job_1797770371118364008_b36bced1` | encode piano audio Rust in timeout | [SG-11](../script-generate-20261220/11-errori-terminali.md), [SG-12](../script-generate-20261220/12-ripresa.md) |
| `job_1797768958089983332_4d36749b` | audio clip 24,9 min fuori dal budget 25–32 min | [SG-10](../script-generate-20261220/10-budget-durata.md) |
| `job_1797768948481568109_85690064`, `job_1797768512607115513_5a8ac617` | epilogo 10,0 min contro 10–15, o 11,0 min contro 6–9 | [SG-10](../script-generate-20261220/10-budget-durata.md) |
| `job_1797768871555602226_edf2444e`, `job_1797759015541057664_45897235` | pool finale con due cartelle stock | [SG-06](../script-generate-20261220/06-stock.md) |
| `job_1797768392217549741_1179eec3`, `job_1797768018546827545_0fd87bac`, `job_1797767631062707701_5f5c06ea` | finestra audio oltre durata fisica: 9.542>9.500 ms, 4.400>4.000 ms, 12.800>8.000 ms | [SG-01](../script-generate-20261220/01-durata-sorgente.md), [SG-02](../script-generate-20261220/02-finestre-audio-video.md) |
| `job_1797762069038082550_5433534a` | audio certificato 1.232,1 s, minimo richiesto 1.500 s | [SG-10](../script-generate-20261220/10-budget-durata.md) |
| `job_1797759673522376550_1cc3d795`, `job_1797759371514701971_d79c1eca` | asset finale non ammesso (`asset_not_registered`) | [SG-07](../script-generate-20261220/07-asset-remoti.md) |
| `job_1797753688517945467_807dd1f7` | Argos locale non disponibile per tradurre sottotitoli | [SG-08](../script-generate-20261220/08-sottotitoli.md) |
| `job_1797751954257414947_daf82616` | daemon RenderingGen termina con exit code 1 | [SG-11](../script-generate-20261220/11-errori-terminali.md), [SG-12](../script-generate-20261220/12-ripresa.md) |

### Annullamenti

Cinque job annullati conservano una deadline/cancellazione tecnica: `job_1797770293525282078_5243147d`, `job_1797770201711511522_2d190e1c`, `job_1797769526048720998_f8e3b52f`, `job_1797762626284972445_a68975a7` (Rust audio context cancelled) e `job_1797755814809725801_191b98fd` (render localizzato context cancelled). Sono coperti da SG-11/SG-12. Quattro (`job_1797788907089103534_76613d34`, `job_1797784752006066261_b9b0f7f9`, `job_1797783008981661092_29247790`, `job_1797781382038121215_9cef2ce6`) risultano annullati senza errore; il record non distingue annullamento utente, cleanup o parent cancellation.

## Attività aperte nello snapshot

Risultavano 5 `RUNNING` e 12 `QUEUED`, incluso `script.generate` `job_1797790725106059907_971f1715` e 11 job di estrazione/cleanup. Non sono dichiarati falliti o completati in questo documento. Prima di retry o nuova submission, ricontrollare lo stato e riconciliare l’idempotency key.

## Limiti dell’evidenza

- L’API locale risponde come worker `YOutube`; non prova identità/build di Producer 77.
- I 250 record sono un limite di query, non lo storico assoluto del giorno.
- Per i clip job gli eventi `extraction_failed` espongono errori per segmento; `jobs.error` li riduce spesso a `retry exhausted (2/2)`.
- Un file Drive presente non prova da solo che sia la revisione finale o che non ci siano duplicati.

## Stato delle correzioni locali

Le modifiche al sorgente e i criteri ancora aperti sono registrati in [IMPLEMENTATION-STATUS.md](IMPLEMENTATION-STATUS.md). RJ-01 ha una correzione implementata; RJ-02, RJ-03 e RJ-05 sono parziali; RJ-04 resta fail-closed usando la policy audio già implementata. Nessun ticket è dichiarato chiuso senza esecuzione delle verifiche richieste.
