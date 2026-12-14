# Sprechi misurati nel codice — wave 2026-12-14

**Data:** 2026-12-14
**Priorità:** P1 (nessuno blocca la produzione; tre rendono invisibile lo spreco che
si vuole tagliare)
**Area:** osservabilità dei render, trasferimenti, materializzazione sorgenti,
metriche audio, metriche di cache, post-processing TTS
**Stato:** CODICE REPOSITORY COMPLETATO (8/8 fix e test; restano solo verifiche post-deploy / scrape esterno)
**Fonte numeri:** database di osservabilità
`data/observability/api_requests.db.sqlite`, database job
`data/jobs/jobs.db.sqlite`, journal `pipelinegen.service`, cache render in
PostgreSQL `localized_render_reuse`, endpoint `/metrics` del Producer.

## Perché questa wave

L'analisi dei job del 10–14 dicembre mostra che il render delle clip è il costo
dominante: nel run freddo del job `garlasco_revisione_stasi_20261214` (45 clip,
1 lingua) il 78% del wall è attesa dei render (`generate` 970 s su 1250 s), e il
run caldo con gli stessi checkpoint chiude in 366 s. Per tagliare quello spreco
serve misura: senza dati corretti non si distingue un render doppio da un render
nuovo, né un trasferimento ripetuto da uno necessario.

Leggendo il codice che produce quelle misure ho trovato otto difetti. Tre
riguardano la misura (ticket 01, 02, 05), due riguardano lavoro ripetuto o
contato due volte (03, 04), uno riguarda un processo spawn per ogni segmento
audio (06), due riguardano il report che si legge in esercizio (07, 08).

## Ordine di lavoro consigliato

| # | Ticket | Costo fix | Guadagno atteso |
|---|---|---|---|
| 01 | [identità del render](01-waste-audit-render-identity.md) | basso | rende leggibile lo spreco dei render (metrica oggi sempre 0) |
| 02 | [byte dei trasferimenti](02-bytes-trasferiti-non-misurati.md) | basso | rende leggibile il traffico per clip |
| 03 | [hash sorgente ripetuto](03-hash-sorgente-ripetuto.md) | basso (causa corretta) | una sola memo di verifica per processo invece di una per layer |
| 04 | [metriche TTS doppie sul resume](04-tts-metrics-doppiate-su-resume.md) | basso | report audio corretti |
| 05 | [metrica di riuso non raccolta](05-metrica-riuso-render-non-raccolta.md) | basso (config) | hit rate della cache render visibile |
| 06 | [audio post per segmento](06-audio-post-un-processo-per-segmento.md) | medio | fino a ~180 s di CPU per job, in parte sovrapposti |
| 07 | [report prestazioni non legge i job](07-report-prestazioni-non-legge-i-job.md) | basso | il report fasi+sprechi torna utilizzabile |
| 08 | [script_gemma somma parallela](08-fase-script-gemma-somma-parallela.md) | basso | il report non indica più l'LLM come collo di bottiglia |

## Regola

Un ticket si chiude solo con un comando e il suo esito. La misura "prima" è già
in ogni ticket; la misura "dopo" deve avere lo stesso comando.

## Collegamenti

- Analisi delle fasi e dei tempi: [`docs/operations/TICKET-FINAL-JOB-SPEEDUP-LEVERS-2026-11-02.md`](../../operations/TICKET-FINAL-JOB-SPEEDUP-LEVERS-2026-11-02.md)
- Proiezione dello spreco: `internal/capabilities/scripts/performance/waste.go`
- Indice generale: [`../00-INDEX.md`](../00-INDEX.md)

## Checklist completamento (2026-12-14)

- [x] 01 — Identità render e report duplicati: implementazione e test.
- [x] 02 — Byte trasferiti: registrazione batch-aware e test.
- [x] 03 — Hash sorgente: verifier condiviso e test di memo/mismatch.
- [x] 04 — Metriche TTS: copia unica su resume/cache e test.
- [x] 05 — Cache render: metrica e route autenticata coperti da test.
- [x] 06 — Audio post: durata da edit map, secondo processo eliminato e fallback testato.
- [x] 07 — Report prestazioni: DB job condiviso e test; query su binario reale già verificata.
- [x] 08 — Fasi sum/wall: percentuali corrette, wall `generate` e test; output reale già verificato.
- [ ] Misure dopo su job/GPU dopo deploy (01–04, 06): richiedono nuovi job live.
- [ ] Scrape Prometheus 24h e allarmi (05): configurazione esterna a questo repository.

## Stato di chiusura (2026-12-14)

| # | Ticket | Stato | Prova |
|---|---|---|---|
| 01 | identità del render | FATTO | `go test ./internal/capabilities/scripts/renderqueue/` ok; nuovo `render_queue_phase_identity_test.go` |
| 02 | byte dei trasferimenti | FATTO | stesso test: `output_size_bytes` sull'upload |
| 03 | hash sorgente | FATTO, causa corretta | `digest.Shared()` + `shared_test.go`; la memo esisteva già, era duplicata per layer |
| 04 | metriche TTS doppie | FATTO | `runner_audio_metrics_once_test.go` |
| 05 | metrica di riuso | FATTO (scrape fuori repo) | `routes_metrics_test.go`; `overlay_render_cache_requests_total` |
| 06 | audio post per segmento | IMPLEMENTATO | metrica prima: 103,256 s `silence_edit` + 39,823 s `probe` / 25; `Probe` eliminato sul percorso con edit map; test durata/fallback verdi |
| 07 | report prestazioni | FATTO | `cli.JobsDBForReport` + verifica sul binario reale |
| 08 | script_gemma somma | FATTO | `phase_kind_test.go` + `job-timings` reale: `(sum)` e `-` in `% wall` |

Resta fuori dal repository lo scrape Prometheus e gli allarmi (05). Le misure
"dopo" richiedono un deploy e nuovi job live; i percorsi di codice sono
completati e testati. Per il ticket 06 la misura prima ha selezionato un fix
conservativo: il probe costava il 27,8% del tempo `audio_post` osservato.
