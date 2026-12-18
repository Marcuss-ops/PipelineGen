# PipelineGen #141 — [P1] Assembly locale condizionale e consegna finale asincrona

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/141

Stato GitHub: open; aggiornamento: 2026-12-18T06:48:33Z

# 17 — [P1] Assembly locale condizionale e consegna finale asincrona

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report 150–432s remote_final_job (queue 144–347s su un worker, 40–85s execution, handoff); sostiene tutti i segmenti locali, ma il codice final_job_plan_prepare.go:325–334,397–409 permette stock Master-owned non ispezionabile dal Producer. Non è vero per tutti i job che tutto sia locale e avcC uniforme. segment_prepare.go v12 copy-only. Un concat da 1 GB non è zero-copy fisico e tempo dipende da IO/probe.
## Implementazione
1. Definire local execution eligibility con manifest completo e certificato: ogni stock/overlay/fragment, video frame counts, closed GOP/IDR e identity comune (ticket 11), audio SHA/durata/codec, local path disponibile, disk reservation (ticket 01); ownership e signature della revisione Master V2. Se uno manca, fallback remoto o staging consentito prima dell'ammissione, non bypass.
2. Riutilizzare lo stesso assembler e validator copy-only del Master come executor locale (package/version condivisi o worker local con capability); non introdurre concat ad hoc che aggira contratto. Fissare concat order, -c:v copy, audio final già codificato e policy mux, mapping/timebase/PTS/DTS, output temp su stesso mount, no runtime encode. Post-probe frame/duration, avcC, stream count e decode A/V; hash e atomic publish.
3. Planner sceglie local vs remote in base a eligibility, data locality, budget disco e slot executor; log decision+motivo. Stock Master può essere local solo dopo attestazione e disponibilità bytes immutabili. Evitare trasferimenti WAN in local lane.
4. Outbox finale durable (analogo ticket 14): LOCAL_READY non equivale a PUBLISHED/DELIVERED se Drive è richiesto. Rilasciare slot generation/assembly, job parent waiting delivery senza occupazione; upload resumable/idempotente per SHA+destination, checksum remoto, retry e reconciliation, pin file fino a conferma.
5. Contratto consumer/UI: stati distinti, output disponibile localmente quando verificato, notifiche/URL finali solo dopo consegna, policy cancellation e failure delivery separata. Gradual rollout su singolo episodio omogeneo.
## Accettazione
- Golden sullo stesso piano local/remote, metadata/frame sequence, audio sync e output decode equivalenti (container hash può variare con mux metadata), no encode. Test stock non locale, mix avcC, disk insufficiente, crash durante mux/upload, duplicate request e retry.
- A/B >=3 video da 40 min: handoff/queue/assemble/verification/upload separati, bytes WAN e P95 time LOCAL_READY/DELIVERED; target iniziale ridurre tempo prima output locale, non garantire 3–5s. Rollback route remote con outbox riconciliata; dipende 01/10/11/19.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/17-local-copy-assembly-async-delivery.md) (branch di documentazione, non produzione).
