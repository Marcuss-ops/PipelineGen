# PipelineGen #142 — [P2] Staging yt-dlp: raggruppare finestre e riutilizzare download in modo bounded

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/142

Stato GitHub: open; aggiornamento: 2026-12-18T06:47:57Z

# 15 — [P2] Staging yt-dlp: raggruppare finestre e riutilizzare download in modo bounded

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report youtube.section_staging media 83,6s, ~31% dell'attivo 16–17/12. #135 documenta che 772/777 finestre erano uniche: non attribuire il costo principalmente a duplicati. Non abbiamo live trace per separare startup yt-dlp da network.
## Implementazione
1. Misurare per source/video id e job: resolve metadata/extractor, avvio processo, request/TTFB, bytes e download, retries, seek/section merge, ffmpeg cut, cache hit, staging disk. Raccogliere interval distribution e gap, non solo total.
2. Creare planner staging deterministico che raggruppa intervalli sovrapposti/vicini per medesimo source ID + formato/representation/etag o digest e recipe; scegliere section singole vs merged vs download integrale stimando byte/range/gap e budget disco/network. Non scaricare video interi indiscriminatamente; evitare cross-owner reuse non autorizzato.
3. Singleflight per metadata e download equivalenti; cache content-addressed e index intervalli con checksum, range origin e proof di copertura; TTL/LRU/lease, max concurrency per host e backoff rate-limit. Su retry riprendere staged validi, partial temp non pubblicati, atomic rename, fsync e pin fino ai cut; cleanup cancellazione.
4. Mapping range assoluto→staged offset e keyframe index; ogni clip mantiene frame window esatta e certificazione target ticket 13. Separare fetch e cut pipeline bounded per alimentare CPU/GPU senza saturare disco; nessun bypass di policy/provenienza.
## Accettazione
- Fixture 11 cut sparsi, sovrapposti e disgiunti, diversi format, source cambiata, interrupted download e retry, budget insufficient, 429/timeout; output frame/metadata identici al baseline.
- A/B su sorgenti reali autorizzate con medesime finestre: startup count, bytes scaricati, staging p95, wall e disk peak; target -25% staging senza aumento eccessivo bytes/peak, altrimenti mantenere strategia section. Rollback planner legacy per nuovi job.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/15-youtube-section-staging.md) (branch di documentazione, non produzione).
