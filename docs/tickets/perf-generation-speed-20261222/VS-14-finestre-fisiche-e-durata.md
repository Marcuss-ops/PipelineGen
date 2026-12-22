# VS-14 · Certificazione finestre fisiche e durata

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P0
**Area:** `internal/capabilities/scripts/visual_source_preflight.go`, `visual_coverage.go`, `runner_phase_audio.go`, `internal/capabilities/scripts/mediapreflight/media_preflight.go`, `internal/capabilities/scripts/finaljob/final_job_plan_dry_run_v2.go`
**Evidenza:** Fredo 01 è fallito in 4m12s con `DURATION_SHORTFALL_AT_RUNTIME` e in 1m23s con `TTS_DURATION_EXCEEDS_CLIP_SOURCE`. Villa Milano 02 durata 57,5 min contro un target ~32–42 min. La durata dell'audio è nota solo dopo il TTS, ma i vincoli fisici delle clip sono noti prima.

[Indice della wave](00-INDEX.md) · Correlati: [VS-13](VS-13-preflight-transcript-subtitle-translator.md), [VS-16](VS-16-gate-preflight-unico-fan-out.md), [JF-01](../job-failures-20261222/01-visual-source-duration-unverified.md)

## Problema ed evidenza verificata

`visual_source_preflight.go` (JF-01) certifica già la durata fisica della sorgente prima del TTS e rifiuta le finestre non misurate. Restano due classi di errore scoperte tardi:

1. `DURATION_SHORTFALL_AT_RUNTIME` (`runner_phase_audio.go:712`): l'audio certificato è più corto del `min_duration_ms` richiesto; la pubblicazione viene rifiutata dopo che il lavoro è stato fatto.
2. `TTS_DURATION_EXCEEDS_CLIP_SOURCE` (`visual_coverage.go:90`): la narrazione supera la finestra fisica disponibile; anche qui il rifiuto arriva dopo la sintesi.

Per i longform il budget di durata è una hard request contract (`DurationEstimate` in `MediaPreflightInput`); tuttavia la stima non include la copertura visiva effettiva delle finestre scelte.

## Soluzione passo per passo

1. **Definire un `WindowBudget` calcolabile prima del TTS** per ogni scena:
   - `source_in_us`, `source_out_us` certificati (`DurationSource = kernelasset.DurationProbe`);
   - `max_duration_ms` effettivo, con `out = min(source_out, in + max)` come fa già `sealFrameGateReceipt`;
   - somma delle finestre non sovrapposte per scena;
   - stima narrativa in ms già disponibile nel piano (testo × rate TTS), con margine di sicurezza.
2. **Aggiungere una stima superiore della durata TTS** derivata dal testo e dal rate configurato (1.1x nei payload odierni), non dalla misura finale. Serve solo a rifiutare i casi impossibili: se even la stima ottimistica supera la copertura fisica, il piano è invalido.
3. **Estendere `ValidateDurationEstimate`** in `mediapreflight/media_preflight.go:251` per confrontare:
   - `DurationEstimate.min/max` richiesto;
   - `WindowBudget.total` disponibile;
   - stimata narrazione + intro/outro.
   Rifiutare con codice typed `WINDOW_BUDGET_SHORTFALL` prima della generazione del testo.
4. **Riaffermare il controllo post-TTS come seconda linea di difesa**: `validateNarrationVisualCoverage` e `DURATION_SHORTFALL_AT_RUNTIME` restano, ma dovrebbero diventare eccezionali. Il preflight usa la stessa funzione di validazione (meglio estrarre `validateWindowBudget` condivisa) per evitare due regole che divergono.
5. **Verificare le finestre del final job**: `final_job_plan_dry_run_v2.go` già rifiuta avcC misto e drift audio/timeline; aggiungere un controllo che la somma dei segmenti copra `timelineDurationUS` con tolleranza di un frame. Un piano con buco di 2 frame non deve arrivare al render.
6. **Gestire il caso 57,5 min**: se il target è 32–42 min, il preflight deve rifiutare o richiedere conferma esplicita (`allow_duration_override`), non registrare silenziosamente una durata fuori contratto. La conferma va nel payload con revisione (VS-24).
7. **Certificare le clip physical window su Sauce 01**: 185 segmenti finali, 33 clip sorgente condivise; generare una tabella `clip → finestre certificate → durata fisica` e usarla come fixture per i test.
8. **Replay dei tre fallimenti di durata**: tutti devono fermarsi in preflight con codice typed e zero TTS/render.

## Test da aggiungere

- `window_budget_test.go`: finestre totali 62 s, narrazione stimata 70 s → rifiuto `WINDOW_BUDGET_SHORTFALL`.
- `duration_estimate_test.go`: richiesta 32–42 min, piano 57,5 min → rifiuto salvo override.
- `final_job_gap_test.go`: buco di 1/2/3 frame nella timeline → rifiuto solo oltre la tolleranza.
- `runner_duration_preflight_test.go`: zero calls a TTS enqueuer e zero render su rifiuto.

```bash
cd refactored
go test ./internal/capabilities/scripts -run 'VisualSourcePreflight|WindowBudget|DurationEstimate' -count=1
go test ./internal/capabilities/scripts/finaljob -run 'DryRun|Timeline|Frame' -count=1
```

## Criteri di chiusura

- [ ] `WindowBudget` calcolato e verificato prima di TTS e GPU.
- [ ] Stessa regola usata da preflight e controllo post-TTS (estrazione comune).
- [ ] Replay dei fallimenti di durata: zero GPU spesa.
- [ ] Timeline final job senza buchi oltre la tolleranza di un frame.
- [ ] Durata fuori contratto richiede override esplicito nel payload.

## Non fare

- Non dedurre la durata dal nome del clip o da stime del provider: JF-01 ha già fissato il principio `DurationProbe`.
- Non abbassare le soglie di qualità audio per far passare i job: il preflight deve rifiutare il piano, non il controllo.
- Non riscrivere la classificazione typed degli errori: estendere il set esistente.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** `WindowBudget` e `validateWindowBudget` condivisi, con test su somma finestre e durata; gate rifiuta i piani con sovrapposizione non coperta.

**Verifica eseguita:** `go test ./internal/capabilities/scripts/mediapreflight -count=1` → OK.

**Resta per la chiusura:** `WINDOW_BUDGET_SHORTFALL` su un piano reale prima del fan-out, con throughput/chunk e durata fonti registrati.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** `WINDOW_BUDGET_SHORTFALL` su un piano reale prima del fan-out, con throughput/chunk e durata fonti registrati.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
