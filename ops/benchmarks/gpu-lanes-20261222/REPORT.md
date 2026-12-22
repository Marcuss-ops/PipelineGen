# VS-07/09/11/25 — criteri bloccati e preparazione completata (2026-12-22)

Nessun benchmark GPU è stato eseguito in questa sessione. Non è un'omissione: i criteri richiedono misure live, deploy o decisioni umane e non possono essere dichiarati chiusi da una modifica di codice.

| Ticket | Cosa è pronto nel repository | Cosa resta BLOCCATO |
|---|---|---|
| VS-07 | `refactored/tests/operational/measure_gpu_admission.sh` con mode `preflight`, `d2`, `all`; `make gpu-admission-preflight`; matrice 1/2/3 lane nel ticket | esecuzione in finestra senza job, 30 clip reali, frame/s, p95, VRAM peak, video/ora |
| VS-09 | corpus e domande di profiling definite nel ticket VS-09 | timer Vulkan per passaggio su Chronon reale; decisione su cosa riscrivere |
| VS-10 | classificatore restrittivo `IsSubtitleSimple` in `internal/capabilities/localization/subtitle_simple.go` + test | flag `shadow`/`on`, equivalenza visiva su 20 clip, guadagno ≥10% |
| VS-11 | test di certificazione e fallback x264 già presenti in `RenderingGen/internal/processor` | whitelist `native_avcc_sha256` popolata con hash stabile e canary 100 clip |
| VS-25 | script di verifica (`curl /health`, `go test -run SG41`) descritto nel ticket | SHA distribuito ≥ `3dc96533b` e progresso reale senza `render N/5` |

## Stato osservato

`/health` di PipelineGen riporta `git_commit=77ee35eeb` (build 2026-12-21T18:54:59Z): le correzioni `3dc96533b`, `c14b6c7bc` e `3ff228b71` **non sono distribuite**. Qualsiasi verifica live dei ticket sopra darebbe un falso negativo.

## Comando di preflight sicuro (nessuna modifica)

```bash
cd refactored
bash tests/operational/measure_gpu_admission.sh --dry preflight
bash tests/operational/measure_gpu_admission.sh preflight --gate
```

## Regola per la chiusura

Un ticket bloccato si chiude solo con: SHA distribuito, job ID canary, numeri misurati e decisione scritta. Un test verde in HEAD non basta.
