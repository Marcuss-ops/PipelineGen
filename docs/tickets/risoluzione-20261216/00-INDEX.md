# Risoluzione 2026-12-16 — un ticket per ogni problema ancora aperto

**Data:** 2026-12-16 19:46Z
**Fonte:** [analisi 10](../perf-max-speed-audit-20261216/10-stato-live-e-analisi-job-garlasco-malanga-20261216.md) + verifica live di codice, systemd, `/etc/renderinggen/renderinggen.yaml`, `config.yaml`, DB SQLite (sola lettura), journal.
**Regola:** ogni ticket ha evidenza, causa, passi esatti, verifica e rollback. Un ticket si chiude solo con una prova (comando e output, oppure misure su job reale).

**Stato live 19:46Z:** `renderinggen-worker` 19:37:15Z (`gpu_lanes=3`, 3 socket), `pipelinegen` 19:39:29Z, `/ready` `gpu_admission {lanes: 3, slots: 3, parity_ok: true}`. Coda vuota, ancora nessun render post-deploy.

**Aggiornamento 17/12, 09:11 UTC:** il [ticket 10](10-P1-canary-post-deploy-e-misure-chiusura.md)
riporta misure live e l'ordine di completamento. Sono attive 3 corsie GPU e
2 lane longform. Il [ticket 15](15-P0-finestra-video-insufficiente-dopo-tts.md)
documenta il blocco dei canarini post-deploy. La mappa sotto riporta
anche lo stato storico del 16/12.

## Mappa

| # | Priorità | Problema | Stato 19:40Z |
|---|---|---|---|
| [01](01-P1-lane-longform-capacity-1.md) | P1 | Coda longform seriale: `script_longform_max_concurrent` resta 1 (547 min di attesa su 15 job) | APERTO |
| [02](02-P1-gpu-lanes-3-restart-parita.md) | P1 | Corsie GPU ferme a 2: daemon C e YAML già a 3, mancano commit, restart e verifica parità | QUASI CHIUSO dal 20:00Z: 3/3 live (commit `0d265db21`), override env `/etc/pipelinegen/pipelinegen.env` corretto, VRAM a riposo 1161 MiB; manca verifica sotto carico + canary |
| [03](03-P1-ready-cache-ttl-15s-endpoint-lenti.md) | P1 | `/ready` risponde ancora 3,3–4,4 s: TTL 15 s scade tra un poll e l'altro; restano endpoint lenti | PARZIALE (parte A live 20:13Z; stale-while-revalidate nel working tree, non deployato; parte B aperta) |
| [04](04-P1-chronon-cache-per-pass-build-release.md) | P1 | Cache per-pass Chronon non implementate; build ora sbloccabile (vcpkg ripristinato) | APERTO |
| [05](05-P1-consegna-malanga-01.md) | P1 | `malanga_01` annullato alle 15:59 e mai reinviato | APERTO |
| [06](06-P1-consegna-garlasco-only-06-canary.md) | P1 | `garlasco_only_06` fallito su `window_past_source` col binario vecchio | APERTO |
| [07](07-P1-consegna-garlasco-garofano-9-episodi.md) | P1 | `garlasco_garofano_serie10`: 9 episodi su 10 annullati il 15/12 e mai reinviati | APERTO |
| [08](08-P1-riesecuzioni-duplicate-guardrail.md) | P1 | Episodi già `SUCCEEDED` ri-eseguiti da zero (05, 08, 09, 10): ~2,9 h di render ripetuto | **GUARDRAIL CHIUSO** (`9dddca580`, `cc03093a3`, deploy verificato); restano archivio Drive degli output duplicati e origine dei submit 08:03Z |
| [09](09-P2-retention-db-e-dimensioni.md) | P2 | Retention e bug `incremental_vacuum` | **CHIUSO** (`9dddca580`, `1dd0103ac`, `477ae0f62`, deploy `cc03093a3`) |
| [10](10-P1-canary-post-deploy-e-misure-chiusura.md) | P1 | Nessun render dopo il deploy: mancano tutte le misure di chiusura di 01/02/04/08/09 | APERTO |
| [11](11-P1-code-finali-audio-compile-remote-final-job.md) | P1 | Code finali: `audio_compile` 100–262 s e `remote_final_job` 150–326 s per episodio | APERTO |
| [12](12-P2-estrazione-drive-materialize.md) | P2 | Estrazione clip/Drive/`asset.text.materialize`: 25 s/clip, 207 s/job extract, 35 s/job materialize | APERTO |
| [13](13-P2-garlasco-only-08-payload-v4.md) | P2 | `garlasco_only_08` v4: payload modificato non committato, job annullato dopo 60,9 min | **CHIUSO** (20:10Z) — caso B: il deliverable ufficiale resta v1 `SUCCEEDED`; nessun nuovo submit |
| [15](15-P0-finestra-video-insufficiente-dopo-tts.md) | P0 | Finestra insufficiente dopo il TTS, 18 fallimenti post-deploy osservati | APERTO 17/12 |
| [14](14-P2-sprechi-go-claim-aging-ready-retry-embedding-log.md) | P2 | Sprechi Go dall'audit 20:06Z: timeout cleanup 2 min, claim aging, retry sweeper, `/ready` sync, cache embedding, log migrazioni | **IMPLEMENTATO, TESTATO E PRESENTE SU `main`** (`c7c399c2d`); verifica deploy/restart ancora da acquisire |

