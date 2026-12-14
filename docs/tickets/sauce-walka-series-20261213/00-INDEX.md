# Sauce Walka series 2026-12-13 — ticket dei blocchi incontrati

Sessione: quattro video longform inglesi da ~36-37 minuti
(`ops/jobs/sauce_walka_series_20261213/`), con epilogo su stock
`1GnK8z2-qAoasUrJ0uishXPw-n_btIIvb`.

Ogni ticket qui sotto descrive un errore reale, il job che lo ha prodotto, il
punto del codice e il fix proposto. Nessuno è stato corretto in questa sessione:
i payload sono stati cambiati per aggirare il blocco e portare il job a girare.

| # | Problema | Dove si manifesta | Effetto |
|---|---|---|---|
| 01 | `index` di `stock_bindings` incoerente: due gate usano due posizioni diverse | preflight e `GENERATING_SCENE_TEXT` | nessun valore di `index` è accettato quando le scene uniscono clip e commento |
| 02 | binding stock con `asset_id` + `folder_id` = riferimento ambiguo | `/api/script/preflight` | rifiuto 422, la cartella non si può passare insieme all'asset |
| 03 | una parola sotto il minimo fa fallire lo stage e il job, senza riparazione né retry | `GENERATING_SCENE_TEXT` | tre submit consecutivi persi |
| 04 | la generazione di un segmento torna vuota (`no segments generated`) | `GENERATING_SCENE_TEXT` | il run fallisce, nessun retry |
| 05 | `vignette` accettata da Script e rifiutata da RenderingGen (`requires radius`) | `RENDERING_VIDEO` | job perso dopo TTS e 18 render localizzati |
| 06 | clip di `rvXDnJoCgn4` con tracce `READY` e zero cue | `/api/script/preflight` | la clip non è usabile in un video sottotitolato |
| 07 | tetto di 50 segmenti: 16 capitoli rifiutati (`TOO_MANY_SEGMENTS`) | `payloadlint` e planner | la durata si può allungare solo con clip più lunghe |
| 08 | submit rifiutato con "il server non è pronto" mentre `/ready` è 200 | `submit-and-poll.sh` | submit da rilanciare a mano |
| 09 | la stima di durata del builder dà 38-40 min, il video reale 33-35 | `build_series.py` | tre cut consegnati sotto il minimo di 35 min |

## Job citati

| Job | Payload | Esito |
|---|---|---|
| `job_1797180270293910353_86a0d74e` | massive-raid, `index` = posizione segmento | FAILED, ticket 01 |
| (preflight) | massive-raid, `index` = posizione scena | 422, ticket 01 |
| `job_1797180656713940540_ae48e7f1` | massive-raid | FAILED, ticket 03 (118/120) |
| `job_1797180962646183611_9ef08763` | massive-raid | FAILED, ticket 04 |
| `job_1797181257243753784_ef203083` | massive-raid | FAILED, ticket 03 (89/90) |
| `job_1797181515172771127_addf47c9` | massive-raid | FAILED, ticket 03 (79/80) |
| `job_1797181807772572028_ed25350f` | massive-raid | FAILED, ticket 05 |
| `job_1797182137065350104_4222c2e5` | massive-raid | FAILED, ticket 05 (payload non ricostruito) |
| `job_1797182678925707207_86400959` | massive-raid r9 | SUCCEEDED, 32.8 min |
| `job_1797185984872945984_0f24a5d0` | massive-raid `-v3` | SUCCEEDED, 35.58 min |
| `job_1797186990916351334_c6ec131e` | snitched-on-himself `-v3` | SUCCEEDED, 33.40 min |
| `job_1797191153230963820_c0ccf8b1` | raid-traphouse-life `-v6` | SUCCEEDED, 36.35 min |
| `job_1797192564668215410_c951e3db` | press-conference-viral `-v6` | SUCCEEDED, 35.33 min |

## Stato

