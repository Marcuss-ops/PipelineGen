# 04 — [P1] Capabilities: snapshot in memoria e compatibilità stream-copy verificata

**Server:** Master 51 + Worker 57. **Priorità:** P1. **Data:** 2026-12-18. **Correlati:** RenderingGen #5 (avcC target prima del render), Producer `CheckFinalJobCapabilities` (`remote_final_job.go`).

## Problema

`GET /api/v1/jobs/capabilities` non deve dipendere da query pesanti, lock del DB, scansioni filesystem o processi FFmpeg avviati al momento della richiesta. Inoltre la compatibilità tra segmenti per stream-copy non si riduce a una allowlist di hash avcC: servono verifche tra tutti i segmenti dello stesso piano, altrimenti si rischiano video corrotti o problemi di riproduzione.

## Implementazione per filo e per segno

1. **Snapshot in memoria:** il Master mantiene una mappa worker→capabilities aggiornata da heartbeat/registrazione; l'endpoint la serializza. Nessun I/O nel request path. Invalidazione: cambio configurazione, worker non raggiungibile oltre TTL, cambio versione protocollo.
2. **Versionamento del protocollo:** campo `protocol_version` nella risposta; fail-closed se Producer e Master non condividono la versione (il Producer già fallisce chiuso su capability mancante — `EXECUTION_POLICY_INCOMPATIBLE` — estendere lo stesso principio alla versione).
3. **Capacità dichiarate dal worker:** lane GPU, formati supportati, fingerprint delle configurazioni codec (SPS/PPS, avcC, level, profile) dichiarati a registrazione e rivendicati a ogni heartbeat.
4. **Compatibilità stream-copy, non solo avcC:** per un piano, verificare che **tutti** i segmenti coinvolti siano mutuamente compatibili: stesso codec, parametri compatibili (risoluzione, timebase, extradata) per ogni stream copiato. La verifica è una funzione pura sul manifest, richiamabile in dry-run (ticket 06) e nel gate pre-render del Producer (RenderingGen #5). Un mismatch → rifiuto deterministico del piano, mai FFmpeg che produce un file corrotto.
5. **Scadenza:** worker non raggiungibile oltre TTL esce dallo snapshot; i job pinati su quel worker devono essere riconciliati (ticket 01 lease).

## Test obbligatori

- P95 dell'endpoint < 10 ms server-side durante la preparation concorrente di più job (benchmark con load reale).
- Piano con segmenti NVENC e x264 mescolati: rifiuto deterministico in dry-run, zero job avviati.
- Worker che muore: esce dallo snapshot entro TTL; capability check successivo riflette l'assenza.

## Accettazione

- Zero 422 di compatibilità scoperti dopo il render (oggetto del ticket RenderingGen #5 lato Producer; qui la parte Master/Worker).
- Rollback: endpoint legacy conservato dietro flag per una release.

## Tracciamento

Ticket locale; da aprire sul repo del Master. Producer-side: `CheckFinalJobCapabilities` già consuma l'inventario live; nessun cambio lato Producer salvo il campo versione.
