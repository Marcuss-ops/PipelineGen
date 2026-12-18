# PipelineGen #140 — [P0] Validazione Master V2 anticipata e dry-run del piano finale

Fonte: https://github.com/Marcuss-ops/PipelineGen/issues/140

Stato GitHub: open; aggiornamento: 2026-12-18T06:44:50Z

# 10 — [P0] Validazione Master V2 anticipata e dry-run del piano finale

**Stato:** aperto / da implementare o certificare. **Data:** 2026-12-18. **Owner tecnico:** PipelineGen. Fonte: report telemetrico fornito (13–17/12), repository main consultato il 18/12; i dati live non sono stati riletti. I target sono proposti, non risultati già ottenuti.

## Evidenza
Report HTTP 422 invalid_v2_plan/LOCAL_ENCODE_FORBIDDEN dopo render/audio completi. internal/capabilities/scripts/finaljob/final_job_plan_prepare.go e internal/platform/media/finaljob/segment_prepare.go:66/479/550 mostrano prepare e runtime copy-only (fragment format v12). Non tutti gli errori possono essere conosciuti prima che i byte di render esistano.
## Implementazione
1. Catalogare 422 con payload redatto, schema/consumer version, request ID, rule/JSON path e log Master; distinguere schema invalid, missing refs, invalid durations/grid, copy eligibility e transitori. Registrare stesso plan revision a producer/consumer.
2. Estrarre validator V2 condiviso o versionato per API Master e Producer (gold contract fixtures in entrambi i repo). Compilare piano preliminare con placeholder esplicitamente typed per output futuri: controllo struttura, timeline ratio/frame count, stock/asset ownership, track placements, clip windows, audio budget, source identity e capability. Non inviare placeholder all'assemble.
3. Gate dopo TTS (ticket 07) prima render: simulare tutti i placement usando certificate e target identity ticket 11, verificare assembly copy lane, schema e capacità; fallire se impossibile. Raccogliere tutte le violazioni, non convertire 422 deterministici in retry job intero.
4. Dopo ogni render certificare i byte e il target avcC prima di registrare artifact; prima handoff eseguire stessa validazione V2 completa con actual hash/frame count, manifest e delivery. Per discrepancy bloccare solo artifact/scene da rifare con piano coerente; mai avviare encode in assembler.
5. Version negotiation esplicita, fail closed se Master non supporta schema/capabilities, dry-run idempotente senza enqueue/transfer/upload, logging phase e cause.
## Accettazione
- Contract test producer/master: malformed JSON, unknown field/schema version, gap/overlap, window beyond count, mix avcC, source mancante, stock slot, audio corto; ogni deterministico noto respinto prima di submit GPU e niente job remoto creato.
- Fixture validi e real end-to-end con schema matching; errori noti solo a bytes certificati respinti alla singola scena. P95 dry-run cached e RTT separati.
- Rollback shadow compare prima enforce, conservare final validate; collegato #124/#127/#114, ticket 07/11.

## Documento operativo
[Ticket Markdown](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/10-final-plan-v2-dryrun.md) (branch di documentazione, non produzione).
