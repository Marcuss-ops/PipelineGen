# Incidente 2026-12-08/09 — indice dei ticket

**Fonte:** `codex-session-01a2599e-6a20-72a0-9b97-04f16a7c9b92.md`
(31.857 righe, 992 sezioni), incrociata con il codice di `refactored/`,
`VeloxEditiingg/` e `RenderingGen/` il 2026-12-09.
**Regola:** ogni ticket contiene sintomo, evidenza, causa verificata nel codice,
procedura completa, test e criteri di accettazione. Un ticket si chiude solo con
uno SHA o un comando con output che lo dimostri.

---

## 1. Quadro

La pipeline reale per i tre video da 33–35 minuti (`r4au`, `r4av`, `r4aw`) ha
impiegato **4m00s – 4m25s** ciascuno, di cui ~36 s di assemblaggio remoto. Oltre
il 90% delle ~4 ore della sessione è stato speso su 14 problemi distinti: bug di
runtime/preflight e comportamenti dell'agente che il codice non impediva.

| # | Ticket | Priorità | Stato al 2026-12-09 | Costo evitato |
|---|---|---|---|---|
| 01 | [Probe ffprobe ucciso → `FINAL_OUTPUT_INVALID`](01-final-output-invalid-probe-ucciso.md) | **P0** | worker nel commit `d24448bd`; Producer in questo tree · residuo: deploy worker | 8 render rifatti + recupero manuale |
| 02 | [Split-brain di processo e fail-fast final job](02-split-brain-processo-e-fail-fast-final-job.md) | **P0** | risolto nel working tree · residuo: deploy + restart reale | 3 job uccisi + diagnosi impossibile |
| 03 | [Build rotta: `progressive.mp4` ignorato](03-build-rotta-fixture-progressive-mp4.md) | **P0** | risolto nel working tree (fixture + gate `verify-clean-build`) | ogni clone pulito + hook aggirati |
| 04 | [GOP grid nel compilatore final job](04-gop-grid-compilatore-final-job.md) | **P0** | risolto nel working tree · residuo: replay r4 | job morto dopo voiceover |
| 05 | [Cache overlay vs Objectstore](05-cache-overlay-objectstore-head.md) | **P0** | risolto nel working tree · residuo: replay con overlay riusati | overlay disattivati per aggirare |
| 06 | [Preflight falsi verdi (5 classi)](06-preflight-falsi-verdi.md) | P1 | risolto nel working tree (5/5 classi) · residuo: deploy | render completi sprecati |
| 07 | [Timeout LLM, hang e long-form](07-timeout-llm-e-longform.md) | P1 | **CHIUSO**: idle watchdog, deadline per chiamata, `VELOX_SCRIPT_TOTAL_TIMEOUT`, beat long-form (`auto_beats`) · residuo: deploy | 10m37s appeso, video da 5:30 |
| 08 | [Release tree, drift, `/ready`, disco](08-release-tree-drift-ready-disco.md) | P1 | risolto nel working tree · residuo: deploy strict + `/ready` | override su ogni comando |
| 09 | [Drive >512 MB e scope M2M](09-drive-upload-grandi-e-scope-m2m.md) | P1 | **CHIUSO lato codice**: upload/verify/resume + single-hop + riepilogo · residuo esterno: scope M2M e probe live | doppio salto manuale, 403 |
| 10 | [Catalogo clip e filtri assembly-ready](10-catalogo-clip-e-filtri-assembly-ready.md) | P1 | **CHIUSO**: `assembly_ready`, folder ricorsiva su entrambe le gambe, `velox stock inspect-folder`, gate semantico intro/coda | ffprobe a mano, clip fuori tema |
| 11 | [Durata violata: `DURATION_BUDGET_SHORTFALL`](11-duration-budget-shortfall.md) | P1 | **CHIUSO**: guardia runtime `DURATION_SHORTFALL_AT_RUNTIME` · residuo: deploy | 5:30 al posto di 30 min |
| 12 | [Stock diversity e testo duplicato](12-stock-diversity-e-duplicazione-testo.md) | P1 | **CHIUSO**: overlap/diversità/stock summary/template canonico · residuo: deploy | 2 clip per 6 scene |
| 13 | [Ledger deliverable e igiene workspace](13-ledger-deliverable-e-igiene-workspace.md) | P1/P2 | risolto nei commit di questa sessione | conteggio perso, hook aggirati |
| 14 | [Telemetria tempi CLI](14-telemetria-tempi-cli.md) | P1 | risolto nel working tree | stima "circa 2 ore" |
| 15 | [Sottotitoli senza cue usabili](15-sottotitoli-senza-cue-falso-verde.md) | **P0** | **CHIUSO**: predicato unico preflight/render + classe deterministica | 25,3 min bruciati al 83% |
| 16 | [Run Saviano/Garlasco: otto difetti e rimedi](16-run-bruciate-20261209-analisi-e-rimedi.md) | **P0/P1/P2** | **APERTO (solo live)**: codice + test in-repo per word-count, finestre clip, copertura visuale, sottotitoli HTTP, destination object_store, lane longform, scanlines, tooling; restano deploy e prove 1–7 del §15 | 14 run fallite / >3h20m |
| 17 | [Piano multi-host: worker 57, Master 51, host 77](17-piano-multi-host-20261209.md) | **P0/P1/P2** | **APERTO (solo live)**: W1/W2 in-repo; **M3 receipt Drive verificato live il 2026-12-09**; restano deploy worker, scope M2M, split PREPARE, avcC, DB e misure GPU | lavoro manuale ricorrente + run lente |
| 18 | [YouTube: bot-check, n challenge e cookie senza sessione](18-youtube-bot-check-ytdlp-e-cookie-sessione.md) | **P0** | **CHIUSO**: nightly `2026.12.08.232658` permanente + guardia versione, cookie con SID/LOGIN_INFO, refresh script, errore job `youtube_auth_required`; live OK | ogni download YouTube nuovo bloccato |
| 19 | [`/api/clips/transcript` 404 falso e diagnosi](19-transcript-404-falso-e-diagnosi-acquisizione.md) | **P1** | **CHIUSO**: auth→503, transitorio→502, 404 solo reale; `?language=` e `en-orig`; live 200/19 cue | selezione editoriale impossibile / diagnosi fuorviante |
| 20 | [Due alberi Drive `Rap` e cartelle duplicate](20-doppio-albero-drive-rap-cartelle-duplicate.md) | **P1** | **CHIUSO LATO DATI**: audit script, root canonica config, 34 duplicati in quarantena; residuo guardrail API parent-chain | clip “spariti”, upload nel posto sbagliato |
| 21 | [`SUCCEEDED` prima di delivery e indice](21-job-succeeded-prima-di-delivery-e-index.md) | **P1** | **CHIUSO LATO CODICE**: blocco `delivery` + barriera PostgreSQL Drive/indice, timeout→`FAILED`; residui badge UI e prova live nuovo job | falsi verdi di consegna, verifiche manuali |
| 22 | [`filters.source_id` ignorato con query non vuota](22-media-search-source-id-ignorato-con-query.md) | **P1** | **CHIUSO**: predicato su entrambe le gambe + test; live 40/40 per il video, nessun estraneo | enumerazione per video inaffidabile |
| 23 | [`index-health` a 0 con catalogo PostgreSQL pieno](23-index-health-vuoto-su-catalogo-postgres.md) | **P2** | **CHIUSO**: operator endpoint con conteggi PostgreSQL, `backend` e `measured_at`; legacy marcato deprecato | reindex inutili, allarmi falsi |
| 24 | [Probe e test nelle cartelle di produzione](24-probe-e-test-nelle-cartelle-di-produzione.md) | **P2** | **CHIUSO**: `probe`/`register=false` + guardrail, probe ritirato, 35 file QA in quarantena; live 40/40 | ricerca e cartelle operative inquinate |

