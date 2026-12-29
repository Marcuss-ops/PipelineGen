# P2-02 · RenderingGen, Chronon3d, BrainRust: certificare il costo per frame

**Stato:** APERTO · **Priorità:** P2 · **Repository:** `RenderingGen`, `Chronon3d`, `BrainRust` (checkout locali), con consumatore in `PipelineGen`.

Queste repo contengono già gran parte delle ottimizzazioni. Il rischio è considerarle "fatte" senza misurarle sulla combinazione di versioni realmente distribuita. Ogni voce richiede: versione del binario, payload identico, prima/dopo, e verifica che l'output sia confrontabile.

## RenderingGen

| Issue | File verificati | Piano di certificazione |
|---|---|---|
| #2 tre daemon operativi | `RenderingGen/queue/internal/server/workers.go`, `queue/cmd/queued/main.go` | Avviare tre istanze con lease distinto; verificare che `claim_routes.go` distribuisca tre worker_id diversi nello stesso intervallo e che nessun job sia claimato due volte. |
| #3 tre lane GPU e cache cross-episodio | `RenderingGen/queue/client/client.go`, `queue/internal/server/wait_routes.go`, `queue/cmd/queued/retention.go` | Eseguire lo stesso overlay su tre episodi con cache fredda e calda; confrontare `cache_hit`, `cache_miss` e `download`. La cache deve essere per contenuto, non per episodio. |
| #4 VRAM condivisa LLM/rendering | `queue/client/client.go:246` (`CodecConfigSHA256`), `queue/cmd/queued/main.go` (lease/retry) | Misurare picco VRAM con LLM e rendering simultanei; se supera la soglia, serializzare solo la fase di caricamento, non l'intero job. Registrare il picco nel report. |
| #5 negoziare avcC prima del render | `queue/client/client.go:246-248`: il commento dichiara che il packet-copy concatena solo l'avcC del primo segmento | Aggiungere un test che due segmenti con SPS/PPS diversi vengano rifiutati prima del render se l'avcC non è negoziato, e accettati se lo è. È il caso che evita la ricodifica completa in assembly (P2-01 #139). |
| #6 effetti + sottotitoli combinati | `queue/client/prepared_render_package_test.go`, `queue/client/execution_policy.go` | Verificare che un piano con overlay e sottotitoli produca un solo render certificato, non due passaggi separati. |
| #7 doppio burn sottotitoli | `PipelineGen/internal/capabilities/localization/subtitle_wire.go:205` (gate lingua), `RenderingGen/queue/client/prepared_render_package_test.go` | Il gate lingua già esiste; il test di certificazione deve dimostrare che un solo track viene bruciato e che la lingua corrisponde al piano sigillato. |

**Regola per #5:** nessuna modifica al formato del flusso senza verifica che il consumatore (PipelineGen `assemblyready`) accetti ancora i byte. La compatibilità copy-only vince sulla velocità.

## Chronon3d

I file di controllo presenti sono `tools/resource_audit.py`, `tools/check_resource_leak_gate.sh`, `tools/ipc_resource_workload.py`, i fixture `tools/fixtures/vram-calibration-*.json`, i test `tests/effects/test_postprocess_fx.cpp`, `tests/effects/test_directional_blur.cpp`, `tests/effects/test_radial_blur.cpp`, `tests/render_graph/test_post_processing_system.cpp`, `tests/runtime/test_resource_state_tracker.cpp` e il workflow `.github/workflows/resource-leak.yml`.

| Issue | Azione concreta |
|---|---|
| #70 rilascio risorse nei daemon persistenti | Eseguire `tools/check_resource_leak_gate.sh` dopo 100 IPC sullo stesso daemon; la curva di memoria deve essere piatta, non crescere per sessione. |
| #71 profilare ogni passaggio GPU e limitare cache | Aggiungere un fixture di profilo per passaggio (blur, bloom, compose, encode) con picco VRAM e durata; confrontare con i fixture `vram-calibration-*`. |
| #72 Blur ottimizzato | `tests/effects/test_directional_blur.cpp` e `test_radial_blur.cpp`: stessa immagine, vecchia e nuova implementazione, differenza pixel entro soglia dichiarata. |
| #73 Bloom ottimizzato | `tests/effects/test_postprocess_fx.cpp` + fixture 1080p/4K; verificare che l'identity fast-path non cambi l'output e che la memoria temporanea sia rilasciata. |
| #74 fondere Post-FX, FP16, riutilizzo buffer | `tests/render_graph/test_post_processing_system.cpp`: un solo render graph per effetti+ sottotitoli, buffer riutilizzati tra frame; misurare `ms/frame` prima/dopo. |
| Regressioni Vulkan/NVENC e parity Windows | Eseguire la suite sui due backend e allegare gli output: l'ordine dei passaggi non può dipendere dal backend. |

## BrainRust

I file rilevanti sono `visualner/src/extractor_tests/*` ( Persons/Date/Org con casi `it`, `en`, `es`, `nl`, `pt`), `visualner/benches/extract.rs`, `visualner/tests/multilingual_regression.rs`, `visualner/tests/language_profiles.rs`, `mediasampler/src/sampler/*` e `mediasampler/tests/rank_parity.rs`.

| Issue | Azione concreta |
|---|---|
| #1 test semantici multilingua | Estendere `multilingual_regression.rs` con i casi MD (Pavia/Iloilo, `Uomini e donne`, `C'è posta per te`, Amici, Milano) e verificare che il contesto di scena venga usato invece del primo qualificatore globale. Collegato a `PipelineGen ce5c1cac8` / `2465035ff`. |
| #2 durata fisica audio e conversioni temporali | Aggiungere un test con durata dichiarata diversa da quella misurata: il consumer deve rifiutare, non silenziare. Il controllo lato PipelineGen è in `internal/capabilities/audio`. |
| #3 audio longform a segmenti | Benchmark su 60 minuti sintetici: tempo di elaborazione lineare nel numero di segmenti, non quadratico; nessuna ricodifica dell'intero file. |
| #4 golden parity e CI consumer | `rank_parity.rs` e `extract.rs` devono girare nella CI con la stessa versione di profilo dichiarata nel manifest distribuito. |
| Ricerche ripetute immagini/entità | `mediasampler/src/sampler/scoring.rs`, `bound.rs`: aggiungere una cache per SHA di query+entità e misurare il numero di chiamate provider per job; la qualità editoriale resta gate (`PipelineGen MD-08`). |

## Criteri di chiusura

- [ ] Ogni issue ha un numero prima/dopo e un payload identificabile.
- [ ] Le versioni di `RenderingGen`, `Chronon3d` e BrainRust sono quelle distribuite, non solo quelle del checkout.
- [ ] L'output video resta confrontabile: checksum o differenza pixel entro soglia dichiarata.
- [ ] Nessuna ottimizzazione viene accettata solo perché "il codice c'è".
