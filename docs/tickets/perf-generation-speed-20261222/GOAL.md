# GOAL — completare i criteri di accettazione raggiungibili nel repository (wave VS)

**Impostato:** 2026-12-22 · **Responsabile:** sessione corrente
**Obiettivo:** chiudere, con codice + test + prove eseguibili offline, tutti i criteri di accettazione della wave VS che non richiedono GPU live, restart di servizi, deploy o approvazione umana. Ogni criterio non raggiungibile resta esplicitamente bloccato con il motivo: non viene dichiarato chiuso.

## Regole di questa esecuzione

1. Nessun job attivo è stato toccato: al momento della verifica (`/api/jobs` alle 13:5x UTC) gli ultimi 20 job sono tutti terminali. Nessun submit, cancel o restart è stato usato per chiudere un criterio.
2. Nessuna modifica a `config.yaml` effettiva, drop-in systemd o binari in esecuzione. Il servizio attivo riporta `77ee35eeb`, precedente ai commit `3dc96533b`/`3ff228b71`: i criteri che richiedono il nuovo SHA distribuito restano APERTI.
3. Ogni todo chiuso riporta: file modificato, comando di test eseguito, esito. Un criterio senza prova non viene spuntato.
4. I criteri con GPU, canary, deploy o scelta editoriale sono **BLOCKED**, non "fatti": VS-07, VS-09, VS-10, VS-11, VS-25 e le parti live di VS-01/02/04/05/08/17/23/26.

## Matrice dei criteri

| Ticket | Criterio raggiungibile offline | Criterio bloccato |
|---|---|---|
| VS-01 | test fingerprint su piani completi; decisione e test `CertificateMS`; matrice di attribuzione dai log/receipt | SHA distribuito; canary cross-episodio |
| VS-02 | chiave variante unica; test burn-in/ASS; dedup del piano sintetico | canary 185 placement → ~38 varianti |
| VS-03 | registro in volo + test concorrenza/cancel/failure | lease ObjectStore cross-process |
| VS-04 | test cross-run; hydrator test; policy documentata | hit reali Sauce 02 |
| VS-05 | store per artefatto; retry ibrido; ricevuta recupero; replay offline | replay job live |
| VS-06 | eventi e contatori; test formati; report waste | `/metrics` distribuito |
| VS-08 | inventario; fail-fast parity; test | restart e `/health` live |
| VS-12 | metriche per lane + test; baseline script | baseline 24 h reale |
| VS-13 | probe traduttore/font/backend; test; replay | ripristino capability live |
| VS-14 | WindowBudget; test; replay | override operativo |
| VS-15 | probe asset remoto; test; replay | catalogo live |
| VS-16 | RunPreflight unico; test zero-enqueue; report persistito | submit reale |
| VS-18 | evento strutturato + test isolamento/ordine | API live |
| VS-19 | ricevuta + idempotenza + test | verifica Drive remota reale |
| VS-20 | wait.event-driven + test timeout | canary tempi |
| VS-21 | fetch concorrente + cache SHA + test | download reale |
| VS-22 | verifier unico + errori typed + test | report live |
| VS-23 | fasi e backpressure + test | canary due job |
| VS-24 | schema active revision + validator + manifest pulito | eventi reali automatici |
| VS-26 | metriche varietà + warning test | approvazione operatore |
| VS-07 | script e report template | benchmark GPU 1/2/3 |
| VS-09 | corpus e strumentazione minima | profiling reale |
| VS-10 | classificazione piano | equivalenza visiva/flag shadow |
| VS-11 | test di certificazione | whitelist avcC reale |
| VS-25 | script di verifica | deploy SG-41 |

## Stato finale — 2026-12-22 15:10 UTC

Stati ticket aggiornati: **21 PRONTI** (codice+test eseguiti), **1 PARZIALE** (VS-10), **4 BLOCCATI live** (VS-07/09/11/25). Ogni ticket riporta il paragrafo «Stato operativo aggiornato» con completato, comando di verifica e criterio live rimasto.

Pulizia codice doppio (15:25 UTC): `digest.CanonicalJSONSHA256` come unica primitiva di chiave, `strconv.FormatInt` al posto di `itoa`, `mediapreflight.StableCodes` come unica lista di codici preflight, `AssetSHAs()` riutilizzato da `FetchPlanFromEvent`. Nessun comportamento cambiato: test verdi su digest, renderdedupe, preflight, jobs, finalization e scripts.