## Ticket sul profilo video aggiunti il 17/12

| Ticket | Priorità | Problema verificato | Stato |
|---|---|---|---|
| [16](16-P0-final-job-avcc-incompatibile-dopo-render.md) | P0 | Due overlay NVENC verificati sui byte sono stati rifiutati da piani misti x264 | REPO COMPLETATO 17/12 (required avcC propagato + rifiuto anticipato); resta canarino live |
| [17](17-P1-renderinggen-doppia-codifica-overlay.md) | P1 | Il percorso canonico overlay può eseguire NVENC seguito da x264 | TEST REPO PRONTI 17/12; A/B live da eseguire, switch off |
| [18](18-P1-riuso-overlay-senza-avcc-richiesto.md) | P1 | Il riuso localizzato non controlla l'identità richiesta dall'episodio | IMPLEMENTATO E TESTATO 17/12; resta canarino misto live |
| [19](19-P2-stock-varianti-nvenc-negoziazione.md) | P2 | Lo stock gestito dal Master forza la lane x264 | DECISIONE ANTICIPATA TESTATA 17/12; variante NVENC stock rinviata al gate economico |
| [20](20-P2-metriche-remux-e-ricodifica.md) | P2 | Il contatore di canonicalizzazione unisce remux e ricodifica | IMPLEMENTATO E TESTATO 17/12; resta conferma live su piano di staging |
| [21](21-P2-verify-agent-tmpfs-saturo.md) | P2 | Cache RenderingGen su tmpfs satura `/tmp` e blocca `verify-agent` | PREFLIGHT RUNNER IMPLEMENTATO E TESTATO 17/12; migrazione cache worker live operativa |

### Cosa resta da fare (solo live, aggiornato 17/12)

Il codice, i test e la documentazione dei ticket 16–21 sono completati in
repository; queste sono le prove live che mancano per chiuderli:

1. **16 + 18 — canarino misto stock + overlay.** Commit/deploy drenato, poi
   episodio breve misto con release SHA identificabile: verificare
   `handoff_avcc=7201ce80…`, nessun `source_decoder_configuration`, tutti i
   segmenti con la stessa identità, `SUCCEEDED`, durata A/V, ricevute e
   destinazione. Ripetere a cache calda e registrare hit/miss, render effettivi
   e hit validati. Solo allora chiudere 16 e 18.
2. **20 — conferma metriche.** Sul piano di staging verificare che la somma
   degli esiti (`passthrough_receipt`, `passthrough_probe`, `remux_copy`,
   `encode_x264`, failure) coincida con gli artifact esaminati e che
   `canonicalize_overlay_ms` resti il wall totale; conservare p50/p95 a cache
   fredda e calda. La misura supporta l'A/B di 17.
3. **17 — A/B sessione diretta x264.** Stesso piano/hardware/versione Chronon:
   `canonical_x264` esplicito contro `NVENC + post-pass`, clip brevi/lunghe/con
   effetti a 1 e 3 corsie; misurare wall, GPU, CPU, memoria e contatori,
   verificare un solo encode e parità di output. Attivare lo switch solo se
   migliora end-to-end; altrimenti chiudere con il profilo della risorsa
   limitante.
4. **19 — gate economico stock NVENC.** Inventariare un episodio misto,
   preparare in staging rendition NVENC solo per gli asset bloccanti, estendere
   il contratto Master per selezionarle esplicitamente, eseguire due run
   comparabili (x264 vs NVENC omogeneo, cache fredda/calda) e misurare wall e
   spazio. Nessuna variante al catalogo prima di questa prova.
5. **21 — migrazione cache worker.** A render attivi terminati, spostare
   `artifact_store.local_cache_dir` da `/tmp` a un disco capiente, dimensionare
   `l2_max_bytes` con margine (40 GiB non entra nei ~39 GiB liberi del root),
   preparare directory/workspace, riavviare drenato, verificare `/ready`, 3
   corsie, hit/miss/evizioni, render freddo/caldo e `make verify-agent` con
   worker attivo; recuperare la vecchia cache solo dopo retention approvata.

La mappa del 16/12 e l'ordine storico sotto restano invariati.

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