I ticket #01–#15 sono chiusi lato codice o dichiarano esplicitamente il solo
residuo operativo (deploy, restart reale, scope M2M del Master). Il dettaglio
delle modifiche del 2026-12-09 è in [`CHANGELOG-2026-12-09.md`](CHANGELOG-2026-12-09.md).
I ticket #01, #02, #06, #08, #11, #12 e #14 restano "risolti nel working tree"
perché la verifica finale richiede il deploy: il codice è già nel repository e
non c'è lavoro residuo da fare qui.

Il ticket **#16** nasce dalla sessione `codex-session-01a25a75-…` (17 run
`script.generate`, 14 fallite). I rimedi P0-1…P2-8 sono ora **implementati e
testati in questo checkout** (dettaglio e comandi in §15.1); il ticket resta
APERTO solo per le prove che richiedono deploy o LLM reale: preflight HTTP su
v2/v3/v8/v9d, 3 longform concorrenti, SHA dei tool dopo un deploy, replay v7
con ≥89/90 cache hit e la lista 1–7 del §15. Va letto prima di qualunque nuova
run longform.

Il ticket **#17** copre i tre host oltre il Producer: worker 57, Master 51 e
host 77. Distingue ciò che è già codice/test (`d24448bd` per probe e staging,
receipt Drive diretto nel DataServer) da ciò che è solo live (scope M2M,
tuning cache, split PREPARE, avcC, DB, lane GPU) e corregge quattro
affermazioni dell'analisi operativa. È il runbook da seguire dopo il ticket 16.

I ticket **#18–#24** nascono dal job Sauce Walka `RbqkMSu2Si4` del
2026-12-09 (40 segmenti, 20 momenti + 10 hook + 10 microclip). Il job è
stato consegnato e verificato: **40/40 asset `ACTIVE/INDEXED`**, **40/40 file
su Drive** (cartella `Sauca Walka` `1s5dNl…`, 184 file dopo la quarantena QA),
**40/40
recuperabili** da `POST /api/media/search` con query vuota +
`filters.source_id`. I ticket documentano i problemi incontrati lungo il
percorso, non un fallimento della consegna.