**2026-12-13**: i ticket 01-06 sono chiusi nel codice; 07-09 sono aperti (nuovi, dalla serie consegnata) (vedi "Esito" in
ogni ticket). Aggiramenti usati nei payload prima dei fix:

1. `stock_bindings` senza `index`, solo `segment_id` (ticket 01).
2. Solo `asset_id` nel binding, niente `folder_id` (ticket 02).
3. Nessun `min_words` per segmento; target più alti per dare margine al modello
   (ticket 03).
4. Effetti con `radius`/`softness` per `vignette` (ticket 05).
5. Clip `rvXDnJoCgn4` non usate (ticket 06).

## Passata di analisi del 2026-12-13 (17:30Z)

Ogni ticket aperto ha ora una sezione "Procedura di risoluzione" verificata sul
codice di `HEAD` `61fdbe67a`: file, riga, patch, test e criterio di chiusura.
Nessun fix è stato applicato in questa passata.

| # | Causa verificata | Dove si corregge | Test da aggiungere |
|---|---|---|---|
| 01 | il runtime confronta `index` con l'ordinale di corpo, il preflight con la posizione del segmento. `contract.Scene.Index` è già la posizione del segmento | `workunits/scene_bindings.go` (righe 53-55, 194-196) | `workunits/scene_bindings_index_space_test.go` + caso in `payloadcheck` |
| 02 | rifiuto voluto da `settle()`; manca solo il rimedio nel testo | `kernel/script/stock_references.go` + `capabilities/script/handler_preflight_stock.go:396` | `kernel/script/stock_references_test.go` |
| 03 | il gate di scena non ha la tolleranza che il gate di segmento ha già, e l'errore non è transient: `class=unknown` ma `NextRetryAt=null`, quindi `FAILED` a 1/3 | `runner_phase_script_helpers.go:540-556`, `runner_lifecycle.go:330`, `gencore/segment_validation_rules.go` | `runner_scene_text_repair_test.go` |
| 04 | `no segments generated` non è transient, quindi nessun retry del segmento né del run | `platform/ollama/client/client_generate.go` + `gencore/segment_validation.go:647` | caso in `gencore/segment_batch_test.go` |
| 05 | Script **ha** la tabella `clipEffectSpecs`: diverge dal renderer per `vignette`, `halftone`, `bloom`, `glow`, `lens_distortion` | `kernel/script/generation_effect_validation.go` | `generation_effect_validation_test.go` + confronto con il catalogo |
| 06 | `texttracks/backfill_acquire.go:144` scrive `READY` incondizionatamente, i cue alla riga 149 solo se esistono | `backfill_acquire.go` + `app/modules/media/preflight.go:351` | `backfill_subtitles_test.go` + `media_preflight_subtitles_test.go` |

Ordine consigliato per il costo: **05** (una tabella, blocca ogni render con
`vignette`), poi **02** (messaggio), poi **01** (due confronti), poi **06**, poi
**03** e **04** (entrambi passano da `retry.IsTransient`).

## Esito dei fix (2026-12-13)

Tutti i sette ticket hanno il fix applicato e i test citati passano:

| # | Fix | Test |
|---|---|---|
| 01 | `workunits/scene_bindings.go`: indice in spazio segmenti | `scene_bindings_index_space_test.go` |
| 02 | messaggio ambiguo con "tieni/rimuovi" | `stock_references_test.go`, `handler_preflight_stock_test.go` |
| 03 | tolleranza unica 10%/3 parole + errore transient | `runner_scene_text_repair_test.go` |
| 04 | risposta vuota retryable + retry del batch | `client_generate_empty_test.go`, `segment_batch_test.go` |
| 05 | tabella effetti uguale al renderer | `generation_effect_validation_test.go` |
| 06 | niente tracce `READY` senza cue + `has_timed_cues` | `backfill_no_cues_test.go`, `preflight_subtitles_test.go` |

Nessun job live è stato lanciato per questa passata.