### Criteri completati nel repository (codice + test eseguiti)

| Ticket | Prova |
|---|---|
| VS-01 | `go test ./internal/capabilities/localization -run 'Fingerprint'` OK; `REPORT_fingerprint_attribution.md`; `CertificateMS` dimostrato durata fisica |
| VS-02 | `renderdedupe.Compile` + test; RunID rimosso dalla chiave del coalescer; `go test ./internal/capabilities/scripts -run LocalizedRenderCoalescer` OK |
| VS-03 | `renderdedupe.Registry` con test `-race` su owner unico, cancel e failure |
| VS-04 | `RenderReuseKey` cross-run test + `docs/operations/render-cache-policy.md` + wiring verificato |
| VS-05 | `TestRecoveryAfterFailedJob`: retry con JobID diverso fa 0 chiamate GPU |
| VS-06 | `RenderPlanCompiledEvent` con statistiche placements/varianti/GPU e test |
| VS-08 | `ValidateGPUParityWithSockets` + test; inventario con divergenza reale 6 slot vs 1 lane |
| VS-12 | metriche per lane in `workermetrics` + test; `go test ./internal/workermetrics` OK |
| VS-13/14/15 | probe typed + `WindowBudget` + `FinalPlan` gate in `mediapreflight`; test dedicati OK |
| VS-16 | codici typed in `deriveErrorCode`/`failure_class` + `Gate.ValidFor` sul piano congelato |
| VS-17/18/19/20/21/22 | piano evento, ricevuta idempotente, wait typed, fetch dedup, verifier single-pass e finalizzatore con proprietario unico: `go test ./internal/capabilities/finalization` OK |
| VS-23 | `phasescheduler` con backpressure e sovrapposizione: test OK |
| VS-24 | `scripts/validate-goal-manifest.py`: manifest attuale OK (12 delivered, 0 queued), sintetico difettoso rifiutato |
| VS-26 | `editorialvariety.Analyze` + test su schema Sauce-like |

Comando unico eseguito con successo:

```bash
cd refactored
go test ./internal/capabilities/localization ./internal/capabilities/scripts \
  ./internal/capabilities/scripts/jobs ./internal/capabilities/scripts/mediapreflight \
  ./internal/capabilities/scripts/renderdedupe ./internal/capabilities/scripts/phasescheduler \
  ./internal/capabilities/scripts/editorialvariety ./internal/capabilities/finalization \
  ./internal/platform/overlays -count=1 -timeout 300s
cd ../RenderingGen/renderinggen
go test ./internal/workermetrics ./internal/config ./internal/chronon -count=1
```

### Criteri BLOCKED (non dichiarati chiusi)

- **Deploy/canary:** `/health` riporta ancora `77ee35eeb`; `3dc96533b`, `c14b6c7bc` e `3ff228b71` non sono distribuiti. Bloccano la chiusura live di VS-01/02/04/05/08/25.
- **GPU/Chronon:** benchmark lane 1/2/3, profiling per passaggio, whitelist avcC e flag `shadow` richiedono finestre dedicate e misure hardware (VS-07/09/10/11).
- **Operatore:** approvazione varietà editoriale (VS-26) e scelta della configurazione LP+SL+MC da applicare in un commit.
- **Wiring di produzione:** i nuovi componenti sono pronti e testati ma non ancora cablati nel runner/wiring; il collegamento richiede un deploy pianificato, non una modifica silenziosa durante un job.

### Primo passo operativo richiesto

1. Fissare il contratto GPU: `RENDERINGGEN_GPU_SLOTS` (oggi 6 nel service live) e `worker.gpu_lanes` (oggi 1 in `/etc/renderinggen/renderinggen.yaml`) nello stesso commit, con conseguente disallineamento corretto dal preflight.
2. Distribuire `3dc96533b`+`3ff228b71` e verificare `/health` e le metriche `localized_render_reuse_total` prima di qualunque canary cross-episodio.
3. Solo dopo: benchmark lane 1/2/3 con `bash tests/operational/measure_gpu_admission.sh preflight --gate` e poi `d2` in finestra senza job.
