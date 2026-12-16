# Risoluzione 2026-12-16 — un ticket per ogni problema ancora aperto

**Data:** 2026-12-16 19:40Z
**Fonte:** [analisi 10](../perf-max-speed-audit-20261216/10-stato-live-e-analisi-job-garlasco-malanga-20261216.md) + verifica live di codice, systemd, `/etc/renderinggen/renderinggen.yaml`, `config.yaml`, DB SQLite (sola lettura), journal.
**Regola:** ogni ticket ha evidenza, causa, passi esatti, verifica e rollback. Un ticket si chiude solo con una prova (comando e output, oppure misure su job reale).

**Nota di concorrenza:** tra le 19:09Z e le 19:35Z un'altra sessione ha già preparato parte dei fix in working tree e in parte live (ripristino `Chronon3d/vcpkg_installed`, `chronon3d-c.service`, `gpu-slots.conf` a 3, `renderinggen.yaml` a 3 corsie, Whisper idle-unload). Questa wave non tocca quei file e registra per ogni ticket cosa è già fatto e cosa manca.

## Mappa

| # | Priorità | Problema | Stato 19:40Z |
|---|---|---|---|
| [01](01-P1-lane-longform-capacity-1.md) | P1 | Coda longform seriale: `script_longform_max_concurrent` resta 1 (547 min di attesa su 15 job) | APERTO |
| [02](02-P1-gpu-lanes-3-restart-parita.md) | P1 | Corsie GPU ferme a 2: daemon C e YAML già a 3, mancano commit, restart e verifica parità | PARZIALE (fatto in parte dall'altra sessione) |
| [03](03-P1-ready-cache-ttl-15s-endpoint-lenti.md) | P1 | `/ready` risponde ancora 3,3–4,4 s: TTL 15 s scade tra un poll e l'altro; restano endpoint lenti | APERTO |
| [04](04-P1-chronon-cache-per-pass-build-release.md) | P1 | Cache per-pass Chronon non implementate; build ora sbloccabile (vcpkg ripristinato) | APERTO |
| [05](05-P1-consegna-malanga-01.md) | P1 | `malanga_01` annullato alle 15:59 e mai reinviato | APERTO |
| [06](06-P1-consegna-garlasco-only-06-canary.md) | P1 | `garlasco_only_06` fallito su `window_past_source` col binario vecchio | APERTO |
| [07](07-P1-consegna-garlasco-garofano-9-episodi.md) | P1 | `garlasco_garofano_serie10`: 9 episodi su 10 annullati il 15/12 e mai reinviati | APERTO |
| [08](08-P1-riesecuzioni-duplicate-guardrail.md) | P1 | Episodi già `SUCCEEDED` ri-eseguiti da zero (05, 08, 09, 10): ~2,9 h di render ripetuto e nessun guardrail | APERTO |
| [09](09-P2-retention-db-e-dimensioni.md) | P2 | Retention non ancora eseguita col nuovo binario; dimensioni DB 2,49 GB + 741 MB; bug latente `incremental_vacuum` no-op | APERTO |
| [10](10-P1-canary-post-deploy-e-misure-chiusura.md) | P1 | Nessun render dopo il deploy: mancano tutte le misure di chiusura di 01/02/04/08/09 | APERTO |
| [11](11-P1-code-finali-audio-compile-remote-final-job.md) | P1 | Code finali: `audio_compile` 100–262 s e `remote_final_job` 150–326 s per episodio | APERTO |
| [12](12-P2-estrazione-drive-materialize.md) | P2 | Estrazione clip/Drive/`asset.text.materialize`: 25 s/clip, 207 s/job extract, 35 s/job materialize | APERTO |
| [13](13-P2-garlasco-only-08-payload-v4.md) | P2 | `garlasco_only_08` v4: payload modificato non committato, job annullato dopo 60,9 min | APERTO |

## Ordine consigliato

1. **02** (chiudere il restart a 3 corsie già preparato) → **01** (A/B misurato su 2 lane longform) → **10** (canary di chiusura).
2. **05, 06, 07** (consegne mancanti; 06 è anche il canary del fix Bug A).
3. **03** (`/ready` TTL) e **09** (retention + VACUUM).
4. **11, 12** (code finali e pipeline estrazione).
5. **04** (dopo il Passo 0 sul binario Release) e **08** (guardrail ri-esecuzioni), **13** (decisione payload 08).

## Collegamenti

- Wave forense: [perf-max-speed-audit-20261216/00-INDEX.md](../perf-max-speed-audit-20261216/00-INDEX.md)
- Stato e misure del 16/12: [10-stato-live-e-analisi-job-garlasco-malanga-20261216.md](../perf-max-speed-audit-20261216/10-stato-live-e-analisi-job-garlasco-malanga-20261216.md)
- Misure originali: [perf-waste-20261216/00-INDEX.md](../perf-waste-20261216/00-INDEX.md)