---

## 2. Ordine di intervento

### Subito (P0 — elimina il 90% del tempo perso)

1. **#01** — deploy della classificazione probe su RenderingGen/worker,
   artifact-first dichiarato prima dell'arricchimento, staging con tetto e
   cleanup. È il fix che da solo elimina i render rifatti.
2. **#03 + #02** — committare fixture e lock; fare `fail-fast` il wiring final
   job; aggiornare `pipelinegenctl` (MainPID == `/health.build.pid`, detection
   del processo fuori cgroup); bonificare `38a9a640f` e i test untracked.
3. **#04 + #05** — invariante GOP nel compilatore (dry-run compreso) e
   verifica/ripubblicazione degli overlay riusati.

### Breve termine (P1 — elimina falsi verdi e regressioni)

4. **#06 + #11 + #12** — chiudere le tre classi di preflight ancora aperte,
   aggiungere `DURATION_BUDGET_SHORTFALL`, `STOCK_DIVERSITY_TOO_LOW`,
   `SCRIPT_DUPLICATE_OVERLAP` e il template canonico.
5. **#07** — watchdog idle sui token, budget scalato, beat gerarchici.
6. **#08** — release tree separato, drift non bloccante su release sano,
   soglia disco proporzionata, restart serializzati.

### Completamento operativo

7. **#14 + #09 + #10 + #13** — riepilogo tempi e `job-timings`, upload Drive
   canonico e scope M2M, filtri catalogo e CLI `velox`, ledger deliverable.

### Wave YouTube/Sauce Walka (2026-12-09)

8. **#18** — yt-dlp pinnato, `--js-runtimes node`, cookie con sessione,
   preflight auth: senza questo nessun altro punto è verificabile live.
9. **#21 + #24** — barriera di consegna e modalità probe: eliminano i falsi
   verdi e l'inquinamento di catalogo/cartelle.
10. **#19 + #22 + #23** — contratto transcript, filtro `source_id` e
    diagnostica index: chiudono le diagnosi fuorvianti.
11. **#20** — consolidamento dell'albero Drive canonico e guardrail sulla
    destinazione.

---

## 3. Correzioni all'analisi iniziale

Tre affermazioni della sessione non reggono più contro il codice del 2026-12-09
e vanno lette insieme al ticket:

1. **`ffprobe -max_alloc`** non esiste: `-max_alloc` è un'opzione di `ffmpeg`.
   Per `ffprobe` si usano `-probesize`, `-analyzeduration`, il frame count noto
   e un limite di processo. Il ticket #01 usa la forma corretta.
2. **`stock_only` + `subtitles.enabled`** è già coperto da un warning
   esplicito e da un test (`TestScriptPreflightWarnsStockScenesAreCaptionFree`);
   non è più un falso verde silenzioso. Resta solo la rifinitura del riepilogo.
3. **extradata** è già rifiutato quando è **misurato** e diverso dal canonico;
   il falso verde residuo è solo il caso **non misurato** con
   `final_job=true`. Il ticket #06 lo rende esplicito.

---

## 4. Stato del repository rilevante per i ticket

Al 2026-12-09 `refactored/` è su `38a9a640f` con **55 file** modificati o non
tracciati. Contengono fix reali non committati:

- `internal/platform/proclock/` + `cmd/server/main.go` — flock di processo (#02);
- `internal/platform/runtimefacts/` + `wire_script.go` + `health.go` —
  fail-fast e `final_job_handoff_wired` (#02);
- `.gitignore` + `internal/platform/media/toolchain/testdata/progressive.mp4` —
  build pulita (#03);
- `docs/operations/final-job-artifact-first-recovery.md` +
  `final_job_artifact_first_test.go` + `remote_final_job_recovery_test.go` —
  artifact-first (#01);
- 11 payload `r4am…r4aw` e cartelle `ops/jobs/*_2026*` — materiale di
  produzione (#13).

Il primo commit di questa wave deve essere la bonifica (#13, Passo 5): finché
lo stato non è pulito, nessun deploy è attribuibile a un commit.

---

## 5. Verifica minima per chiudere la wave

```bash
cd refactored
git status --porcelain          # vuoto
go build ./...
go test ./internal/platform/proclock ./internal/app/wiring \
  ./internal/capabilities/scripts/jobs ./internal/capabilities/script \
  ./internal/capabilities/scripts/payloadcheck ./internal/capabilities/scripts/finaljob \
  ./internal/app/modules/script -count=1
# dopo #13, quando il comando esisterà:
# make verify-deliverables
```

Sul worker (dopo il deploy):

```text
canary corto + canary >30 min con SHA-256, probe_ms, recovered_from
nessun PROBE_* nel codice d'errore
```
