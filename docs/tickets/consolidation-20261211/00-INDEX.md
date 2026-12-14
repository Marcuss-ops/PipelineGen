# Consolidamento 2026-12-11 — problemi incontrati e stato reale

**Data:** 2026-12-11
**Ambito:** `refactored` (Producer 77), `VeloxEditiingg` (Master 51 / Worker 57),
host di produzione, GitHub.
**Commit del codice Producer:** `ec003941c`
**Branch Velox:** `integration/20261211` (`0f9c77c9`)

Questa wave non ripete i 14 ticket del postmortem Belén/Stefano: registra i
problemi **incontrati durante l'esecuzione del piano**, con la procedura esatta
per chiuderli. Un ticket senza prova resta `APERTO`; un ticket con codice e test
ma senza deploy è `CHIUSO-CODICE`.

> **Aggiornamento 2026-12-12 19:41Z** — `main` era a **0 commit di scarto** da
> `origin/main` alle 19:39Z (poi 1, un commit nuovo di un'altra sessione): il
> **ticket 02 è chiuso per il Producer**. Restano i due commit Master non
> pushati e i ticket 01, 03, 07. Il Producer gira `8317b62b7` con `ec003941c`
> dentro. Dettaglio in [APERTI-20261212-COSA-MANCA.md](../APERTI-20261212-COSA-MANCA.md).

## Mappa

| # | Problema | Stato | Prova che chiude |
|---|---|---|---|
| [01](01-commit-concorrenti-sessione.md) | Due sessioni committano nello stesso checkout durante il lavoro | `APERTO` (guardrail) | due agenti simulati: uno solo scrive, l'altro attende |
| [02](02-pubblicazione-main-producer.md) | `main` Producer ahead di `origin/main`; GitHub non vede gli SHA locali | `APERTO` (push) | `git rev-list --left-right --count origin/main...main` = `0 0` |
| [03](03-media-postgres-non-raggiungibile.md) | Il DB media non è raggiungibile dalla shell dell'agente | `BLOCCATO` | `reconcile-drive-identities` eseguito sull'host e report con 0 ambigui |
| [04](04-asset-store-binarie-non-tracciate.md) | 138 MB di asset store e sei binari da 86 MB nel working tree | `CHIUSO-CODICE` | `.gitignore` + `git status` pulito |
| [05](05-deploy-selftest-fixture.md) | Il selftest del deploy falliva per un manifest fixture incompleto | `CHIUSO-CODICE` | `deploy_selftest.sh` 0 failure |
| [06](06-ratchet-sql-assetreconcile.md) | 12 violazioni SQL in `assetreconcile` | `CHIUSO-CODICE` (debito baseline) | refactor verso lo store + ratchet senza baseline |
| [07](07-misure-live-bloccate.md) | Canary 3/3, 7 asset locali, backfill 6.965, `handoff_resolve_ms` | `BLOCCATO` | misure incollate nel ticket |
| [08](08-velox-integration-merge.md) | Velox ahead 6/behind 52 con 12 file sporchi | `CHIUSO-CODICE` | branch integrato, build/test verdi; deploy 51/57 |
| [09](09-tts-rate-1p1x-ignorato.md) | `tts_rate: "1.1x"` veniva ignorato dalla stima durata | `RISOLTO` (2026-12-13) | test `TestEstimateAppliesThePayloadRateMultiplier`, rieseguito verde |

## Cosa è stato chiuso davvero

- `GetFileMeta` seriale rimosso dal percorso degli asset certificati
  (`remote_final_job_stock_size.go`, 5 test).
- PTS ignoto non più indistinguibile da zero:
  `video_first_packet_pts_known` (`facts.go`, 3 test).
- Clip stock certificati dopo il cut, con riparazione canonica e SHA ricalcolato
  (`video_processor_cut_certify.go`, 2 test).
- Gate statico `entity_images.required` al submit (`required_entity_images.go`,
  5 test).
- Stima durata con WPM misurati da 250 run reali e parsing di `1.1x`
  (`speech_profiles.json`, `speech_profiles_test.go`).
- Lock operativo unico deploy/build/restart e preflight di restart
  (`scripts/lib/production-lock.sh`, selftest + deploy selftest).
- Env canonico caricato da `admin`/`velox`, marker workspace con heartbeat,
  `VELOX_REQUIRED_FIX` non aggirabile (`runtimeenv`, `gc_workspace_marker.go`).
- Checklist di wave, audit per classe d'errore, check identità asset.

## Cosa resta bloccato e perché

Le prove live richiedono una o più di queste condizioni, non disponibili da
questa shell:

1. accesso SSH a Master 51 / Worker 57;
2. esecuzione **dentro** il container/rete del Producer per raggiungere
   `pipelinegen_media` (PostgreSQL);
3. un push autorizzato su GitHub;
4. una finestra senza job attivi per il canary enforce e le tre produzioni.

Nessuna di queste è una scusa per dichiarare chiuso un ticket: ognuna ha la
procedura completa nel proprio file.
